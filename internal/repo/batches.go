package repo

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"pulsepay/internal/model"
)

const batchCols = `id, tenant_id, filename, file_path, status, rows_total, rows_processed, rows_ok, rows_error, last_row_number, locked_until, error, created_at, started_at, finished_at`

func scanBatch(row pgx.Row) (model.Batch, error) {
	var b model.Batch
	err := row.Scan(&b.ID, &b.TenantID, &b.Filename, &b.FilePath, &b.Status, &b.RowsTotal, &b.RowsProcessed, &b.RowsOK, &b.RowsError, &b.LastRowNumber, &b.LockedUntil, &b.Error, &b.CreatedAt, &b.StartedAt, &b.FinishedAt)
	return b, err
}

func (r *Repo) CreateBatch(ctx context.Context, tenantID, filename, filePath string, rowsTotal int) (model.Batch, error) {
	id := "batch_" + uuid.NewString()
	return scanBatch(r.conn(ctx).QueryRow(ctx,
		`insert into payout_batches (id, tenant_id, filename, file_path, status, rows_total) values ($1, $2, $3, $4, 'queued', $5) returning `+batchCols,
		id, tenantID, filename, filePath, rowsTotal))
}

func (r *Repo) GetBatch(ctx context.Context, id string) (model.Batch, error) {
	return scanBatch(r.conn(ctx).QueryRow(ctx, `select `+batchCols+` from payout_batches where id=$1`, id))
}

func (r *Repo) ClaimBatch(ctx context.Context) (*model.Batch, error) {
	var b model.Batch
	var ok bool
	err := r.WithTx(ctx, func(ctx context.Context) error {
		var err error
		ok, err = claimLease(ctx, txFrom(ctx), `
			update payout_batches
			set status='parsing', started_at=coalesce(started_at, now()), locked_until=now() + ($1 * interval '1 second')
			where id = (
				select id from payout_batches
				where status='queued' or (status='parsing' and (locked_until is null or locked_until < now()))
				order by created_at
				limit 1
				for update skip locked
			)
			returning `+batchCols,
			[]any{&b.ID, &b.TenantID, &b.Filename, &b.FilePath, &b.Status, &b.RowsTotal, &b.RowsProcessed, &b.RowsOK, &b.RowsError, &b.LastRowNumber, &b.LockedUntil, &b.Error, &b.CreatedAt, &b.StartedAt, &b.FinishedAt},
			LeaseSeconds)
		return err
	})
	if err != nil || !ok {
		return nil, err
	}
	return &b, nil
}

func (r *Repo) UpdateBatchProgress(ctx context.Context, id string, lease time.Time, lastRow, rowsTotal, rowsProcessed, rowsOK, rowsError int) (time.Time, bool, error) {
	var newLease time.Time
	err := r.conn(ctx).QueryRow(ctx, `
		update payout_batches
		set last_row_number=$3, rows_total=$4, rows_processed=$5, rows_ok=$6, rows_error=$7,
		    locked_until=now() + ($8 * interval '1 second')
		where id=$1 and status='parsing' and locked_until=$2
		returning locked_until`,
		id, lease, lastRow, rowsTotal, rowsProcessed, rowsOK, rowsError, LeaseSeconds).Scan(&newLease)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	return newLease, true, nil
}

func (r *Repo) FinishBatch(ctx context.Context, id string, lease time.Time) (bool, error) {
	tag, err := r.conn(ctx).Exec(ctx,
		`update payout_batches set status='done', finished_at=now(), locked_until=null where id=$1 and status='parsing' and locked_until=$2`,
		id, lease)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (r *Repo) FailBatch(ctx context.Context, id, reason string, lease time.Time) (bool, error) {
	tag, err := r.conn(ctx).Exec(ctx,
		`update payout_batches set status='failed', error=$3, finished_at=now(), locked_until=null where id=$1 and status='parsing' and locked_until=$2`,
		id, lease, reason)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (r *Repo) InsertBatchErrors(ctx context.Context, batchID string, rows []model.BatchError) error {
	if len(rows) == 0 {
		return nil
	}
	nums := make([]int32, len(rows))
	lines := make([]string, len(rows))
	reasons := make([]string, len(rows))
	for i, row := range rows {
		nums[i] = int32(row.RowNumber)
		line := row.RawLine
		if len(line) > 1024 {
			runes := []rune(line)
			if len(runes) > 1024 {
				line = string(runes[:1024])
			}
		}
		lines[i] = line
		reasons[i] = row.Reason
	}
	_, err := r.conn(ctx).Exec(ctx, `
		insert into payout_batch_errors (batch_id, row_number, raw_line, reason)
		select $1, u.row_number, u.raw_line, u.reason
		from unnest($2::int[], $3::text[], $4::text[]) as u(row_number, raw_line, reason)
		on conflict (batch_id, row_number) do nothing`, batchID, nums, lines, reasons)
	return err
}

func (r *Repo) BatchErrors(ctx context.Context, batchID string, fn func(model.BatchError) error) error {
	quoted := strings.ReplaceAll(batchID, "'", "''")
	return r.WithTx(ctx, func(ctx context.Context) error {
		c := r.conn(ctx)
		if _, err := c.Exec(ctx, "declare err_cur no scroll cursor for select row_number, raw_line, reason from payout_batch_errors where batch_id = '"+quoted+"' order by row_number", pgx.QueryExecModeSimpleProtocol); err != nil {
			return err
		}
		for {
			rows, err := c.Query(ctx, "fetch 1000 from err_cur", pgx.QueryExecModeSimpleProtocol)
			if err != nil {
				return err
			}
			n := 0
			for rows.Next() {
				var e model.BatchError
				if err := rows.Scan(&e.RowNumber, &e.RawLine, &e.Reason); err != nil {
					rows.Close()
					return err
				}
				if err := fn(e); err != nil {
					rows.Close()
					return err
				}
				n++
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return err
			}
			rows.Close()
			if n == 0 {
				return nil
			}
		}
	})
}

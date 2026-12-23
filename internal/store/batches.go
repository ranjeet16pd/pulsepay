package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"pulsepay/internal/apperr"
)

type PayoutBatch struct {
	ID            string     `json:"id"`
	TenantID      string     `json:"tenant_id"`
	Filename      string     `json:"filename"`
	FilePath      string     `json:"-"`
	Status        string     `json:"status"`
	RowsTotal     int        `json:"rows_total"`
	RowsProcessed int        `json:"rows_processed"`
	RowsOK        int        `json:"rows_ok"`
	RowsError     int        `json:"rows_error"`
	LastRowNumber int        `json:"last_row_number"`
	Error         *string    `json:"error"`
	CreatedAt     time.Time  `json:"created_at"`
	StartedAt     *time.Time `json:"started_at"`
	FinishedAt    *time.Time `json:"finished_at"`
}

type BatchError struct {
	RowNumber int
	RawLine   string
	Reason    string
}

const batchCols = `id, tenant_id, filename, file_path, status, rows_total, rows_processed, rows_ok, rows_error, last_row_number, error, created_at, started_at, finished_at`

func scanBatch(row pgx.Row) (PayoutBatch, error) {
	var b PayoutBatch
	err := row.Scan(&b.ID, &b.TenantID, &b.Filename, &b.FilePath, &b.Status, &b.RowsTotal, &b.RowsProcessed, &b.RowsOK, &b.RowsError, &b.LastRowNumber, &b.Error, &b.CreatedAt, &b.StartedAt, &b.FinishedAt)
	return b, err
}

func (s *Store) CreateBatch(ctx context.Context, tenantID, filename, filePath string) (PayoutBatch, error) {
	var ok bool
	if err := s.Pool.QueryRow(ctx, `select exists(select 1 from tenants where id=$1)`, tenantID).Scan(&ok); err != nil {
		return PayoutBatch{}, err
	}
	if !ok {
		return PayoutBatch{}, apperr.NotFound("tenant not found")
	}
	id := "batch_" + uuid.NewString()
	row := s.Pool.QueryRow(ctx,
		`insert into payout_batches (id, tenant_id, filename, file_path) values ($1, $2, $3, $4) returning `+batchCols,
		id, tenantID, filename, filePath)
	return scanBatch(row)
}

func (s *Store) GetBatch(ctx context.Context, id string) (PayoutBatch, error) {
	row := s.Pool.QueryRow(ctx, `select `+batchCols+` from payout_batches where id=$1`, id)
	b, err := scanBatch(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return b, apperr.NotFound("batch not found")
	}
	return b, err
}

func (s *Store) ClaimBatch(ctx context.Context) (*PayoutBatch, error) {
	var b PayoutBatch
	ok, err := claimLease(ctx, s.Pool, `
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
		[]any{&b.ID, &b.TenantID, &b.Filename, &b.FilePath, &b.Status, &b.RowsTotal, &b.RowsProcessed, &b.RowsOK, &b.RowsError, &b.LastRowNumber, &b.Error, &b.CreatedAt, &b.StartedAt, &b.FinishedAt},
		LeaseSeconds)
	if err != nil || !ok {
		return nil, err
	}
	return &b, nil
}

func (s *Store) UpdateBatchProgress(ctx context.Context, tx pgx.Tx, id string, lastRow, rowsTotal, rowsProcessed, rowsOK, rowsError int) error {
	_, err := tx.Exec(ctx, `
		update payout_batches
		set last_row_number=$2, rows_total=$3, rows_processed=$4, rows_ok=$5, rows_error=$6,
		    locked_until=now() + ($7 * interval '1 second')
		where id=$1`, id, lastRow, rowsTotal, rowsProcessed, rowsOK, rowsError, LeaseSeconds)
	return err
}

func (s *Store) FinishBatch(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, `update payout_batches set status='done', finished_at=now(), locked_until=null where id=$1`, id)
	return err
}

func (s *Store) FailBatch(ctx context.Context, id, reason string) error {
	_, err := s.Pool.Exec(ctx, `update payout_batches set status='failed', error=$2, finished_at=now(), locked_until=null where id=$1`, id, reason)
	return err
}

func (s *Store) InsertBatchErrors(ctx context.Context, tx pgx.Tx, batchID string, rows []BatchError) error {
	if len(rows) == 0 {
		return nil
	}
	nums := make([]int32, len(rows))
	lines := make([]string, len(rows))
	reasons := make([]string, len(rows))
	for i, r := range rows {
		nums[i] = int32(r.RowNumber)
		lines[i] = r.RawLine
		reasons[i] = r.Reason
	}
	_, err := tx.Exec(ctx, `
		insert into payout_batch_errors (batch_id, row_number, raw_line, reason)
		select $1, u.row_number, u.raw_line, u.reason
		from unnest($2::int[], $3::text[], $4::text[]) as u(row_number, raw_line, reason)
		on conflict (batch_id, row_number) do nothing`, batchID, nums, lines, reasons)
	return err
}

// Fetches 1000 rows per round trip from a server-side cursor so the error
// CSV stays bounded for a batch with hundreds of thousands of bad rows.
func (s *Store) BatchErrors(ctx context.Context, batchID string, fn func(BatchError) error) error {
	quoted := strings.ReplaceAll(batchID, "'", "''")
	return s.withTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "declare err_cur no scroll cursor for select row_number, raw_line, reason from payout_batch_errors where batch_id = '"+quoted+"' order by row_number"); err != nil {
			return err
		}
		for {
			rows, err := tx.Query(ctx, "fetch 1000 from err_cur")
			if err != nil {
				return err
			}
			n := 0
			for rows.Next() {
				var e BatchError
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

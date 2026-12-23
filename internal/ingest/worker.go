package ingest

import (
	"context"
	"encoding/csv"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"pulsepay/internal/config"
	"pulsepay/internal/model"
	"pulsepay/internal/repo"
)

const chunkSize = 2000

var (
	refPattern   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	errLeaseLost = errors.New("batch lease lost")
)

type Worker struct {
	repo *repo.Repo
	cfg  config.Config
}

func New(r *repo.Repo, cfg config.Config) *Worker {
	return &Worker{repo: r, cfg: cfg}
}

func (w *Worker) Run(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}
		b, err := w.repo.ClaimBatch(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			slog.Error("claim batch", "err", err)
			if !sleep(ctx, 500*time.Millisecond) {
				return
			}
			continue
		}
		if b == nil {
			if !sleep(ctx, 200*time.Millisecond) {
				return
			}
			continue
		}
		w.process(ctx, b)
	}
}

func (w *Worker) process(ctx context.Context, b *model.Batch) {
	if b.LockedUntil == nil {
		slog.Error("claimed batch without lease", "batch", b.ID)
		return
	}
	lease := *b.LockedUntil
	f, err := os.Open(filepath.Join(w.cfg.UploadDir, b.FilePath))
	if err != nil {
		w.fail(ctx, b.ID, lease, err)
		return
	}
	defer f.Close()
	recipients, err := w.repo.RecipientAccountIDs(ctx, b.TenantID)
	if err != nil {
		w.fail(ctx, b.ID, lease, err)
		return
	}
	rd := csv.NewReader(f)
	rd.FieldsPerRecord = -1
	if _, err := rd.Read(); err != nil {
		if errors.Is(err, io.EOF) {
			w.finish(ctx, b.ID, lease)
		} else {
			w.fail(ctx, b.ID, lease, err)
		}
		return
	}

	var good []model.Payout
	var bad []model.BatchError
	rowNum := 0
	lastRow := b.LastRowNumber
	processed := b.RowsProcessed
	okCount := b.RowsOK
	errCount := b.RowsError
	total := b.RowsTotal

	flush := func(endRow int) bool {
		chunkRows := len(good) + len(bad)
		newProcessed := processed + chunkRows
		newOK := okCount + len(good)
		newErr := errCount + len(bad)
		if total < endRow {
			total = endRow
		}
		var leaseNew time.Time
		var attemptErr error
		for attempt := 0; attempt < 3; attempt++ {
			attemptErr = w.repo.WithTx(ctx, func(ctx context.Context) error {
				if err := w.repo.UpsertPayouts(ctx, b.TenantID, b.ID, good); err != nil {
					return err
				}
				if err := w.repo.InsertBatchErrors(ctx, b.ID, bad); err != nil {
					return err
				}
				nl, ok, err := w.repo.UpdateBatchProgress(ctx, b.ID, lease, endRow, total, newProcessed, newOK, newErr)
				if err != nil {
					return err
				}
				if !ok {
					return errLeaseLost
				}
				leaseNew = nl
				return nil
			})
			if attemptErr == nil {
				break
			}
			if errors.Is(attemptErr, errLeaseLost) {
				slog.Warn("batch lease lost", "batch", b.ID)
				return false
			}
			if ctx.Err() != nil {
				return false
			}
			if attempt < 2 && !sleep(ctx, time.Duration(attempt+1)*200*time.Millisecond) {
				return false
			}
		}
		if attemptErr != nil {
			slog.Error("chunk failed", "batch", b.ID, "err", attemptErr)
			w.fail(ctx, b.ID, lease, attemptErr)
			return false
		}
		lease = leaseNew
		lastRow = endRow
		processed = newProcessed
		okCount = newOK
		errCount = newErr
		good = good[:0]
		bad = bad[:0]
		return true
	}

	for {
		record, err := rd.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		rowNum++
		if rowNum <= lastRow {
			continue
		}
		if err != nil {
			raw := strings.Join(record, ",")
			if raw == "" {
				raw = err.Error()
			}
			bad = append(bad, model.BatchError{RowNumber: rowNum, RawLine: raw, Reason: err.Error()})
		} else if len(record) != 4 {
			bad = append(bad, model.BatchError{RowNumber: rowNum, RawLine: strings.Join(record, ","), Reason: "expected 4 columns"})
		} else {
			ref, recipient, amountStr, tsStr := record[0], record[1], record[2], record[3]
			reason := ""
			if !refPattern.MatchString(ref) {
				reason = "invalid external_ref"
			}
			var amount int64
			if reason == "" {
				amount, err = strconv.ParseInt(amountStr, 10, 64)
				if err != nil || amount <= 0 {
					reason = "invalid amount_cents"
				}
			}
			if reason == "" && !recipients[recipient] {
				reason = "recipient not found"
			}
			var updated time.Time
			if reason == "" {
				updated, err = time.Parse(time.RFC3339Nano, tsStr)
				if err != nil {
					reason = "invalid updated_at"
				}
			}
			if reason != "" {
				bad = append(bad, model.BatchError{RowNumber: rowNum, RawLine: strings.Join(record, ","), Reason: reason})
			} else {
				good = append(good, model.Payout{
					ExternalRef:        ref,
					RecipientAccountID: recipient,
					AmountCents:        amount,
					UpdatedAtSrc:       updated,
				})
			}
		}
		if len(good)+len(bad) >= chunkSize {
			if !flush(rowNum) {
				return
			}
		}
	}
	if len(good)+len(bad) > 0 {
		if !flush(rowNum) {
			return
		}
	}
	w.finish(ctx, b.ID, lease)
}

func (w *Worker) finish(ctx context.Context, id string, lease time.Time) {
	ok, err := w.repo.FinishBatch(ctx, id, lease)
	if err != nil {
		slog.Error("finish batch", "batch", id, "err", err)
		return
	}
	if !ok {
		slog.Warn("finish batch lease lost", "batch", id)
	}
}

func (w *Worker) fail(ctx context.Context, id string, lease time.Time, cause error) {
	if ctx.Err() != nil {
		return
	}
	ok, err := w.repo.FailBatch(ctx, id, cause.Error(), lease)
	if err != nil {
		slog.Error("fail batch", "batch", id, "err", err)
		return
	}
	if !ok {
		slog.Warn("fail batch lease lost", "batch", id)
	}
}

func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

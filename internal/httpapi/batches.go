package httpapi

import (
	"encoding/csv"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"pulsepay/internal/apperr"
	"pulsepay/internal/model"
)

type lineCounter struct {
	lines int
	last  byte
}

func (c *lineCounter) Write(p []byte) (int, error) {
	for _, b := range p {
		if b == '\n' {
			c.lines++
		}
	}
	if len(p) > 0 {
		c.last = p[len(p)-1]
	}
	return len(p), nil
}

func (c *lineCounter) dataRows() int {
	total := c.lines
	if c.last != 0 && c.last != '\n' {
		total++
	}
	if total <= 1 {
		return 0
	}
	return total - 1
}

func batchResp(b model.Batch) model.BatchResponse {
	return model.BatchResponse{
		ID:            b.ID,
		TenantID:      b.TenantID,
		Filename:      b.Filename,
		Status:        b.Status,
		RowsTotal:     b.RowsTotal,
		RowsProcessed: b.RowsProcessed,
		RowsOK:        b.RowsOK,
		RowsError:     b.RowsError,
		Error:         b.Error,
		CreatedAt:     b.CreatedAt,
		StartedAt:     b.StartedAt,
		FinishedAt:    b.FinishedAt,
	}
}

func (s *Server) createBatch(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("id")
	mr, err := r.MultipartReader()
	if err != nil {
		writeErr(w, r, apperr.BadRequest("expected multipart body"))
		return
	}
	if err := os.MkdirAll(s.cfg.UploadDir, 0o755); err != nil {
		writeErr(w, r, err)
		return
	}
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			writeErr(w, r, apperr.BadRequest("invalid multipart body"))
			return
		}
		if part.FormName() != "file" {
			part.Close()
			continue
		}
		filename := filepath.Base(part.FileName())
		if filename == "." || filename == "" {
			filename = "upload.csv"
		}
		tmp, err := os.CreateTemp(s.cfg.UploadDir, "batch-*.csv")
		if err != nil {
			part.Close()
			writeErr(w, r, err)
			return
		}
		counter := &lineCounter{}
		_, copyErr := io.Copy(io.MultiWriter(tmp, counter), part)
		part.Close()
		closeErr := tmp.Close()
		if copyErr != nil || closeErr != nil {
			os.Remove(tmp.Name())
			writeErr(w, r, apperr.BadRequest("could not store upload"))
			return
		}
		b, err := s.svc.CreateBatch(r.Context(), tenant, filename, filepath.Base(tmp.Name()), counter.dataRows())
		if err != nil {
			os.Remove(tmp.Name())
			writeErr(w, r, err)
			return
		}
		writeJSON(w, http.StatusAccepted, batchResp(b))
		return
	}
	writeErr(w, r, apperr.BadRequest("file field required"))
}

func (s *Server) getBatch(w http.ResponseWriter, r *http.Request) {
	b, err := s.svc.GetBatch(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, batchResp(b))
}

func (s *Server) batchErrors(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.svc.GetBatch(r.Context(), id); err != nil {
		writeErr(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+id+`-errors.csv"`)
	cw := csv.NewWriter(w)
	if err := cw.Write([]string{"row_number", "raw_line", "reason"}); err != nil {
		slog.Warn("write error csv header", "err", err)
		return
	}
	cw.Flush()
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	n := 0
	err := s.svc.BatchErrors(r.Context(), id, func(e model.BatchError) error {
		if err := cw.Write([]string{strconv.Itoa(e.RowNumber), e.RawLine, e.Reason}); err != nil {
			return err
		}
		n++
		if n%1000 == 0 {
			cw.Flush()
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}
		return nil
	})
	cw.Flush()
	if err != nil {
		slog.Error("stream batch errors", "err", err, "batch", id)
	}
}

package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"pulsepay/internal/apperr"
	"pulsepay/internal/model"
	"pulsepay/internal/service"
)

func tenantFrom(r *http.Request, bodyTenant string) string {
	if t := r.Header.Get("X-Tenant-Id"); t != "" {
		return t
	}
	return bodyTenant
}

type captureWriter struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func newCaptureWriter() *captureWriter {
	return &captureWriter{header: make(http.Header)}
}

func (c *captureWriter) Header() http.Header {
	return c.header
}

func (c *captureWriter) WriteHeader(status int) {
	c.status = status
}

func (c *captureWriter) Write(p []byte) (int, error) {
	if c.status == 0 {
		c.status = http.StatusOK
	}
	return c.body.Write(p)
}

func (s *Server) idempotency(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("Idempotency-Key")
		if key == "" {
			next.ServeHTTP(w, r)
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			writeErr(w, r, apperr.BadRequest("could not read body"))
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		var req model.TransferRequest
		if err := json.Unmarshal(body, &req); err != nil && r.Header.Get("X-Tenant-Id") == "" {
			writeErr(w, r, apperr.BadRequest("invalid json body"))
			return
		}
		tenant := tenantFrom(r, req.TenantID)
		if tenant == "" {
			writeErr(w, r, apperr.BadRequest("tenant_id required"))
			return
		}
		sum := sha256.Sum256(body)
		hash := hex.EncodeToString(sum[:])
		var failed *service.Result
		res, err := s.svc.IdempotentTransfer(r.Context(), tenant, key, hash, func(ctx context.Context) (service.Result, error) {
			cw := newCaptureWriter()
			next.ServeHTTP(cw, r.WithContext(ctx))
			status := cw.status
			if status == 0 {
				status = http.StatusOK
			}
			out := service.Result{Status: status, Body: cw.body.Bytes()}
			if status >= 400 {
				failed = &out
				return service.Result{}, errors.New("handler returned an error status")
			}
			return out, nil
		})
		if err != nil {
			if failed != nil {
				writeRaw(w, failed.Status, failed.Body)
				return
			}
			writeErr(w, r, err)
			return
		}
		writeRaw(w, res.Status, res.Body)
	})
}

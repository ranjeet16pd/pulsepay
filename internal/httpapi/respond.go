package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"pulsepay/internal/apperr"
	"pulsepay/internal/model"
)

var errInternal = errors.New("internal error")

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Warn("write json", "err", err)
	}
}

func writeRaw(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if _, err := w.Write(body); err != nil {
		slog.Warn("write body", "err", err)
	}
}

func writeErr(w http.ResponseWriter, r *http.Request, err error) {
	status, code, msg := apperr.Status(err)
	if status >= 500 {
		slog.Error("request failed", "err", err, "method", r.Method, "path", r.URL.Path)
	}
	writeJSON(w, status, model.ErrorResponse{Error: msg, Code: code})
}

func decodeJSON(r *http.Request, dst any) error {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		return apperr.BadRequest("invalid json body")
	}
	return nil
}

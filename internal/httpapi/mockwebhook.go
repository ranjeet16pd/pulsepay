package httpapi

import (
	"net/http"
	"time"
)

func (s *Server) mockWebhook(w http.ResponseWriter, r *http.Request) {
	mode, err := s.svc.MockWebhookMode(r.Context(), r.PathValue("tenantId"))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	switch mode {
	case "fail":
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "mock webhook failure"})
	case "slow":
		select {
		case <-r.Context().Done():
			return
		case <-time.After(10 * time.Second):
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	default:
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

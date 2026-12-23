package httpapi

import (
	"net/http"

	"pulsepay/internal/model"
)

func (s *Server) systemBalance(w http.ResponseWriter, r *http.Request) {
	total, err := s.svc.SystemBalance(r.Context())
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, model.SystemBalanceResponse{BalanceCents: total})
}

package httpapi

import (
	"net/http"

	"pulsepay/internal/apperr"
	"pulsepay/internal/model"
)

func (s *Server) createTransfer(w http.ResponseWriter, r *http.Request) {
	var req model.TransferRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, err)
		return
	}
	tenant := tenantFrom(r, req.TenantID)
	if tenant == "" {
		writeErr(w, r, apperr.BadRequest("tenant_id required"))
		return
	}
	t, err := s.svc.CreateTransfer(r.Context(), tenant, req.FromAccount, req.ToAccount, req.AmountCents)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, model.TransferResponse{
		ID:          t.ID,
		TenantID:    t.TenantID,
		FromAccount: t.FromAccount,
		ToAccount:   t.ToAccount,
		AmountCents: t.AmountCents,
		CreatedAt:   t.CreatedAt,
	})
}

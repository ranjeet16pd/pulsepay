package httpapi

import (
	"net/http"
	"strconv"

	"pulsepay/internal/apperr"
	"pulsepay/internal/model"
)

func (s *Server) listPayouts(w http.ResponseWriter, r *http.Request) {
	tenant := r.PathValue("id")
	cursor := r.URL.Query().Get("cursor")
	limit := 50
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			writeErr(w, r, apperr.BadRequest("invalid limit"))
			return
		}
		limit = n
	}
	items, next, err := s.svc.ListPayouts(r.Context(), tenant, cursor, limit)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	resp := make([]model.PayoutResponse, len(items))
	for i, p := range items {
		resp[i] = model.PayoutResponse{
			ID:                 p.ID,
			TenantID:           p.TenantID,
			BatchID:            p.BatchID,
			ExternalRef:        p.ExternalRef,
			RecipientAccountID: p.RecipientAccountID,
			AmountCents:        p.AmountCents,
			UpdatedAtSrc:       p.UpdatedAtSrc,
			State:              p.State,
			Version:            p.Version,
			FeeCents:           p.FeeCents,
			ErrorCode:          p.ErrorCode,
			CreatedAt:          p.CreatedAt,
			SettledAt:          p.SettledAt,
		}
	}
	writeJSON(w, http.StatusOK, model.PayoutsResponse{Items: resp, NextCursor: next})
}

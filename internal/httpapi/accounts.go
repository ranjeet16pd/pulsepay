package httpapi

import (
	"net/http"

	"pulsepay/internal/model"
)

func accountResp(a model.Account) model.AccountResponse {
	return model.AccountResponse{
		ID:           a.ID,
		TenantID:     a.TenantID,
		Kind:         a.Kind,
		BalanceCents: a.BalanceCents,
		UpdatedAt:    a.UpdatedAt,
	}
}

func (s *Server) createAccount(w http.ResponseWriter, r *http.Request) {
	var req model.CreateAccountRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, err)
		return
	}
	tenant := tenantFrom(r, req.TenantID)
	a, err := s.svc.CreateAccount(r.Context(), req.ID, tenant, req.Kind, req.BalanceCents)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, accountResp(a))
}

func (s *Server) getAccount(w http.ResponseWriter, r *http.Request) {
	a, err := s.svc.GetAccount(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, accountResp(a))
}

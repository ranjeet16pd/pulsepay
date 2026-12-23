package httpapi

import (
	"net/http"
	"strconv"

	"pulsepay/internal/apperr"
	"pulsepay/internal/model"
)

func webhookConfigResp(t model.Tenant) model.WebhookConfigResponse {
	return model.WebhookConfigResponse{WebhookURL: t.WebhookURL, MockMode: t.MockMode}
}

func (s *Server) getWebhookConfig(w http.ResponseWriter, r *http.Request) {
	t, err := s.svc.GetWebhookConfig(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, webhookConfigResp(t))
}

func (s *Server) putWebhookConfig(w http.ResponseWriter, r *http.Request) {
	var req model.UpdateWebhookConfigRequest
	if err := decodeJSON(r, &req); err != nil {
		writeErr(w, r, err)
		return
	}
	t, err := s.svc.UpdateWebhookConfig(r.Context(), r.PathValue("id"), req.WebhookURL, req.MockMode)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, webhookConfigResp(t))
}

func webhookEventResp(ev model.WebhookEvent) model.WebhookEventResponse {
	var latency *int64
	if ev.DeliveredAt != nil {
		ms := ev.DeliveredAt.Sub(ev.CreatedAt).Milliseconds()
		latency = &ms
	}
	return model.WebhookEventResponse{
		ID:            ev.ID,
		TenantID:      ev.TenantID,
		PayoutID:      ev.PayoutID,
		Event:         ev.Event,
		StateVersion:  ev.StateVersion,
		Status:        ev.Status,
		Attempts:      ev.Attempts,
		LastStatus:    ev.LastStatus,
		LastError:     ev.LastError,
		NextAttemptAt: ev.NextAttemptAt,
		CreatedAt:     ev.CreatedAt,
		DeliveredAt:   ev.DeliveredAt,
		LatencyMs:     latency,
	}
}

func (s *Server) listWebhookEvents(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := 100
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			writeErr(w, r, apperr.BadRequest("invalid limit"))
			return
		}
		limit = n
	}
	events, err := s.svc.ListWebhookEvents(r.Context(), q.Get("tenant_id"), q.Get("status"), limit)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	resp := make([]model.WebhookEventResponse, len(events))
	for i, ev := range events {
		resp[i] = webhookEventResp(ev)
	}
	writeJSON(w, http.StatusOK, model.WebhookEventsResponse{Events: resp})
}

func (s *Server) replayWebhookEvent(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, r, apperr.BadRequest("invalid event id"))
		return
	}
	ev, err := s.svc.ReplayWebhookEvent(r.Context(), id)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, webhookEventResp(ev))
}

package httpapi

import (
	"net/http"

	"pulsepay/internal/model"
)

func (s *Server) analytics(w http.ResponseWriter, r *http.Request) {
	a, cacheStatus, err := s.svc.Analytics(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	top := make([]model.RecipientTotalResponse, len(a.TopRecipients))
	for i, t := range a.TopRecipients {
		top[i] = model.RecipientTotalResponse{
			RecipientAccountID: t.RecipientAccountID,
			PayoutCount:        t.PayoutCount,
			VolumeCents:        t.VolumeCents,
		}
	}
	w.Header().Set("X-Cache", cacheStatus)
	writeJSON(w, http.StatusOK, model.AnalyticsResponse{
		VolumeCents:   a.VolumeCents,
		PayoutCount:   a.PayoutCount,
		FailureRate:   a.FailureRate,
		TopRecipients: top,
	})
}

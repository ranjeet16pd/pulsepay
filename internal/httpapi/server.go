package httpapi

import (
	"io/fs"
	"log/slog"
	"net/http"

	"pulsepay/internal/config"
	"pulsepay/internal/service"
)

type Server struct {
	svc    *service.Service
	cfg    config.Config
	static fs.FS
	mux    *http.ServeMux
}

func New(svc *service.Service, cfg config.Config, static fs.FS) *Server {
	s := &Server{svc: svc, cfg: cfg, static: static, mux: http.NewServeMux()}
	s.registerRoutes()
	return s
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("POST /accounts", s.createAccount)
	s.mux.HandleFunc("GET /accounts/{id}", s.getAccount)
	s.mux.Handle("POST /transfers", s.idempotency(http.HandlerFunc(s.createTransfer)))
	s.mux.HandleFunc("POST /tenants/{id}/payout-batches", s.createBatch)
	s.mux.HandleFunc("GET /payout-batches/{id}", s.getBatch)
	s.mux.HandleFunc("GET /payout-batches/{id}/errors", s.batchErrors)
	s.mux.HandleFunc("GET /tenants/{id}/payouts", s.listPayouts)
	s.mux.HandleFunc("GET /tenants/{id}/analytics", s.analytics)
	s.mux.HandleFunc("GET /tenants/{id}/webhooks/config", s.getWebhookConfig)
	s.mux.HandleFunc("PUT /tenants/{id}/webhooks/config", s.putWebhookConfig)
	s.mux.HandleFunc("GET /webhooks/events", s.listWebhookEvents)
	s.mux.HandleFunc("POST /webhooks/events/{id}/replay", s.replayWebhookEvent)
	s.mux.HandleFunc("POST /mock-webhook/{tenantId}", s.mockWebhook)
	s.mux.HandleFunc("GET /system/balance", s.systemBalance)
	if s.static != nil {
		s.mux.Handle("GET /", http.FileServer(http.FS(s.static)))
	}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if p := recover(); p != nil {
			slog.Error("panic in handler", "err", p, "path", r.URL.Path)
			writeErr(w, r, errInternal)
		}
	}()
	s.mux.ServeHTTP(w, r)
}

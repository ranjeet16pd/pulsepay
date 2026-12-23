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
	return s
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

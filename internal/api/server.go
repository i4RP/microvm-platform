package api

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/i4RP/microvm-platform/internal/config"
	"github.com/i4RP/microvm-platform/internal/metrics"
	"github.com/i4RP/microvm-platform/internal/scheduler"
	"github.com/i4RP/microvm-platform/internal/storage"
	"github.com/i4RP/microvm-platform/internal/vm"
)

type Server struct {
	cfg       *config.Config
	vmMgr     *vm.Manager
	scheduler *scheduler.Scheduler
	storageMgr *storage.Manager
	metrics   *metrics.Collector
	httpSrv   *http.Server
	logger    *slog.Logger
}

func NewServer(
	cfg *config.Config,
	vmMgr *vm.Manager,
	sched *scheduler.Scheduler,
	storageMgr *storage.Manager,
	metricsCollector *metrics.Collector,
	logger *slog.Logger,
) *Server {
	return &Server{
		cfg:        cfg,
		vmMgr:      vmMgr,
		scheduler:  sched,
		storageMgr: storageMgr,
		metrics:    metricsCollector,
		logger:     logger,
	}
}

func (s *Server) Start() error {
	mux := http.NewServeMux()
	s.registerRoutes(mux)

	addr := fmt.Sprintf("%s:%d", s.cfg.Server.Host, s.cfg.Server.Port)
	s.httpSrv = &http.Server{
		Addr:         addr,
		Handler:      s.middlewareChain(mux),
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	s.logger.Info("API server starting", "addr", addr)
	return s.httpSrv.ListenAndServe()
}

func (s *Server) Shutdown(ctx context.Context) error {
	s.logger.Info("API server shutting down")
	return s.httpSrv.Shutdown(ctx)
}

func (s *Server) registerRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/health", s.handleHealth)

	mux.HandleFunc("POST /api/v1/vms", s.handleCreateVM)
	mux.HandleFunc("GET /api/v1/vms", s.handleListVMs)
	mux.HandleFunc("GET /api/v1/vms/{id}", s.handleGetVM)
	mux.HandleFunc("POST /api/v1/vms/{id}/start", s.handleStartVM)
	mux.HandleFunc("POST /api/v1/vms/{id}/stop", s.handleStopVM)
	mux.HandleFunc("DELETE /api/v1/vms/{id}", s.handleDeleteVM)

	mux.HandleFunc("POST /api/v1/nodes", s.handleRegisterNode)
	mux.HandleFunc("GET /api/v1/nodes", s.handleListNodes)

	mux.HandleFunc("GET /api/v1/images", s.handleListImages)

	mux.HandleFunc("GET /api/v1/metrics", s.metrics.HTTPHandler())
	mux.HandleFunc("GET /api/v1/usage", s.handleGetUsage)
}

func (s *Server) middlewareChain(next http.Handler) http.Handler {
	return s.loggingMiddleware(s.metricsMiddleware(next))
}

func (s *Server) loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		wrapped := &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}
		next.ServeHTTP(wrapped, r)
		s.logger.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", wrapped.statusCode,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}

func (s *Server) metricsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.metrics.RecordAPIRequest()
		next.ServeHTTP(w, r)
	})
}

type responseWriter struct {
	http.ResponseWriter
	statusCode int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}

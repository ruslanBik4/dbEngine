// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command x402-server serves the dbEngine code generation API on its own: an
// AI agent (or any client) posts SQL CREATE TABLE statements and gets models
// and data-access code for C# (Dapper), Rust (sqlx), Kotlin (Exposed) or C++
// (SOCI). Every generation is paid per call in USDC with the x402 protocol.
//
// Configuration is read from the environment, see x402pay.LoadConfig; PORT is
// the listen port (default 8080).
//
// Endpoints: POST /v1/generate (paid), POST /v1/preview, GET /, GET /openapi.json,
// GET /healthz (free).
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	x402http "github.com/x402-foundation/x402/go/v2/http"

	"github.com/ruslanBik4/dbEngine/generators/codegenapi"
	"github.com/ruslanBik4/dbEngine/mcpserver"
	"github.com/ruslanBik4/dbEngine/x402pay"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("stopped", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := x402pay.LoadConfig(os.Getenv)
	if err != nil {
		return err
	}

	var paywall *x402pay.Paywall
	if cfg.Free {
		logger.Warn("X402_FREE=1: payments are off, do not run it so in public")
	} else {
		if paywall, err = x402pay.New(cfg, codegenapi.GeneratePath, nil); err != nil {
			return err
		}
		if reason := paywall.Dropped(); reason != "" {
			logger.Warn(reason)
		}
		if err := paywall.Initialize(context.Background()); err != nil {
			if x402http.IsFatalStartupInitError(err) {
				return err
			}
			logger.Warn("facilitator is not reachable yet, the first paid request retries", "err", err)
		}
	}

	addr := ":" + valueOr(os.Getenv("PORT"), "8080")
	srv := &http.Server{
		Addr:              addr,
		Handler:           newService(cfg, logger).handler(paywall),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      90 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	networks := []string{cfg.Network}
	if paywall != nil {
		networks = paywall.Networks()
	}
	logger.Info("listening", "addr", addr, "networks", networks, "price", cfg.Price,
		"facilitator", cfg.FacilitatorURL, "free", cfg.Free)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}

	shutdown, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	return srv.Shutdown(shutdown)
}

func valueOr(v, def string) string {
	if v == "" {
		return def
	}

	return v
}

type service struct {
	cfg *x402pay.Config
	log *slog.Logger
}

func newService(cfg *x402pay.Config, logger *slog.Logger) *service {
	return &service{cfg: cfg, log: logger}
}

func (s *service) handler(paywall *x402pay.Paywall) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, codegenapi.Info("", s.cfg.Payment()))
	})
	mux.HandleFunc("GET "+codegenapi.HealthPath, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET "+codegenapi.OpenAPIPath, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, codegenapi.OpenAPI(s.cfg.PublicURL, "", s.cfg.Payment()))
	})
	mux.HandleFunc("POST "+codegenapi.PreviewPath, s.preview)
	mux.HandleFunc("POST "+codegenapi.GeneratePath, s.generate)
	mux.Handle(codegenapi.MCPPath, mcpserver.New(mcpserver.Options{Name: "dbengine-codegen", Limits: s.cfg.Limits,
		NoGenerate: true, GenerateNote: codegenapi.MCPNote(s.cfg.PublicURL, "")}))

	var h http.Handler = mux
	if paywall != nil {
		h = paywall.Middleware()(h)
	}

	return s.middleware(h)
}

// middleware limits the body, recovers panics and logs requests.
func (s *service) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		r.Body = http.MaxBytesReader(rec, r.Body, int64(s.cfg.Limits.MaxDDLBytes)+16<<10)
		defer func() {
			if p := recover(); p != nil {
				s.log.Error("panic", "path", r.URL.Path, "panic", p)
				writeJSON(rec, http.StatusInternalServerError, map[string]string{"error": "internal error"})
			}
			s.log.Info("request", "method", r.Method, "path", r.URL.Path, "status", rec.status,
				"ms", time.Since(start).Milliseconds())
		}()
		next.ServeHTTP(rec, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (s *service) preview(w http.ResponseWriter, r *http.Request) {
	var req codegenapi.Request
	if !s.decode(w, r, &req) {
		return
	}
	sch, err := s.cfg.Limits.Parse(&req, false)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, codegenapi.PreviewOf(sch, &req))
}

func (s *service) generate(w http.ResponseWriter, r *http.Request) {
	var req codegenapi.Request
	if !s.decode(w, r, &req) {
		return
	}
	sch, err := s.cfg.Limits.Parse(&req, true)
	if err != nil {
		s.fail(w, err)
		return
	}
	res, err := codegenapi.Generate(sch, &req)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.log.Info("generated", "language", req.Language, "database", req.Database, "design", req.Format,
		"tables", len(res.Tables), "files", len(res.Files))
	writeJSON(w, http.StatusOK, res)
}

func (s *service) decode(w http.ResponseWriter, r *http.Request, req *codegenapi.Request) bool {
	if err := json.NewDecoder(r.Body).Decode(req); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "request body is too large"})
			return false
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body must be JSON: " + err.Error()})
		return false
	}

	return true
}

func (s *service) fail(w http.ResponseWriter, err error) {
	if codegenapi.IsBadRequest(err) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.log.Error("generate", "err", err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command x402-server is a paid HTTP API over the dbEngine generators: an AI
// agent (or any client) posts SQL CREATE TABLE statements and gets models and
// data-access code for C# (Dapper), Rust (sqlx), Kotlin (Exposed) or C++ (SOCI).
// Every generation is paid per call in USDC with the x402 protocol; the route
// carries Bazaar discovery metadata, so x402 marketplaces index it after the
// first settled payment.
//
// Configuration (environment):
//
//	X402_PAY_TO           wallet (0x...) that receives the payments - required
//	X402_NETWORK          eip155:84532 (Base Sepolia, default) or eip155:8453 (Base)
//	X402_PRICE            price of one generation, default "$0.01"
//	X402_FACILITATOR_URL  default https://x402.org/facilitator (testnet), or the
//	                      CDP facilitator when CDP keys are set
//	CDP_API_KEY_ID        CDP API key for the CDP facilitator (needed for mainnet
//	CDP_API_KEY_SECRET    and for the CDP Bazaar / agentic.market listing)
//	PUBLIC_URL            https://... address agents use, put into the metadata
//	PORT                  listen port, default 8080
//	MAX_DDL_BYTES         default 262144
//	MAX_TABLES            default 300
//	X402_FREE=1           no payments - local development only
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

	x402 "github.com/x402-foundation/x402/go/v2"
	x402http "github.com/x402-foundation/x402/go/v2/http"
	"github.com/x402-foundation/x402/go/v2/http/nethttp"
	evm "github.com/x402-foundation/x402/go/v2/mechanisms/evm/exact/server"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("stopped", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := loadConfig(osGetenv)
	if err != nil {
		return err
	}

	var paywall func(http.Handler) http.Handler
	if cfg.Free {
		logger.Warn("X402_FREE=1: payments are off, do not run it so in public")
	} else {
		fc := &x402http.FacilitatorConfig{URL: cfg.FacilitatorURL, Timeout: 60 * time.Second}
		if cfg.CDPKeyID != "" {
			a, err := newCDPAuth(cfg.FacilitatorURL, cfg.CDPKeyID, cfg.CDPKeySecret)
			if err != nil {
				return err
			}
			fc.AuthProvider = a
		}
		if paywall, err = cfg.paywall(x402http.NewHTTPFacilitatorClient(fc)); err != nil {
			return err
		}
	}

	srv := &http.Server{
		Addr:              cfg.Addr,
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
	logger.Info("listening", "addr", cfg.Addr, "network", cfg.Network, "price", cfg.Price,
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

// paywall is the x402 middleware for the paid route.
func (cfg *config) paywall(facilitator x402.FacilitatorClient) (func(http.Handler) http.Handler, error) {
	routes, err := cfg.routes()
	if err != nil {
		return nil, err
	}

	return nethttp.X402Payment(nethttp.Config{
		Routes:      routes,
		Facilitator: facilitator,
		Schemes:     []nethttp.SchemeConfig{{Network: x402.Network(cfg.Network), Server: evm.NewExactEvmScheme()}},
		Timeout:     60 * time.Second,
	}), nil
}

type service struct {
	cfg *config
	log *slog.Logger
}

func newService(cfg *config, logger *slog.Logger) *service { return &service{cfg: cfg, log: logger} }

func (s *service) handler(paywall func(http.Handler) http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, s.cfg.info()) })
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /openapi.json", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, s.cfg.openAPI())
	})
	mux.HandleFunc("POST "+previewPath, s.preview)
	mux.HandleFunc("POST "+generatePath, s.generate)

	var h http.Handler = mux
	if paywall != nil {
		h = paywall(h)
	}

	return s.middleware(h)
}

// middleware limits the body, recovers panics and logs requests.
func (s *service) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		r.Body = http.MaxBytesReader(rec, r.Body, int64(s.cfg.MaxDDLBytes)+16<<10)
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
	var req generateRequest
	if !s.decode(w, r, &req) {
		return
	}
	sch, err := s.cfg.parse(&req, false)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, preview(sch, req.Database))
}

func (s *service) generate(w http.ResponseWriter, r *http.Request) {
	var req generateRequest
	if !s.decode(w, r, &req) {
		return
	}
	sch, err := s.cfg.parse(&req, true)
	if err != nil {
		s.fail(w, err)
		return
	}
	res, err := generate(sch, &req)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.log.Info("generated", "language", req.Language, "database", req.Database, "tables", len(res.Tables),
		"files", len(res.Files))
	writeJSON(w, http.StatusOK, res)
}

func (s *service) decode(w http.ResponseWriter, r *http.Request, req *generateRequest) bool {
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
	var bad errBadRequest
	if errors.As(err, &bad) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": bad.msg})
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

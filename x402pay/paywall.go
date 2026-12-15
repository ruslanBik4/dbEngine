// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Package x402pay takes payments for the dbEngine code generation API
// (generators/codegenapi) with the x402 protocol: USDC per call, verified and
// settled by a facilitator, with Bazaar discovery metadata so x402
// marketplaces can index the route.
//
// A Paywall protects one route. Use Middleware with net/http (see
// cmd/x402-server) or Wrap with fasthttp handlers, such as the httpgo routes of
// the gozaurus gate. Payments are settled only after a successful (< 400)
// answer, so a request with bad input is not charged.
//
// The package is a separate Go module, so the x402 and Ethereum dependencies
// never reach users of the dbEngine library.
package x402pay

import (
	"context"
	"net/http"
	"time"

	x402 "github.com/x402-foundation/x402/go/v2"
	"github.com/x402-foundation/x402/go/v2/extensions/bazaar"
	extypes "github.com/x402-foundation/x402/go/v2/extensions/types"
	x402http "github.com/x402-foundation/x402/go/v2/http"
	"github.com/x402-foundation/x402/go/v2/http/nethttp"
	evm "github.com/x402-foundation/x402/go/v2/mechanisms/evm/exact/server"
	"github.com/x402-foundation/x402/go/v2/mechanisms/svm"
	svmserver "github.com/x402-foundation/x402/go/v2/mechanisms/svm/exact/server"

	"github.com/ruslanBik4/dbEngine/generators/codegenapi"
)

// Paywall takes x402 payments for one route: the generate route of the
// code generation API (New), or another paid route (NewRoute).
type Paywall struct {
	server   *x402http.HTTPServer
	path     string
	timeout  time.Duration
	networks []string
	dropped  string
}

// Route describes a paid route to x402 marketplaces (Bazaar discovery
// metadata): what it does, an example request and answer and their JSON
// Schemas. The price is cfg.Price of the paywall.
type Route struct {
	Name        string
	Description string
	Tags        []string
	// MimeType of the answer; "application/json" when empty
	MimeType        string
	ExampleRequest  map[string]any
	RequestSchema   map[string]any
	ExampleResponse map[string]any
	ResponseSchema  map[string]any
}

// CodegenRoute is the generate route of the dbEngine code generation API.
func CodegenRoute() Route {
	return Route{
		Name:            codegenapi.Name,
		Description:     codegenapi.Description,
		Tags:            codegenapi.Tags,
		ExampleRequest:  codegenapi.ExampleRequest,
		RequestSchema:   codegenapi.RequestSchema,
		ExampleResponse: codegenapi.ExampleResponse,
		ResponseSchema:  codegenapi.ResponseSchema,
	}
}

// New makes the paywall of the generate route at path ("/v1/generate" or
// "/api/codegen/v1/generate"). facilitator nil means cfg.Facilitator().
// Call Initialize before serving.
func New(cfg *Config, path string, facilitator x402.FacilitatorClient) (*Paywall, error) {
	return NewRoute(cfg, path, CodegenRoute(), facilitator)
}

// NewRoute makes the paywall of another paid POST route at path, at the price
// cfg.Price, described to marketplaces by r. Several paywalls may share one
// wallet, each with its own Config (price) and path.
//
// With cfg.SolanaPayTo set, the route also takes payments on Solana when the
// facilitator supports them; when it says it does not, NewRoute clears
// cfg.SolanaPayTo, so cfg.Payment() matches, and Dropped says why.
func NewRoute(cfg *Config, path string, r Route, facilitator x402.FacilitatorClient) (*Paywall, error) {
	if err := cfg.Check(); err != nil {
		return nil, err
	}
	if facilitator == nil {
		var err error
		if facilitator, err = cfg.Facilitator(); err != nil {
			return nil, err
		}
	}
	dropped := dropUnsupportedSolana(cfg, facilitator)

	routes, err := RoutesOf(cfg, path, r)
	if err != nil {
		return nil, err
	}
	bazaar.ValidateBazaarRouteExtensions(routes)

	server := x402http.Newx402HTTPResourceServer(routes, x402.WithFacilitatorClient(facilitator))
	server.RegisterExtension(bazaar.BazaarResourceServerExtension)
	server.Register(x402.Network(cfg.Network), evm.NewExactEvmScheme())
	networks := []string{cfg.Network}
	if cfg.SolanaPayTo != "" {
		var sc *svm.ServerConfig
		if cfg.SolanaRPCURL != "" {
			sc = &svm.ServerConfig{RPCURL: cfg.SolanaRPCURL}
		}
		server.Register(x402.Network(cfg.SolanaNetwork), svmserver.NewExactSvmScheme(sc))
		networks = append(networks, cfg.SolanaNetwork)
	}

	return &Paywall{server: server, path: path, timeout: 60 * time.Second, networks: networks, dropped: dropped}, nil
}

// dropUnsupportedSolana asks the facilitator whether it settles exact USDC
// payments on cfg.SolanaNetwork and turns Solana off when it says no, so an
// unsupported network never stops the Base payments. A facilitator that does
// not answer is trusted: Initialize checks again.
func dropUnsupportedSolana(cfg *Config, facilitator x402.FacilitatorClient) string {
	if cfg.SolanaPayTo == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	supported, err := facilitator.GetSupported(ctx)
	if err != nil {
		return ""
	}
	for _, k := range supported.Kinds {
		if k.X402Version == 2 && k.Scheme == svm.SchemeExact && string(k.Network) == cfg.SolanaNetwork {
			return ""
		}
	}
	cfg.SolanaPayTo = ""

	return "the facilitator " + cfg.FacilitatorURL + " does not settle exact payments on " + cfg.SolanaNetwork +
		": Solana payments are off"
}

// Routes is the paid route at path with its price and Bazaar discovery
// metadata (input and output JSON Schemas, examples, name, tags).
func Routes(cfg *Config, path string) (x402http.RoutesConfig, error) {
	return RoutesOf(cfg, path, CodegenRoute())
}

// RoutesOf is the paid route at path with its price and the discovery
// metadata of r.
func RoutesOf(cfg *Config, path string, r Route) (x402http.RoutesConfig, error) {
	ext, err := bazaar.DeclareDiscoveryExtension(extypes.MethodPOST, r.ExampleRequest,
		r.RequestSchema, extypes.BodyTypeJSON,
		&extypes.OutputConfig{Example: r.ExampleResponse, Schema: r.ResponseSchema})
	if err != nil {
		return nil, err
	}
	mime := r.MimeType
	if mime == "" {
		mime = "application/json"
	}

	accepts := x402http.PaymentOptions{
		{Scheme: "exact", PayTo: cfg.PayTo, Price: cfg.Price, Network: x402.Network(cfg.Network)},
	}
	if cfg.SolanaPayTo != "" {
		accepts = append(accepts, x402http.PaymentOption{Scheme: "exact", PayTo: cfg.SolanaPayTo, Price: cfg.Price,
			Network: x402.Network(cfg.SolanaNetwork)})
	}
	route := x402http.RouteConfig{
		Accepts:     accepts,
		Description: r.Description,
		MimeType:    mime,
		ServiceName: r.Name,
		Tags:        r.Tags,
		Extensions:  map[string]any{extypes.BAZAAR.Key(): ext},
	}
	if cfg.PublicURL != "" {
		route.Resource = cfg.PublicURL + path
	}

	return x402http.RoutesConfig{"POST " + path: route}, nil
}

// Initialize fetches what the facilitator supports and checks the route
// against it. A failed check is fatal for the route; a network error is not
// (the next paid request retries), see x402http.IsFatalStartupInitError.
func (p *Paywall) Initialize(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	return p.server.Initialize(ctx)
}

// Path of the paid route.
func (p *Paywall) Path() string { return p.path }

// Networks the route takes payments on, as CAIP-2 ids: the EVM network first.
func (p *Paywall) Networks() []string { return p.networks }

// Dropped says why Solana payments were turned off ("" when they were not).
func (p *Paywall) Dropped() string { return p.dropped }

// Middleware is the net/http middleware: requests to other routes pass through.
func (p *Paywall) Middleware() func(http.Handler) http.Handler {
	return nethttp.PaymentMiddlewareFromHTTPServer(p.server,
		nethttp.WithSyncFacilitatorOnStart(false), nethttp.WithTimeout(p.timeout))
}

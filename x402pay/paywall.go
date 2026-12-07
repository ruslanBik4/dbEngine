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

	"github.com/ruslanBik4/dbEngine/generators/codegenapi"
)

// Paywall takes x402 payments for the generate route.
type Paywall struct {
	server  *x402http.HTTPServer
	path    string
	timeout time.Duration
}

// New makes the paywall of the generate route at path ("/v1/generate" or
// "/api/codegen/v1/generate"). facilitator nil means cfg.Facilitator().
// Call Initialize before serving.
func New(cfg *Config, path string, facilitator x402.FacilitatorClient) (*Paywall, error) {
	if err := cfg.Check(); err != nil {
		return nil, err
	}
	if facilitator == nil {
		var err error
		if facilitator, err = cfg.Facilitator(); err != nil {
			return nil, err
		}
	}

	routes, err := Routes(cfg, path)
	if err != nil {
		return nil, err
	}
	bazaar.ValidateBazaarRouteExtensions(routes)

	server := x402http.Newx402HTTPResourceServer(routes, x402.WithFacilitatorClient(facilitator))
	server.RegisterExtension(bazaar.BazaarResourceServerExtension)
	server.Register(x402.Network(cfg.Network), evm.NewExactEvmScheme())

	return &Paywall{server: server, path: path, timeout: 60 * time.Second}, nil
}

// Routes is the paid route at path with its price and Bazaar discovery
// metadata (input and output JSON Schemas, examples, name, tags).
func Routes(cfg *Config, path string) (x402http.RoutesConfig, error) {
	ext, err := bazaar.DeclareDiscoveryExtension(extypes.MethodPOST, codegenapi.ExampleRequest,
		codegenapi.RequestSchema, extypes.BodyTypeJSON,
		&extypes.OutputConfig{Example: codegenapi.ExampleResponse, Schema: codegenapi.ResponseSchema})
	if err != nil {
		return nil, err
	}

	route := x402http.RouteConfig{
		Accepts: x402http.PaymentOptions{
			{Scheme: "exact", PayTo: cfg.PayTo, Price: cfg.Price, Network: x402.Network(cfg.Network)},
		},
		Description: codegenapi.Description,
		MimeType:    "application/json",
		ServiceName: codegenapi.Name,
		Tags:        codegenapi.Tags,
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

// Middleware is the net/http middleware: requests to other routes pass through.
func (p *Paywall) Middleware() func(http.Handler) http.Handler {
	return nethttp.PaymentMiddlewareFromHTTPServer(p.server,
		nethttp.WithSyncFacilitatorOnStart(false), nethttp.WithTimeout(p.timeout))
}

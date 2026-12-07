// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package x402pay

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/valyala/fasthttp"
	x402 "github.com/x402-foundation/x402/go/v2"
	x402http "github.com/x402-foundation/x402/go/v2/http"
)

// Handler is a fasthttp handler that returns the value to write as the answer,
// as httpgo's apis.ApiRouteHandler does.
type Handler = func(ctx *fasthttp.RequestCtx) (any, error)

// Wrap takes the payment before next runs and settles it after next answers
// without an error and with a status below 400. Without a valid payment it
// answers 402 with the payment requirements (an HTML paywall for browsers)
// and next is not called. Requests to other routes go straight to next.
//
// The answer of next is returned as is, so the framework writes it; the
// settlement goes into the PAYMENT-RESPONSE header.
func (p *Paywall) Wrap(next Handler) Handler {
	return func(ctx *fasthttp.RequestCtx) (any, error) {
		reqCtx := x402http.HTTPRequestContext{
			Adapter:     fasthttpAdapter{ctx},
			Path:        string(ctx.URI().PathOriginal()),
			DecodedPath: string(ctx.Path()),
			Method:      string(ctx.Method()),
		}
		if !p.server.RequiresPayment(reqCtx) {
			return next(ctx)
		}

		c, cancel := context.WithTimeout(ctx, p.timeout)
		defer cancel()

		result := p.server.ProcessHTTPRequest(c, reqCtx, nil)
		switch result.Type {
		case x402http.ResultNoPaymentRequired:
			return next(ctx)
		case x402http.ResultPaymentError:
			return writeInstructions(ctx, result.Response), nil
		}

		// payment verified
		var (
			resp any
			err  error
		)
		if result.SkipHandler != nil {
			resp = result.SkipHandler.Body
		} else {
			resp, err = p.run(ctx, next, &result)
		}
		if err != nil || ctx.Response.StatusCode() >= fasthttp.StatusBadRequest {
			status := ctx.Response.StatusCode()
			if err != nil && status < fasthttp.StatusBadRequest {
				status = fasthttp.StatusInternalServerError
			}
			headers := p.server.ResolveCancelledSettlement(result.CancellationDispatcher,
				x402.VerifiedPaymentCancelOptions{Reason: x402.CancellationReasonHandlerFailed, ResponseStatus: status},
				result.BeforeHandlerSettlement, result.PaymentPayload, responseHeaders(ctx))
			setHeaders(ctx, headers)

			return resp, err
		}

		body, _ := json.Marshal(resp)
		settle := p.server.ProcessSettlement(c, *result.PaymentPayload, *result.PaymentRequirements, nil,
			&x402http.HTTPTransportContext{Request: &reqCtx, ResponseBody: body, ResponseHeaders: responseHeaders(ctx)},
			result.DeclaredExtensions, result.BeforeHandlerSettlement, "")
		if !settle.Success {
			ctx.Response.Header.Reset()
			setHeaders(ctx, settle.Headers)
			if settle.Response != nil {
				return writeInstructions(ctx, settle.Response), nil
			}
			ctx.SetStatusCode(fasthttp.StatusPaymentRequired)
			ctx.SetContentType("application/json")

			return map[string]string{"error": x402.ErrCodeSettlementFailed}, nil
		}

		setHeaders(ctx, settle.Headers)
		ctx.Response.Header.Set("Cache-Control",
			x402http.WithPrivateCacheControl(string(ctx.Response.Header.Peek("Cache-Control"))))

		return resp, nil
	}
}

// run calls next, canceling the verified payment when next panics.
func (p *Paywall) run(ctx *fasthttp.RequestCtx, next Handler, result *x402http.HTTPProcessResult) (resp any, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			recErr, ok := rec.(error)
			if !ok {
				recErr = fmt.Errorf("%v", rec)
			}
			headers := p.server.ResolveCancelledSettlement(result.CancellationDispatcher,
				x402.VerifiedPaymentCancelOptions{Reason: x402.CancellationReasonHandlerThrew, Err: recErr},
				result.BeforeHandlerSettlement, result.PaymentPayload, responseHeaders(ctx))
			setHeaders(ctx, headers)
			panic(rec)
		}
	}()

	return next(ctx)
}

// writeInstructions sets status and headers of a 402 (or other) answer and
// returns its body for the framework to write.
func writeInstructions(ctx *fasthttp.RequestCtx, r *x402http.HTTPResponseInstructions) any {
	setHeaders(ctx, r.Headers)
	ctx.SetStatusCode(r.Status)
	if r.IsHTML {
		ctx.SetContentType("text/html; charset=utf-8")
		return fmt.Sprint(r.Body)
	}
	if text, ok := r.Body.(string); ok && strings.HasPrefix(strings.ToLower(r.Headers["Content-Type"]), "text/plain") {
		return text
	}
	ctx.SetContentType("application/json")
	if r.Body == nil {
		return map[string]any{}
	}

	return r.Body
}

func setHeaders(ctx *fasthttp.RequestCtx, headers map[string]string) {
	for k, v := range headers {
		ctx.Response.Header.Set(k, v)
	}
}

func responseHeaders(ctx *fasthttp.RequestCtx) http.Header {
	h := http.Header{}
	for k, v := range ctx.Response.Header.All() {
		h.Add(string(k), string(v))
	}

	return h
}

// fasthttpAdapter is the x402http.HTTPAdapter of a fasthttp request.
type fasthttpAdapter struct{ ctx *fasthttp.RequestCtx }

func (a fasthttpAdapter) GetHeader(name string) string {
	return string(a.ctx.Request.Header.Peek(name))
}

func (a fasthttpAdapter) GetMethod() string { return string(a.ctx.Method()) }

func (a fasthttpAdapter) GetPath() string { return string(a.ctx.Path()) }

func (a fasthttpAdapter) GetURL() string {
	scheme := "http"
	if a.ctx.IsTLS() || strings.EqualFold(string(a.ctx.Request.Header.Peek("X-Forwarded-Proto")), "https") {
		scheme = "https"
	}

	return scheme + "://" + string(a.ctx.Host()) + string(a.ctx.RequestURI())
}

func (a fasthttpAdapter) GetAcceptHeader() string {
	return string(a.ctx.Request.Header.Peek(fasthttp.HeaderAccept))
}

func (a fasthttpAdapter) GetUserAgent() string { return string(a.ctx.UserAgent()) }

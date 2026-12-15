// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package x402pay

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/ethereum/go-ethereum/crypto"
	"github.com/gagliardetto/solana-go"
	"github.com/golang-jwt/jwt/v5"
	"github.com/valyala/fasthttp"
	"github.com/valyala/fasthttp/fasthttputil"
	x402 "github.com/x402-foundation/x402/go/v2"
	x402http "github.com/x402-foundation/x402/go/v2/http"
	evmclient "github.com/x402-foundation/x402/go/v2/mechanisms/evm/exact/client"
	"github.com/x402-foundation/x402/go/v2/mechanisms/svm"
	evmsigners "github.com/x402-foundation/x402/go/v2/signers/evm"
	"github.com/x402-foundation/x402/go/v2/types"
)

const payTo = "0x1111111111111111111111111111111111111111"

func TestConfig(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		err  string
	}{
		{"no wallet", map[string]string{}, "X402_PAY_TO"},
		{"bad price", map[string]string{"X402_PAY_TO": payTo, "X402_PRICE": "0.01"}, "X402_PRICE"},
		{"mainnet on testnet facilitator", map[string]string{"X402_PAY_TO": payTo, "X402_NETWORK": "base"}, "testnet only"},
		{"half CDP key", map[string]string{"X402_PAY_TO": payTo, "CDP_API_KEY_ID": "x"}, "CDP_API_KEY_SECRET"},
		{"plain http public URL", map[string]string{"X402_PAY_TO": payTo, "PUBLIC_URL": "http://codegen.example.com"}, "https"},
		{"bad limit", map[string]string{"X402_FREE": "1", "MAX_TABLES": "-1"}, "positive"},
		{"testnet", map[string]string{"X402_PAY_TO": payTo}, ""},
		{"mainnet on CDP", map[string]string{"X402_PAY_TO": payTo, "X402_NETWORK": "base", "CDP_API_KEY_ID": "id",
			"CDP_API_KEY_SECRET": "secret"}, ""},
		{"free", map[string]string{"X402_FREE": "1"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := LoadConfig(func(k string) string { return tc.env[k] })
			switch {
			case tc.err == "" && err != nil:
				t.Fatal(err)
			case tc.err != "" && (err == nil || !strings.Contains(err.Error(), tc.err)):
				t.Fatalf("want error with %q, got %v", tc.err, err)
			case tc.name == "mainnet on CDP" && (cfg.Network != BaseMainnet || cfg.FacilitatorURL != CDPFacilitator):
				t.Fatalf("network %s facilitator %s", cfg.Network, cfg.FacilitatorURL)
			case tc.name == "testnet" && (cfg.Network != BaseSepolia || cfg.FacilitatorURL != TestnetFacilitator):
				t.Fatalf("network %s facilitator %s", cfg.Network, cfg.FacilitatorURL)
			}
		})
	}
}

// fakeFacilitator accepts every payment and counts settlements; with solana
// set it also settles exact payments on Solana devnet.
type fakeFacilitator struct {
	settled atomic.Int32
	solana  bool
}

func (f *fakeFacilitator) Verify(_ context.Context, payload, _ []byte) (*x402.VerifyResponse, error) {
	var p types.PaymentPayload
	if err := json.Unmarshal(payload, &p); err != nil {
		return &x402.VerifyResponse{IsValid: false, InvalidReason: err.Error()}, nil
	}

	return &x402.VerifyResponse{IsValid: true, Payer: "0xpayer"}, nil
}

func (f *fakeFacilitator) Settle(context.Context, []byte, []byte) (*x402.SettleResponse, error) {
	f.settled.Add(1)

	return &x402.SettleResponse{Success: true, Transaction: "0xtx", Network: BaseSepolia, Payer: "0xpayer"}, nil
}

func (f *fakeFacilitator) GetSupported(context.Context) (x402.SupportedResponse, error) {
	kinds := []x402.SupportedKind{{X402Version: 2, Scheme: "exact", Network: BaseSepolia}}
	if f.solana {
		kinds = append(kinds, x402.SupportedKind{X402Version: 2, Scheme: "exact", Network: SolanaDevnet,
			Extra: map[string]any{"feePayer": feePayer}})
	}

	return x402.SupportedResponse{Kinds: kinds, Extensions: []string{"bazaar"}}, nil
}

// feePayer is the Solana address the fake facilitator pays fees from.
const feePayer = "CKPKJWNdJEqa81x7CkZ14BVPiY6y16Sxs7owznqtWYp5"

func testPaywall(t *testing.T, path string) (*Paywall, *fakeFacilitator) {
	t.Helper()
	cfg, err := LoadConfig(func(k string) string {
		return map[string]string{"X402_PAY_TO": payTo, "X402_PRICE": "$0.02", "PUBLIC_URL": "https://codegen.example.com"}[k]
	})
	if err != nil {
		t.Fatal(err)
	}
	fac := &fakeFacilitator{}
	p, err := New(cfg, path, fac)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}

	return p, fac
}

// payingClient pays with a throwaway wallet (the fake facilitator accepts it).
func payingClient(t *testing.T, base *http.Client) *http.Client {
	t.Helper()
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	signer, err := evmsigners.NewClientSignerFromPrivateKey("0x" + hex.EncodeToString(crypto.FromECDSA(key)))
	if err != nil {
		t.Fatal(err)
	}

	return x402http.WrapHTTPClientWithPayment(base,
		x402http.Newx402HTTPClient(x402.Newx402Client().Register("eip155:*", evmclient.NewExactEvmScheme(signer, nil))))
}

func post(t *testing.T, c *http.Client, url, body string) (int, http.Header, string) {
	t.Helper()
	resp, err := c.Post(url, "application/json", bytes.NewBufferString(body))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var b bytes.Buffer
	_, _ = b.ReadFrom(resp.Body)

	return resp.StatusCode, resp.Header, b.String()
}

// checkRequired decodes the PAYMENT-REQUIRED header of a 402.
func checkRequired(t *testing.T, header http.Header, resource string) {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(header.Get("Payment-Required"))
	if err != nil {
		t.Fatal(err)
	}
	var required map[string]any
	if err := json.Unmarshal(raw, &required); err != nil {
		t.Fatal(err)
	}
	accepts := required["accepts"].([]any)[0].(map[string]any)
	if accepts["payTo"] != payTo || accepts["amount"] != "20000" || accepts["network"] != BaseSepolia {
		t.Errorf("accepts: %v", accepts)
	}
	if got := required["resource"].(map[string]any)["url"]; got != resource {
		t.Errorf("resource %v, want %s", got, resource)
	}
	if _, ok := required["extensions"].(map[string]any)["bazaar"]; !ok {
		t.Errorf("no bazaar extension: %v", required["extensions"])
	}
}

const goodBody = `{"ok":true}`

func TestNetHTTP(t *testing.T) {
	p, fac := testPaywall(t, "/v1/generate")
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/generate", func(w http.ResponseWriter, r *http.Request) {
		var b bytes.Buffer
		_, _ = b.ReadFrom(r.Body)
		if b.String() == "bad" {
			http.Error(w, "bad input", http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(goodBody))
	})
	mux.HandleFunc("POST /v1/preview", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("free")) })
	srv := httptest.NewServer(p.Middleware()(mux))
	defer srv.Close()

	status, header, _ := post(t, srv.Client(), srv.URL+"/v1/generate", "x")
	if status != http.StatusPaymentRequired {
		t.Fatalf("unpaid: %d", status)
	}
	checkRequired(t, header, "https://codegen.example.com/v1/generate")

	if status, _, body := post(t, srv.Client(), srv.URL+"/v1/preview", "x"); status != http.StatusOK || body != "free" {
		t.Errorf("free route: %d %s", status, body)
	}

	client := payingClient(t, srv.Client())
	status, header, body := post(t, client, srv.URL+"/v1/generate", "x")
	if status != http.StatusOK || body != goodBody || header.Get("Payment-Response") == "" || fac.settled.Load() != 1 {
		t.Fatalf("paid: %d %q settled %d", status, body, fac.settled.Load())
	}
	if status, _, _ := post(t, client, srv.URL+"/v1/generate", "bad"); status != http.StatusBadRequest || fac.settled.Load() != 1 {
		t.Errorf("failed paid request: %d, settled %d", status, fac.settled.Load())
	}
}

// serveFasthttp serves h, writing its answer as httpgo does, on an in-memory listener.
func serveFasthttp(t *testing.T, h Handler) *http.Client {
	t.Helper()
	ln := fasthttputil.NewInmemoryListener()
	srv := &fasthttp.Server{ReadBufferSize: 16 << 10, Handler: func(ctx *fasthttp.RequestCtx) {
		resp, err := h(ctx)
		if err != nil {
			if ctx.Response.StatusCode() < fasthttp.StatusBadRequest {
				ctx.SetStatusCode(fasthttp.StatusInternalServerError)
			}
			ctx.SetBodyString(err.Error())
			return
		}
		switch r := resp.(type) {
		case string:
			ctx.SetBodyString(r)
		default:
			b, _ := json.Marshal(r)
			ctx.SetBody(b)
		}
	}}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = ln.Close() })

	return &http.Client{Transport: &http.Transport{
		DialContext: func(context.Context, string, string) (net.Conn, error) { return ln.Dial() },
	}}
}

func TestFasthttp(t *testing.T) {
	p, fac := testPaywall(t, "/api/codegen/v1/generate")
	var called atomic.Int32
	c := serveFasthttp(t, p.Wrap(func(ctx *fasthttp.RequestCtx) (any, error) {
		called.Add(1)
		switch string(ctx.PostBody()) {
		case "bad":
			ctx.SetStatusCode(fasthttp.StatusBadRequest)
			return map[string]string{"error": "bad input"}, nil
		case "fail":
			return nil, context.Canceled
		}
		if string(ctx.Path()) == "/api/codegen/v1/preview" {
			return "free", nil
		}
		return map[string]bool{"ok": true}, nil
	}))
	const url = "http://gate/api/codegen/v1/generate"

	status, header, _ := post(t, c, url, "x")
	if status != http.StatusPaymentRequired || called.Load() != 0 {
		t.Fatalf("unpaid: %d, handler called %d times", status, called.Load())
	}
	checkRequired(t, header, "https://codegen.example.com/api/codegen/v1/generate")

	if status, _, body := post(t, c, "http://gate/api/codegen/v1/preview", "x"); status != http.StatusOK || body != "free" {
		t.Errorf("free route: %d %s", status, body)
	}

	client := payingClient(t, c)
	status, header, body := post(t, client, url, "x")
	if status != http.StatusOK || body != goodBody || header.Get("Payment-Response") == "" || fac.settled.Load() != 1 {
		t.Fatalf("paid: %d %q settled %d", status, body, fac.settled.Load())
	}
	for _, input := range []string{"bad", "fail"} {
		if status, _, _ := post(t, client, url, input); status < 400 || fac.settled.Load() != 1 {
			t.Errorf("%s paid request: %d, settled %d", input, status, fac.settled.Load())
		}
	}
}

func TestCDPAuth(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	secret := string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der}))

	a, err := newCDPAuth(CDPFacilitator, "organizations/o/apiKeys/k", secret)
	if err != nil {
		t.Fatal(err)
	}
	h, err := a.GetAuthHeaders(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for want, headers := range map[string]map[string]string{
		"POST api.cdp.coinbase.com/platform/v2/x402/verify":   h.Verify,
		"POST api.cdp.coinbase.com/platform/v2/x402/settle":   h.Settle,
		"GET api.cdp.coinbase.com/platform/v2/x402/supported": h.Supported,
	} {
		token := strings.TrimPrefix(headers["Authorization"], "Bearer ")
		claims := jwt.MapClaims{}
		if _, err := jwt.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) { return &key.PublicKey, nil }); err != nil {
			t.Fatalf("%s: %v", want, err)
		}
		if uris, _ := claims["uris"].([]any); len(uris) != 1 || uris[0] != want {
			t.Errorf("uris %v, want %s", claims["uris"], want)
		}
	}
}

func TestNewRoute(t *testing.T) {
	cfg, err := LoadConfig(func(k string) string {
		return map[string]string{"X402_PAY_TO": payTo, "X402_PRICE": "$0.02", "PUBLIC_URL": "https://gate.example.com"}[k]
	})
	if err != nil {
		t.Fatal(err)
	}
	r := Route{
		Name:            "backend generator",
		Description:     "a Go project from a design",
		Tags:            []string{"backend"},
		MimeType:        "application/zip",
		ExampleRequest:  map[string]any{"design": "Table t {\n id int [pk]\n}"},
		RequestSchema:   map[string]any{"type": "object", "properties": map[string]any{"design": map[string]any{"type": "string"}}},
		ExampleResponse: map[string]any{"name": "app"},
		ResponseSchema:  map[string]any{"type": "object"},
	}
	routes, err := RoutesOf(cfg, "/api/backend/v1/source", r)
	if err != nil {
		t.Fatal(err)
	}
	rc, ok := routes["POST /api/backend/v1/source"]
	if !ok || rc.Description != r.Description || rc.MimeType != "application/zip" || rc.ServiceName != r.Name ||
		rc.Resource != "https://gate.example.com/api/backend/v1/source" {
		t.Fatalf("%+v", routes)
	}

	fac := &fakeFacilitator{}
	p, err := NewRoute(cfg, "/api/backend/v1/source", r, fac)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}
	c := serveFasthttp(t, p.Wrap(func(*fasthttp.RequestCtx) (any, error) { return map[string]bool{"ok": true}, nil }))
	status, header, _ := post(t, c, "http://gate/api/backend/v1/source", "x")
	if status != http.StatusPaymentRequired {
		t.Fatalf("unpaid: %d", status)
	}
	checkRequired(t, header, "https://gate.example.com/api/backend/v1/source")
	if status, _, body := post(t, payingClient(t, c), "http://gate/api/backend/v1/source", "x"); status != http.StatusOK ||
		body != goodBody || fac.settled.Load() != 1 {
		t.Fatalf("paid: %d %s settled %d", status, body, fac.settled.Load())
	}

	// New is the code generation route
	codegen, err := Routes(cfg, "/v1/generate")
	if err != nil || codegen["POST /v1/generate"].ServiceName != CodegenRoute().Name {
		t.Errorf("codegen route: %v %v", codegen, err)
	}
}

func solanaWallet(t *testing.T) string {
	t.Helper()

	return solana.NewWallet().PublicKey().String()
}

func TestSolanaConfig(t *testing.T) {
	wallet := solanaWallet(t)
	tokenAccount, _, err := solana.FindAssociatedTokenAddress(solana.MustPublicKeyFromBase58(wallet),
		solana.MustPublicKeyFromBase58(svm.USDCDevnetAddress))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		env     map[string]string
		network string
		problem string
	}{
		{map[string]string{"X402_SOLANA_PAY_TO": wallet}, SolanaDevnet, ""},
		{map[string]string{"X402_SOLANA_PAY_TO": wallet, "X402_SOLANA_NETWORK": "solana-devnet"}, SolanaDevnet, ""},
		{map[string]string{"X402_SOLANA_PAY_TO": wallet, "X402_NETWORK": "base", "CDP_API_KEY_ID": "id",
			"CDP_API_KEY_SECRET": "secret"}, SolanaMainnet, ""},
		{map[string]string{"X402_SOLANA_PAY_TO": wallet, "X402_SOLANA_NETWORK": "solana"}, SolanaMainnet,
			"go with Base mainnet"},
		{map[string]string{"X402_SOLANA_PAY_TO": wallet, "X402_NETWORK": "base", "X402_SOLANA_NETWORK": "devnet",
			"CDP_API_KEY_ID": "id", "CDP_API_KEY_SECRET": "secret"}, SolanaDevnet, "goes with Base Sepolia"},
		{map[string]string{"X402_SOLANA_PAY_TO": payTo}, SolanaDevnet, "base58 address"},
		{map[string]string{"X402_SOLANA_PAY_TO": tokenAccount.String()}, SolanaDevnet, "not a token account"},
		{map[string]string{"X402_SOLANA_PAY_TO": wallet, "X402_SOLANA_NETWORK": "eip155:1"}, "eip155:1",
			"not a Solana network"},
	} {
		c.env["X402_PAY_TO"] = payTo
		cfg, err := LoadConfig(func(k string) string { return c.env[k] })
		if c.problem == "" {
			if err != nil || cfg.SolanaNetwork != c.network || cfg.SolanaPayTo != wallet {
				t.Errorf("%v: %+v %v", c.env, cfg, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), c.problem) {
			t.Errorf("%v: error %v, want %q", c.env, err, c.problem)
		}
	}
}

func TestSolanaPayments(t *testing.T) {
	wallet := solanaWallet(t)
	newPaywall := func(fac *fakeFacilitator) (*Config, *Paywall) {
		t.Helper()
		cfg, err := LoadConfig(func(k string) string {
			return map[string]string{"X402_PAY_TO": payTo, "X402_PRICE": "$0.02", "PUBLIC_URL": "https://codegen.example.com",
				"X402_SOLANA_PAY_TO": wallet}[k]
		})
		if err != nil {
			t.Fatal(err)
		}
		p, err := New(cfg, "/v1/generate", fac)
		if err != nil {
			t.Fatal(err)
		}
		if err := p.Initialize(context.Background()); err != nil {
			t.Fatal(err)
		}

		return cfg, p
	}

	fac := &fakeFacilitator{solana: true}
	cfg, p := newPaywall(fac)
	if got := p.Networks(); len(got) != 2 || got[1] != SolanaDevnet || p.Dropped() != "" {
		t.Fatalf("networks %v, dropped %q", got, p.Dropped())
	}
	c := serveFasthttp(t, p.Wrap(func(*fasthttp.RequestCtx) (any, error) { return map[string]bool{"ok": true}, nil }))
	status, header, _ := post(t, c, "http://gate/v1/generate", "x")
	if status != http.StatusPaymentRequired {
		t.Fatalf("unpaid: %d", status)
	}
	checkRequired(t, header, "https://codegen.example.com/v1/generate")
	accepts := requiredAccepts(t, header)
	if len(accepts) != 2 {
		t.Fatalf("accepts: %v", accepts)
	}
	sol := accepts[1]
	if sol["network"] != SolanaDevnet || sol["payTo"] != wallet || sol["amount"] != "20000" ||
		sol["asset"] != svm.USDCDevnetAddress || sol["extra"].(map[string]any)["feePayer"] != feePayer {
		t.Errorf("solana accepts: %v", sol)
	}
	// an EVM wallet still pays on Base
	if status, _, body := post(t, payingClient(t, c), "http://gate/v1/generate", "x"); status != http.StatusOK ||
		body != goodBody || fac.settled.Load() != 1 {
		t.Fatalf("paid: %d %s settled %d", status, body, fac.settled.Load())
	}
	if pay := cfg.Payment(); len(pay.Alternatives) != 1 || pay.Alternatives[0].PayTo != wallet {
		t.Errorf("payment: %+v", pay)
	}

	// a facilitator without Solana: Base payments go on, Solana is dropped
	cfg, p = newPaywall(&fakeFacilitator{})
	if got := p.Networks(); len(got) != 1 || got[0] != BaseSepolia || !strings.Contains(p.Dropped(), SolanaDevnet) ||
		cfg.SolanaPayTo != "" || len(cfg.Payment().Alternatives) != 0 {
		t.Fatalf("networks %v, dropped %q, cfg %+v", got, p.Dropped(), cfg)
	}
	c = serveFasthttp(t, p.Wrap(func(*fasthttp.RequestCtx) (any, error) { return map[string]bool{"ok": true}, nil }))
	if _, header, _ := post(t, c, "http://gate/v1/generate", "x"); len(requiredAccepts(t, header)) != 1 {
		t.Errorf("accepts: %v", requiredAccepts(t, header))
	}
}

func requiredAccepts(t *testing.T, header http.Header) []map[string]any {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(header.Get("Payment-Required"))
	if err != nil {
		t.Fatal(err)
	}
	var required struct{ Accepts []map[string]any }
	if err := json.Unmarshal(raw, &required); err != nil {
		t.Fatal(err)
	}

	return required.Accepts
}

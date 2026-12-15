// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	x402 "github.com/x402-foundation/x402/go/v2"

	"github.com/ruslanBik4/dbEngine/x402pay"
)

const testKey = "0x4c0883a69102937d6231471b5dbb6204fe5129617082792ae468d01a3f362318"

// TestRun: a route that answers without 402 is called once; -o gets the whole
// answer, -H the headers, -body the body
func TestRun(t *testing.T) {
	big := bytes.Repeat([]byte("PK\x03\x04zip"), 1000)
	var gotAuth, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotAuth, gotBody = r.Header.Get("Authorization"), string(b)
		w.Header().Set("Content-Type", "application/zip")
		_, _ = w.Write(big)
	}))
	defer srv.Close()

	dir := t.TempDir()
	body := filepath.Join(dir, "req.json")
	if err := os.WriteFile(body, []byte(`{"design":"Table t {\n id int [pk]\n}","name":"shop"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "shop.zip")
	var stdout bytes.Buffer
	err := run(options{url: srv.URL, body: body, out: out, max: "$3", headers: headers{"Authorization: Bearer bk_x"}},
		testKey, &stdout)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(out); !bytes.Equal(got, big) {
		t.Errorf("the answer in the file: %d bytes, want %d", len(got), len(big))
	}
	if gotAuth != "Bearer bk_x" || !strings.Contains(gotBody, `"name":"shop"`) {
		t.Errorf("sent %q %q", gotAuth, gotBody)
	}
	if !strings.Contains(stdout.String(), "written to "+out) || !strings.Contains(stdout.String(), "payer: 0x") {
		t.Errorf("stdout: %s", stdout.String())
	}
}

func TestRunErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"bad design"}`))
	}))
	defer srv.Close()
	out := filepath.Join(t.TempDir(), "x.zip")

	for name, c := range map[string]struct {
		o   options
		key string
	}{
		"no url":    {options{}, testKey},
		"no key":    {options{url: srv.URL}, ""},
		"bad key":   {options{url: srv.URL}, "0x12"},
		"bad max":   {options{url: srv.URL, max: "three"}, testKey},
		"400":       {options{url: srv.URL, out: out}, testKey},
		"no a file": {options{url: srv.URL, body: "/nothing/here.json"}, testKey},
	} {
		if err := run(c.o, c.key, io.Discard); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("the answer of a failed call was written")
	}
	var h headers
	if h.Set("no colon") == nil || h.Set("X-A: b") != nil {
		t.Error("headers")
	}
}

// fakeFacilitator accepts every payment and counts settlements.
type fakeFacilitator struct{ settled int }

func (*fakeFacilitator) Verify(context.Context, []byte, []byte) (*x402.VerifyResponse, error) {
	return &x402.VerifyResponse{IsValid: true, Payer: "0xpayer"}, nil
}

func (f *fakeFacilitator) Settle(context.Context, []byte, []byte) (*x402.SettleResponse, error) {
	f.settled++
	return &x402.SettleResponse{Success: true, Transaction: "0xtx", Network: x402pay.BaseSepolia, Payer: "0xpayer"}, nil
}

func (*fakeFacilitator) GetSupported(context.Context) (x402.SupportedResponse, error) {
	return x402.SupportedResponse{Kinds: []x402.SupportedKind{{X402Version: 2, Scheme: "exact", Network: x402pay.BaseSepolia}}}, nil
}

// TestPaidAboveOneDollar: a $3 route is paid only with -max of $3 or more
func TestPaidAboveOneDollar(t *testing.T) {
	cfg, err := x402pay.LoadConfig(func(k string) string {
		return map[string]string{"X402_PAY_TO": "0x1111111111111111111111111111111111111111", "X402_PRICE": "$3"}[k]
	})
	if err != nil {
		t.Fatal(err)
	}
	fac := &fakeFacilitator{}
	pay, err := x402pay.NewRoute(cfg, "/v1/deploy", x402pay.Route{Name: "test", Description: "test",
		RequestSchema: map[string]any{"type": "object"}, ResponseSchema: map[string]any{"type": "object"}}, fac)
	if err != nil {
		t.Fatal(err)
	}
	if err := pay.Initialize(context.Background()); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(pay.Middleware()(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"name":"shop","manage_token":"bk_x"}`))
	})))
	defer srv.Close()

	if err := run(options{url: srv.URL + "/v1/deploy"}, testKey, io.Discard); err == nil || fac.settled != 0 {
		t.Errorf("paid $3 without -max: %v, settled %d", err, fac.settled)
	}
	out := filepath.Join(t.TempDir(), "deploy.json")
	if err := run(options{url: srv.URL + "/v1/deploy", max: "3", out: out}, testKey, io.Discard); err != nil || fac.settled != 1 {
		t.Fatalf("with -max 3: %v, settled %d", err, fac.settled)
	}
	if got, _ := os.ReadFile(out); !strings.Contains(string(got), "bk_x") {
		t.Errorf("answer: %s", got)
	}
}

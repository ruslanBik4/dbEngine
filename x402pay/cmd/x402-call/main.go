// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command x402-call makes one paid call to an x402 endpoint: to test a
// deployment, to trigger the Bazaar indexing (it needs one settled payment),
// or to buy from a paid API such as the code generation API or the gozaurus
// backend generator. The buyer's private key is read from BUYER_PRIVATE_KEY (a
// 0x... hex key of a wallet holding a little USDC on the endpoint's network);
// use a separate wallet with a small balance, never the wallet that receives
// the payments, and never paste the key into a chat.
//
//	BUYER_PRIVATE_KEY=0x... go run ./cmd/x402-call -url https://gomc.dev/api/codegen/v1/generate
//	BUYER_PRIVATE_KEY=0x... go run ./cmd/x402-call -url https://gomc.dev/api/backend/v1/source \
//	    -body shop.json -o shop.zip
//	BUYER_PRIVATE_KEY=0x... go run ./cmd/x402-call -url https://gomc.dev/api/backend/v1/deploy \
//	    -body shop.json -max '$3' -o deploy.json
//
// Without -body it sends the example request of the code generation API.
// Without -o it prints the start of the answer; with -o the whole answer
// (a zip, JSON) goes into the file. -max raises the limit of one payment,
// $1 by default (the x402 SDK refuses more): the client pays at most that.
// -H adds a header, for example the manage token of a deploy:
// -H "Authorization: Bearer bk_...". A free route (an answer without 402) is
// called once and costs nothing.
package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	x402 "github.com/x402-foundation/x402/go/v2"
	x402http "github.com/x402-foundation/x402/go/v2/http"
	evmclient "github.com/x402-foundation/x402/go/v2/mechanisms/evm/exact/client"
	evmsigners "github.com/x402-foundation/x402/go/v2/signers/evm"

	"github.com/ruslanBik4/dbEngine/generators/codegenapi"
)

var (
	regKey = regexp.MustCompile(`^(0x)?[0-9a-fA-F]{64}$`)
	regMax = regexp.MustCompile(`^\$?\d+(\.\d+)?$`)
)

// headers are the -H flags
type headers []string

func (h *headers) String() string { return strings.Join(*h, "; ") }

func (h *headers) Set(v string) error {
	if name, _, ok := strings.Cut(v, ":"); !ok || strings.TrimSpace(name) == "" {
		return fmt.Errorf("a header is Name: value, got %q", v)
	}
	*h = append(*h, v)

	return nil
}

type options struct {
	url, body, out, max string
	headers             headers
	timeout             time.Duration
}

func main() {
	var o options
	flag.StringVar(&o.url, "url", "", "x402 endpoint to call (POST)")
	flag.StringVar(&o.body, "body", "", "file with the JSON body; default: the codegen example request")
	flag.StringVar(&o.out, "o", "", "write the whole answer into this file (a zip, JSON); default: print its start")
	flag.StringVar(&o.max, "max", "", "the most to pay for this call, such as $3 (the SDK's limit is $1)")
	flag.Var(&o.headers, "H", "a header to send, Name: value (repeat for more)")
	flag.DurationVar(&o.timeout, "timeout", 3*time.Minute, "how long to wait for the answer")
	flag.Parse()
	if err := run(o, os.Getenv("BUYER_PRIVATE_KEY"), os.Stdout); err != nil {
		//goland:noinspection GoUnhandledErrorResult
		fmt.Fprintln(os.Stderr, "x402-call:", err) //nolint:errcheck
		os.Exit(1)
	}
}

func run(o options, key string, stdout io.Writer) error {
	if o.url == "" {
		return fmt.Errorf("-url is required")
	}
	if key == "" {
		return fmt.Errorf("set BUYER_PRIVATE_KEY to the 0x... private key of the paying wallet")
	}
	if !regKey.MatchString(key) {
		return fmt.Errorf("BUYER_PRIVATE_KEY must be the wallet's private key: 0x and 64 hex digits (got %d characters)", len(key))
	}
	if o.max != "" && !regMax.MatchString(o.max) {
		return fmt.Errorf("-max is a dollar amount such as $3, got %q", o.max)
	}
	if o.timeout <= 0 {
		o.timeout = 3 * time.Minute
	}
	body, err := json.Marshal(codegenapi.ExampleRequest)
	if o.body != "" {
		body, err = os.ReadFile(o.body)
	}
	if err != nil {
		return err
	}

	p := func(a ...any) {
		//goland:noinspection GoUnhandledErrorResult
		fmt.Fprintln(stdout, a...) //nolint:errcheck
	}
	signer, err := evmsigners.NewClientSignerFromPrivateKey(key)
	if err != nil {
		return fmt.Errorf("private key: %w", err)
	}
	p("payer:", signer.Address())
	var clientOpts []x402.ClientOption
	if o.max != "" {
		max := o.max
		if !strings.HasPrefix(max, "$") {
			max = "$" + max
		}
		clientOpts = append(clientOpts, x402.WithSpendControls(x402.SpendControls{MaxAmountPerPayment: max}))
	}
	client := x402http.WrapHTTPClientWithPayment(&http.Client{Timeout: o.timeout},
		x402http.Newx402HTTPClient(x402.Newx402Client(clientOpts...).Register("eip155:*", evmclient.NewExactEvmScheme(signer, nil))))

	req, err := http.NewRequest(http.MethodPost, o.url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	for _, h := range o.headers {
		name, value, _ := strings.Cut(h, ":")
		req.Header.Set(strings.TrimSpace(name), strings.TrimSpace(value))
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	answer, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	p("status:", resp.Status)
	if settle := resp.Header.Get("Payment-Response"); settle != "" {
		if raw, err := base64.StdEncoding.DecodeString(settle); err == nil {
			p("settlement:", string(raw))
		}
	}
	if ext := resp.Header.Get("Extension-Responses"); ext != "" {
		if raw, err := base64.StdEncoding.DecodeString(ext); err == nil {
			p("extensions:", string(raw))
		}
	}

	if o.out != "" && resp.StatusCode < 300 {
		if err := os.WriteFile(o.out, answer, 0o600); err != nil {
			return err
		}
		p(fmt.Sprintf("answer: %d bytes (%s) written to %s", len(answer), resp.Header.Get("Content-Type"), o.out))
	} else {
		if len(answer) > 600 {
			answer = append(answer[:600], "..."...)
		}
		p(string(answer))
	}
	if resp.StatusCode >= 300 {
		return fmt.Errorf("the call did not succeed (%s); an answer of 400 or more is not charged", resp.Status)
	}

	return nil
}

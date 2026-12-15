// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Command x402-call makes one paid call to an x402 endpoint, for example to
// test a deployment or to trigger the Bazaar indexing, which needs one settled
// payment. The buyer's private key is read from BUYER_PRIVATE_KEY (a 0x... hex
// key of a wallet holding a little USDC on the endpoint's network); use a
// separate test wallet, never the wallet that receives the payments.
//
//	BUYER_PRIVATE_KEY=0x... go run ./cmd/x402-call -url https://gomc.dev/api/codegen/v1/generate
//
// Without -body it sends the example request of the code generation API.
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
	"time"

	x402 "github.com/x402-foundation/x402/go/v2"
	x402http "github.com/x402-foundation/x402/go/v2/http"
	evmclient "github.com/x402-foundation/x402/go/v2/mechanisms/evm/exact/client"
	evmsigners "github.com/x402-foundation/x402/go/v2/signers/evm"

	"github.com/ruslanBik4/dbEngine/generators/codegenapi"
)

var regKey = regexp.MustCompile(`^(0x)?[0-9a-fA-F]{64}$`)

func main() {
	url := flag.String("url", "", "x402 endpoint to call (POST)")
	bodyFile := flag.String("body", "", "file with the JSON body; default: the codegen example request")
	flag.Parse()
	if err := run(*url, *bodyFile); err != nil {
		//goland:noinspection GoUnhandledErrorResult
		fmt.Fprintln(os.Stderr, "x402-call:", err) //nolint:errcheck
		os.Exit(1)
	}
}

func run(url, bodyFile string) error {
	if url == "" {
		return fmt.Errorf("-url is required")
	}
	key := os.Getenv("BUYER_PRIVATE_KEY")
	if key == "" {
		return fmt.Errorf("set BUYER_PRIVATE_KEY to the 0x... private key of the paying test wallet")
	}

	body, err := json.Marshal(codegenapi.ExampleRequest)
	if bodyFile != "" {
		body, err = os.ReadFile(bodyFile)
	}
	if err != nil {
		return err
	}

	if !regKey.MatchString(key) {
		return fmt.Errorf("BUYER_PRIVATE_KEY must be the wallet's private key: 0x and 64 hex digits (got %d characters)", len(key))
	}
	signer, err := evmsigners.NewClientSignerFromPrivateKey(key)
	if err != nil {
		return fmt.Errorf("private key: %w", err)
	}
	fmt.Println("payer:", signer.Address())

	client := x402http.WrapHTTPClientWithPayment(&http.Client{Timeout: 2 * time.Minute},
		x402http.Newx402HTTPClient(x402.Newx402Client().Register("eip155:*", evmclient.NewExactEvmScheme(signer, nil))))
	resp, err := client.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	answer, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	fmt.Println("status:", resp.Status)
	if settle := resp.Header.Get("Payment-Response"); settle != "" {
		if raw, err := base64.StdEncoding.DecodeString(settle); err == nil {
			fmt.Println("settlement:", string(raw))
		}
	}
	if ext := resp.Header.Get("Extension-Responses"); ext != "" {
		if raw, err := base64.StdEncoding.DecodeString(ext); err == nil {
			fmt.Println("extensions:", string(raw))
		}
	}
	if len(answer) > 600 {
		answer = append(answer[:600], "..."...)
	}
	fmt.Println(string(answer))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("the call was not paid (%s)", resp.Status)
	}

	return nil
}

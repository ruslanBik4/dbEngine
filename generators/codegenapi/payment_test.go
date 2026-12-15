// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package codegenapi

import (
	"strings"
	"testing"
)

func TestPaymentAlternatives(t *testing.T) {
	pay := Payment{Network: "eip155:8453", Price: "$0.10", PayTo: "0xabc",
		Alternatives: []PaymentOption{{Network: "solana:5eykt4UsFv8P8NJdTREpY1vzqKqZKvdp", PayTo: "So1ana"}}}
	if got := pay.Networks(); len(got) != 2 || got[1] != pay.Alternatives[0].Network {
		t.Fatalf("networks %v", got)
	}

	protocols := PaymentInfo(pay)["protocols"].([]any)
	if len(protocols) != 2 {
		t.Fatalf("protocols %v", protocols)
	}
	if n := protocols[1].(map[string]any)["x402"].(map[string]any)["network"]; n != pay.Alternatives[0].Network {
		t.Errorf("second protocol %v", n)
	}

	alt := Info("/api/codegen", pay)["payment"].(map[string]any)["alternatives"].([]map[string]any)
	if len(alt) != 1 || alt[0]["payTo"] != "So1ana" {
		t.Errorf("info alternatives %v", alt)
	}

	desc := OpenAPI("https://gomc.dev", "/api/codegen", pay)["info"].(map[string]any)["description"].(string)
	if !strings.Contains(desc, "eip155:8453 or solana:") {
		t.Errorf("description %q", desc)
	}

	// one network: as before
	one := Payment{Network: "eip155:8453", Price: "$0.10", PayTo: "0xabc"}
	if _, ok := Info("", one)["payment"].(map[string]any)["alternatives"]; ok {
		t.Error("alternatives without Solana")
	}
	if len(PaymentInfo(one)["protocols"].([]any)) != 1 {
		t.Error("protocols without Solana")
	}
}

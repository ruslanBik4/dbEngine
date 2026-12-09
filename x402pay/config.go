// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package x402pay

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	x402 "github.com/x402-foundation/x402/go/v2"
	x402http "github.com/x402-foundation/x402/go/v2/http"

	"github.com/ruslanBik4/dbEngine/generators/codegenapi"
)

// Networks, as CAIP-2 ids.
const (
	BaseSepolia = "eip155:84532"
	BaseMainnet = "eip155:8453"
)

// Facilitators.
const (
	TestnetFacilitator = "https://x402.org/facilitator"
	CDPFacilitator     = "https://api.cdp.coinbase.com/platform/v2/x402"
)

// Config of the payments and of the API limits, usually read from the
// environment by LoadConfig.
type Config struct {
	PublicURL      string // https://codegen.example.com, the site agents call (PUBLIC_URL)
	PayTo          string // wallet that receives USDC (X402_PAY_TO)
	Network        string // CAIP-2 network id (X402_NETWORK)
	Price          string // price of one generation, "$0.01" (X402_PRICE)
	FacilitatorURL string // X402_FACILITATOR_URL
	CDPKeyID       string // CDP_API_KEY_ID
	CDPKeySecret   string // CDP_API_KEY_SECRET
	Free           bool   // no payments, for local development only (X402_FREE=1)
	ContactEmail   string // owner contact in the OpenAPI info, for indexers such as x402scan (X402_CONTACT_EMAIL)
	Limits         codegenapi.Limits
}

var regAddress = regexp.MustCompile(`^0x[0-9a-fA-F]{40}$`)

// LoadConfig reads the configuration with getenv (os.Getenv) and checks it.
//
//	X402_PAY_TO           wallet (0x...) that receives the payments - required
//	X402_NETWORK          eip155:84532 / base-sepolia (default) or eip155:8453 / base
//	X402_PRICE            price of one generation, default "$0.01"
//	X402_FACILITATOR_URL  default https://x402.org/facilitator (testnet), or the
//	                      CDP facilitator when CDP keys are set
//	CDP_API_KEY_ID        CDP API key for the CDP facilitator: needed for mainnet
//	CDP_API_KEY_SECRET    and for the CDP Bazaar / agentic.market listing
//	PUBLIC_URL            https://... address agents use, put into the metadata
//	X402_CONTACT_EMAIL    owner's e-mail in the OpenAPI info (x402scan checks ownership with it)
//	MAX_DDL_BYTES         default 262144
//	MAX_TABLES            default 300
//	X402_FREE=1           no payments - local development only
func LoadConfig(getenv func(string) string) (*Config, error) {
	cfg := &Config{
		PublicURL:    strings.TrimRight(strings.TrimSpace(getenv("PUBLIC_URL")), "/"),
		PayTo:        strings.TrimSpace(getenv("X402_PAY_TO")),
		Network:      valueOr(getenv("X402_NETWORK"), BaseSepolia),
		Price:        valueOr(getenv("X402_PRICE"), "$0.01"),
		CDPKeyID:     strings.TrimSpace(getenv("CDP_API_KEY_ID")),
		CDPKeySecret: getenv("CDP_API_KEY_SECRET"),
		Free:         getenv("X402_FREE") == "1",
		ContactEmail: strings.TrimSpace(getenv("X402_CONTACT_EMAIL")),
		Limits:       codegenapi.DefaultLimits,
	}

	var err error
	if cfg.Limits.MaxDDLBytes, err = intOr(getenv("MAX_DDL_BYTES"), cfg.Limits.MaxDDLBytes); err != nil {
		return nil, err
	}
	if cfg.Limits.MaxTables, err = intOr(getenv("MAX_TABLES"), cfg.Limits.MaxTables); err != nil {
		return nil, err
	}

	switch strings.ToLower(cfg.Network) {
	case "base-sepolia":
		cfg.Network = BaseSepolia
	case "base":
		cfg.Network = BaseMainnet
	}

	cfg.FacilitatorURL = strings.TrimSpace(getenv("X402_FACILITATOR_URL"))
	if cfg.FacilitatorURL == "" {
		cfg.FacilitatorURL = TestnetFacilitator
		if cfg.CDPKeyID != "" {
			cfg.FacilitatorURL = CDPFacilitator
		}
	}

	if cfg.Free {
		return cfg, nil
	}

	return cfg, cfg.Check()
}

// Check reports what is wrong with a configuration that takes payments.
func (cfg *Config) Check() error {
	var problems []string
	if !regAddress.MatchString(cfg.PayTo) {
		problems = append(problems, "X402_PAY_TO must be the 0x... address of the wallet that receives USDC")
	}
	if !strings.HasPrefix(cfg.Price, "$") {
		problems = append(problems, `X402_PRICE must be a dollar price such as "$0.01"`)
	} else if p, err := strconv.ParseFloat(cfg.Price[1:], 64); err != nil || p <= 0 {
		problems = append(problems, fmt.Sprintf("X402_PRICE %q is not a positive price", cfg.Price))
	}
	if cfg.Network == BaseMainnet && cfg.FacilitatorURL == TestnetFacilitator {
		problems = append(problems, "x402.org/facilitator is testnet only: set CDP_API_KEY_ID and CDP_API_KEY_SECRET "+
			"(or X402_FACILITATOR_URL) for Base mainnet")
	}
	if (cfg.CDPKeyID == "") != (cfg.CDPKeySecret == "") {
		problems = append(problems, "set both CDP_API_KEY_ID and CDP_API_KEY_SECRET")
	}
	if cfg.PublicURL != "" && !strings.HasPrefix(cfg.PublicURL, "https://") && !strings.HasPrefix(cfg.PublicURL, "http://localhost") {
		problems = append(problems, "PUBLIC_URL must start with https://")
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}

	return nil
}

// Payment describes the payment for the API docs.
func (cfg *Config) Payment() codegenapi.Payment {
	return codegenapi.Payment{Network: cfg.Network, Price: cfg.Price, PayTo: cfg.PayTo, Free: cfg.Free,
		Contact: cfg.ContactEmail}
}

// Facilitator is the client of the configured facilitator, signing its calls
// with the CDP API key when one is set.
func (cfg *Config) Facilitator() (x402.FacilitatorClient, error) {
	fc := &x402http.FacilitatorConfig{URL: cfg.FacilitatorURL, Timeout: 60 * time.Second}
	if cfg.CDPKeyID != "" {
		a, err := newCDPAuth(cfg.FacilitatorURL, cfg.CDPKeyID, cfg.CDPKeySecret)
		if err != nil {
			return nil, err
		}
		fc.AuthProvider = a
	}

	return x402http.NewHTTPFacilitatorClient(fc), nil
}

func valueOr(v, def string) string {
	if v = strings.TrimSpace(v); v == "" {
		return def
	}

	return v
}

func intOr(v string, def int) (int, error) {
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%q is not a positive number", v)
	}

	return n, nil
}

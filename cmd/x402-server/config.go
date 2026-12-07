// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// Networks, as CAIP-2 ids.
const (
	baseSepolia = "eip155:84532"
	baseMainnet = "eip155:8453"
)

// Facilitators.
const (
	testnetFacilitator = "https://x402.org/facilitator"
	cdpFacilitator     = "https://api.cdp.coinbase.com/platform/v2/x402"
)

// config of the service, read from the environment.
type config struct {
	Addr           string // listen address, from PORT
	PublicURL      string // https://codegen.example.com, the URL agents call
	PayTo          string // wallet that receives USDC
	Network        string // CAIP-2 network id
	Price          string // price of one generation, "$0.01"
	FacilitatorURL string
	CDPKeyID       string
	CDPKeySecret   string
	Free           bool // no payment, for local development only
	MaxDDLBytes    int
	MaxTables      int
}

var regAddress = regexp.MustCompile(`^0x[0-9a-fA-F]{40}$`)

// loadConfig reads the configuration; getenv is os.Getenv outside of tests.
func loadConfig(getenv func(string) string) (*config, error) {
	cfg := &config{
		Addr:         ":" + valueOr(getenv("PORT"), "8080"),
		PublicURL:    strings.TrimRight(getenv("PUBLIC_URL"), "/"),
		PayTo:        strings.TrimSpace(getenv("X402_PAY_TO")),
		Network:      valueOr(getenv("X402_NETWORK"), baseSepolia),
		Price:        valueOr(getenv("X402_PRICE"), "$0.01"),
		CDPKeyID:     getenv("CDP_API_KEY_ID"),
		CDPKeySecret: getenv("CDP_API_KEY_SECRET"),
		Free:         getenv("X402_FREE") == "1",
		MaxDDLBytes:  256 << 10,
		MaxTables:    300,
	}

	var err error
	if cfg.MaxDDLBytes, err = intOr(getenv("MAX_DDL_BYTES"), cfg.MaxDDLBytes); err != nil {
		return nil, err
	}
	if cfg.MaxTables, err = intOr(getenv("MAX_TABLES"), cfg.MaxTables); err != nil {
		return nil, err
	}

	switch strings.ToLower(cfg.Network) {
	case "base-sepolia":
		cfg.Network = baseSepolia
	case "base":
		cfg.Network = baseMainnet
	}

	cfg.FacilitatorURL = getenv("X402_FACILITATOR_URL")
	if cfg.FacilitatorURL == "" {
		cfg.FacilitatorURL = testnetFacilitator
		if cfg.CDPKeyID != "" {
			cfg.FacilitatorURL = cdpFacilitator
		}
	}

	if cfg.Free {
		return cfg, nil
	}

	var problems []string
	if !regAddress.MatchString(cfg.PayTo) {
		problems = append(problems, "X402_PAY_TO must be the 0x... address of the wallet that receives USDC")
	}
	if !strings.HasPrefix(cfg.Price, "$") {
		problems = append(problems, `X402_PRICE must be a dollar price such as "$0.01"`)
	} else if p, err := strconv.ParseFloat(cfg.Price[1:], 64); err != nil || p <= 0 {
		problems = append(problems, fmt.Sprintf("X402_PRICE %q is not a positive price", cfg.Price))
	}
	if cfg.Network == baseMainnet && cfg.FacilitatorURL == testnetFacilitator {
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
		return nil, errors.New(strings.Join(problems, "; "))
	}

	return cfg, nil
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

// osGetenv is the getenv of the running service.
var osGetenv = os.Getenv

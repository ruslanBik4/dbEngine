// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package x402pay

import (
	"context"
	"fmt"
	"net/url"

	"github.com/coinbase/cdp-sdk/go/auth"
	x402http "github.com/x402-foundation/x402/go/v2/http"
)

// cdpAuth signs the requests to the CDP facilitator with short-lived JWTs made
// from a CDP API key, one for every endpoint (the JWT names method and path).
type cdpAuth struct {
	keyID, secret string
	host, path    string
}

func newCDPAuth(facilitatorURL, keyID, secret string) (*cdpAuth, error) {
	u, err := url.Parse(facilitatorURL)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("bad facilitator URL %q", facilitatorURL)
	}

	return &cdpAuth{keyID: keyID, secret: secret, host: u.Host, path: u.Path}, nil
}

// GetAuthHeaders implements x402http.AuthProvider.
func (a *cdpAuth) GetAuthHeaders(context.Context) (x402http.AuthHeaders, error) {
	var (
		res x402http.AuthHeaders
		err error
	)
	if res.Verify, err = a.bearer("POST", "/verify"); err != nil {
		return res, err
	}
	if res.Settle, err = a.bearer("POST", "/settle"); err != nil {
		return res, err
	}
	if res.Supported, err = a.bearer("GET", "/supported"); err != nil {
		return res, err
	}
	res.Bazaar, err = a.bearer("GET", "/discovery/resources")

	return res, err
}

func (a *cdpAuth) bearer(method, endpoint string) (map[string]string, error) {
	jwt, err := auth.GenerateJWT(auth.JwtOptions{
		KeyID:         a.keyID,
		KeySecret:     a.secret,
		RequestMethod: method,
		RequestHost:   a.host,
		RequestPath:   a.path + endpoint,
	})
	if err != nil {
		return nil, fmt.Errorf("CDP JWT: %w", err)
	}

	return map[string]string{"Authorization": "Bearer " + jwt}, nil
}

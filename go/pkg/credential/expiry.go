// Package credential reads credential lifetimes without authenticating them.
package credential

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

var ErrExpired = errors.New("your credential for this turn expired; send the message again to continue with a fresh credential")

// BearerExpiry reads a JWT's exp claim without verifying its signature. An
// opaque token, another scheme or a token without exp has no known expiry.
// This deadline grants no authority; the receiving server verifies the token.
func BearerExpiry(authorization string) (time.Time, bool) {
	fields := strings.Fields(authorization)
	if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") {
		return time.Time{}, false
	}
	segments := strings.Split(fields[1], ".")
	if len(segments) != 3 {
		return time.Time{}, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(segments[1], "="))
	if err != nil {
		return time.Time{}, false
	}
	var claims struct {
		Exp *float64 `json:"exp"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil || claims.Exp == nil {
		return time.Time{}, false
	}
	return time.Unix(int64(*claims.Exp), 0), true
}

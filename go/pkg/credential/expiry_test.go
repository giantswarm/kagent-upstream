package credential

import (
	"encoding/base64"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestBearerExpiry(t *testing.T) {
	for _, scenario := range []struct {
		name          string
		authorization string
		known         bool
		seconds       int64
	}{
		{name: "JWT", authorization: "Bearer e30." + base64.RawURLEncoding.EncodeToString([]byte(`{"exp":1790000000}`)) + ".signature", known: true, seconds: 1790000000},
		{name: "case-insensitive scheme", authorization: "bearer e30." + base64.RawURLEncoding.EncodeToString([]byte(`{"exp":1790000000.5}`)) + ".signature", known: true, seconds: 1790000000},
		{name: "epoch expiry", authorization: "Bearer e30." + base64.RawURLEncoding.EncodeToString([]byte(`{"exp":0}`)) + ".signature", known: true},
		{name: "negative expiry", authorization: "Bearer e30." + base64.RawURLEncoding.EncodeToString([]byte(`{"exp":-1}`)) + ".signature", known: true, seconds: -1},
		{name: "missing expiry", authorization: "Bearer e30.e30.signature"},
		{name: "malformed payload", authorization: "Bearer e30.!!!.signature"},
		{name: "non-numeric expiry", authorization: "Bearer e30." + base64.RawURLEncoding.EncodeToString([]byte(`{"exp":"1790000000"}`)) + ".signature"},
		{name: "opaque token", authorization: "Bearer opaque"},
		{name: "other scheme", authorization: "Basic dXNlcjpwYXNz"},
		{name: "missing credential"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			expiry, known := BearerExpiry(scenario.authorization)
			require.Equal(t, scenario.known, known)
			if known {
				require.Equal(t, time.Unix(scenario.seconds, 0), expiry)
			} else {
				require.True(t, expiry.IsZero())
			}
		})
	}
}

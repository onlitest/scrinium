package httpapi

import "encoding/base64"

// B64 encodes binary values as base64url without padding (RFC 4648 §5), the
// encoding of every binary value in the API.
func B64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// OptB64 is B64 for an optional value: nil gives null.
func OptB64(b []byte) *string {
	if b == nil {
		return nil
	}
	v := B64(b)
	return &v
}

// FromB64 decodes a base64url value without padding.
func FromB64(s string) ([]byte, bool) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, false
	}
	return b, true
}

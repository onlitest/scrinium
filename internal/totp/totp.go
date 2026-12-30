// Package totp implements RFC 6238 time-based one-time passwords (SHA-1,
// 6 digits, 30-second steps) with a ±1 step window and replay protection.
package totp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"time"
)

// Parameters fixed by the specification.
const (
	SecretSize = 20 // 160 bits
	Period     = 30 // seconds
	Digits     = 6
	Window     = 1 // steps accepted before and after the current one
	Issuer     = "Scrinium"
)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewSecret returns a random secret.
func NewSecret() ([]byte, error) {
	s := make([]byte, SecretSize)
	if _, err := rand.Read(s); err != nil {
		return nil, fmt.Errorf("totp: random: %w", err)
	}
	return s, nil
}

// Encode returns the base32 form of a secret (RFC 4648, no padding).
func Encode(secret []byte) string { return b32.EncodeToString(secret) }

// URI returns the otpauth:// URI for authenticator apps.
func URI(secret []byte, account string) string {
	label := url.PathEscape(Issuer + ":" + account)
	q := url.Values{}
	q.Set("secret", Encode(secret))
	q.Set("issuer", Issuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", fmt.Sprint(Digits))
	q.Set("period", fmt.Sprint(Period))
	return "otpauth://totp/" + label + "?" + q.Encode()
}

// Step returns the time step of t.
func Step(t time.Time) int64 { return t.Unix() / Period }

// Code returns the code of a secret at a given step.
func Code(secret []byte, step int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))
	m := hmac.New(sha1.New, secret)
	m.Write(msg[:])
	sum := m.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", v%1000000)
}

// Verify checks code against the steps around now. Steps at or before
// lastUsed are rejected (a code that was already used successfully does not
// work again). It returns the matching step.
func Verify(secret []byte, code string, now time.Time, lastUsed int64) (int64, bool) {
	if len(code) != Digits {
		return 0, false
	}
	cur := Step(now)
	matched, found := int64(0), false
	for s := cur - Window; s <= cur+Window; s++ {
		ok := subtle.ConstantTimeCompare([]byte(Code(secret, s)), []byte(code)) == 1
		if ok && s > lastUsed && !found {
			matched, found = s, true
		}
	}
	return matched, found
}

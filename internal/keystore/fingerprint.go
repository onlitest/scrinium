package keystore

import (
	"crypto/sha256"
	"crypto/subtle"
)

// fingerprintLabel separates key fingerprints from any other SHA-256 use.
const fingerprintLabel = "scrinium/keystore-check"

// Fingerprint returns SHA-256("scrinium/keystore-check" || key). The database
// records it to recognize its own keys; it does not reveal the key.
func Fingerprint(key []byte) []byte {
	h := sha256.New()
	h.Write([]byte(fingerprintLabel))
	h.Write(key)
	return h.Sum(nil)
}

// MatchesFingerprint reports, in constant time, whether key has the given
// fingerprint.
func MatchesFingerprint(key, fingerprint []byte) bool {
	return subtle.ConstantTimeCompare(Fingerprint(key), fingerprint) == 1
}

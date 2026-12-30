package envelope

import (
	"bytes"
	"errors"
	"testing"
)

func TestSealOpen(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)
	id := KeyIDOf(key)
	env, err := Seal(key, id, []byte("hello"))
	if err != nil {
		t.Fatal(err)
	}
	if !ValidEnvelope(env) || len(env) != MinEnvelopeSize+5 {
		t.Fatalf("bad envelope length %d", len(env))
	}
	pt, err := Open(key, id, env)
	if err != nil || string(pt) != "hello" {
		t.Fatalf("Open = %q, %v", pt, err)
	}
	other := bytes.Repeat([]byte{8}, 32)
	if _, err := Open(other, KeyIDOf(other), env); !errors.Is(err, ErrKeyMismatch) {
		t.Fatalf("wrong key: %v", err)
	}
	if _, err := Open(other, id, env); !errors.Is(err, ErrAuthFailed) {
		t.Fatalf("wrong key same id: %v", err)
	}
	if _, err := Open(key, id, env[:10]); !errors.Is(err, ErrMalformed) {
		t.Fatalf("short: %v", err)
	}
}

func TestFormatChecks(t *testing.T) {
	w := make([]byte, WrappedKeySize)
	w[0] = 1
	if !ValidWrappedKey(w) || ValidWrappedKey(w[:125]) {
		t.Fatal("wrapped key check")
	}
	p := make([]byte, 65)
	p[0] = 4
	if !ValidPublicKey(p) || ValidPublicKey(p[:64]) {
		t.Fatal("public key check")
	}
}

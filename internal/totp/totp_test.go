package totp

import (
	"testing"
	"time"
)

func TestRFC6238Vectors(t *testing.T) {
	secret := []byte("12345678901234567890")
	if got := Code(secret, Step(time.Unix(59, 0))); got != "287082" {
		t.Fatalf("code = %s", got)
	}
	if got := Code(secret, Step(time.Unix(1111111109, 0))); got != "081804" {
		t.Fatalf("code = %s", got)
	}
}

func TestVerifyWindowAndReplay(t *testing.T) {
	secret, _ := NewSecret()
	now := time.Unix(1_800_000_000, 0)
	cur := Step(now)
	if s, ok := Verify(secret, Code(secret, cur-1), now, 0); !ok || s != cur-1 {
		t.Fatal("previous step rejected")
	}
	if _, ok := Verify(secret, Code(secret, cur-2), now, 0); ok {
		t.Fatal("two steps ago accepted")
	}
	if _, ok := Verify(secret, Code(secret, cur), now, cur); ok {
		t.Fatal("replayed code accepted")
	}
	if len(Encode(secret)) != 32 {
		t.Fatal("encoding length")
	}
}

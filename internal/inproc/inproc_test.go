package inproc

import (
	"io"
	"net/http"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	tr := &Transport{}
	c := &http.Client{Transport: tr}
	if _, err := c.Get("http://x.test/"); err == nil {
		t.Fatal("expected error without handler")
	}
	tr.SetHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Path", r.URL.Path)
		w.WriteHeader(http.StatusTeapot)
		_, _ = io.WriteString(w, "hi")
	}))
	resp, err := c.Get("http://x.test/a")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusTeapot || string(b) != "hi" || resp.Header.Get("X-Path") != "/a" {
		t.Fatalf("resp = %d %q %v", resp.StatusCode, b, resp.Header)
	}
}

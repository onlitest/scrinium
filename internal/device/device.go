// Package device describes the computer behind a request, for the register of
// the consultations (docs/specs/fetta-7.md §3.1): the name of the computer in
// the desktop application, browser, system and network address on a server.
package device

import (
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"

	"github.com/onlitest/scrinium/internal/config"
)

const maxLength = 200 // characters

// Describer returns the function that describes the device of a request. The
// proxies are those whose X-Forwarded-For header is believed.
func Describer(mode config.Mode, proxies []netip.Prefix) func(*http.Request) string {
	if mode == config.ModeDesktop {
		name, _ := os.Hostname()
		name = clip(name)
		return func(*http.Request) string { return name }
	}
	return func(r *http.Request) string { return fromRequest(r, proxies) }
}

// token is a mark in a User-Agent and what it stands for.
type token struct{ mark, name string }

// The order matters: Edge also calls itself Chrome, and Chrome Safari; Android
// also calls itself Linux, and iOS Mac OS X.
var (
	browsers = []token{
		{"Edg/", "Edge"}, {"EdgA/", "Edge"}, {"EdgiOS/", "Edge"},
		{"Firefox/", "Firefox"}, {"FxiOS/", "Firefox"},
		{"Chrome/", "Chrome"}, {"CriOS/", "Chrome"}, {"Safari/", "Safari"},
	}
	systems = []token{
		{"Windows", "Windows"}, {"Android", "Android"},
		{"iPhone", "iOS"}, {"iPad", "iOS"}, {"CrOS", "ChromeOS"},
		{"Mac OS X", "macOS"}, {"Macintosh", "macOS"}, {"Linux", "Linux"},
	}
)

func fromRequest(r *http.Request, proxies []netip.Prefix) string {
	var parts []string
	agent := r.UserAgent()
	for _, known := range [][]token{browsers, systems} {
		for _, t := range known {
			if strings.Contains(agent, t.mark) {
				parts = append(parts, t.name)
				break
			}
		}
	}
	if host := clientHost(r, proxies); host != "" {
		parts = append(parts, host)
	}
	return clip(strings.Join(parts, ", "))
}

// clientHost returns the address of the connection or, when that is a trusted
// proxy, the one it forwards. Every proxy appends the address it saw to
// X-Forwarded-For, so the list is read from the end and only as long as the
// hops are trusted: what stands before the first other address was written by
// the client, who can put anything there.
func clientHost(r *http.Request, proxies []netip.Prefix) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return ""
	}
	if addr, ok := parseAddr(host); !ok || !trusted(addr, proxies) {
		return host
	}
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		addr, ok := parseAddr(strings.TrimSpace(hops[i]))
		if !ok {
			break // the last known address is the best there is
		}
		host = addr.String()
		if !trusted(addr, proxies) {
			break
		}
	}
	return host
}

// parseAddr reads an IP address, with the port that some proxies add.
func parseAddr(s string) (netip.Addr, bool) {
	addr, err := netip.ParseAddr(s)
	if err != nil {
		withPort, err := netip.ParseAddrPort(s)
		if err != nil {
			return netip.Addr{}, false
		}
		addr = withPort.Addr()
	}
	return addr.Unmap().WithZone(""), true
}

func trusted(addr netip.Addr, proxies []netip.Prefix) bool {
	for _, p := range proxies {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

func clip(s string) string {
	if r := []rune(strings.ToValidUTF8(s, "")); len(r) > maxLength {
		return string(r[:maxLength])
	}
	return strings.ToValidUTF8(s, "")
}

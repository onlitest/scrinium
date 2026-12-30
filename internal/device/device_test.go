package device

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strings"
	"testing"

	"github.com/onlitest/scrinium/internal/config"
)

const (
	proxyAddr  = "10.0.0.1"
	proxy2Addr = "10.0.0.2"
	clientAddr = "198.51.100.7"
	forgedAddr = "203.0.113.9" // written by the client, never to be saved
)

// request comes from remote (address and port) with one X-Forwarded-For line
// for each value.
func request(remote string, forwarded ...string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = remote
	for _, v := range forwarded {
		r.Header.Add("X-Forwarded-For", v)
	}
	return r
}

func prefixes(list ...string) []netip.Prefix {
	var out []netip.Prefix
	for _, s := range list {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}

func TestServerAddress(t *testing.T) {
	one := prefixes(proxyAddr + "/32")
	two := prefixes(proxyAddr+"/32", proxy2Addr+"/32")
	v6 := prefixes("2001:db8:1::/64")
	const fromProxy, fromClient = proxyAddr + ":40000", clientAddr + ":40000"

	for _, c := range []struct {
		name      string
		proxies   []netip.Prefix
		remote    string
		forwarded []string
		want      string
	}{
		{"not configured", nil, fromProxy, []string{forgedAddr}, proxyAddr},
		{"not configured, no header", nil, fromClient, nil, clientAddr},
		{"trusted proxy", one, fromProxy, []string{clientAddr}, clientAddr},
		{"trusted network", prefixes("10.0.0.0/24"), fromProxy, []string{clientAddr}, clientAddr},
		{"untrusted connection", one, fromClient, []string{forgedAddr}, clientAddr},
		{"untrusted connection that names the proxy", one, fromClient, []string{forgedAddr + ", " + proxyAddr}, clientAddr},
		{"just outside the network", prefixes("10.0.0.0/30"), "10.0.0.4:40000", []string{forgedAddr}, "10.0.0.4"},

		{"forged, same line", one, fromProxy, []string{forgedAddr + ", " + clientAddr}, clientAddr},
		{"forged, line before", one, fromProxy, []string{forgedAddr, clientAddr}, clientAddr},
		{"forged, many lines", one, fromProxy, []string{forgedAddr, forgedAddr + ", " + forgedAddr, forgedAddr + "," + clientAddr}, clientAddr},
		{"forged with the proxy as a hop", one, fromProxy, []string{forgedAddr + ", " + proxyAddr + ", " + clientAddr}, clientAddr},
		{"forged with an invalid value", one, fromProxy, []string{forgedAddr + ", x, , " + clientAddr}, clientAddr},

		{"chain", two, fromProxy, []string{clientAddr + ", " + proxy2Addr}, clientAddr},
		{"chain on two lines", two, fromProxy, []string{clientAddr, proxy2Addr}, clientAddr},
		{"chain, forged", two, fromProxy, []string{forgedAddr + ", " + clientAddr + ", " + proxy2Addr}, clientAddr},
		{"chain with an untrusted hop", two, fromProxy, []string{forgedAddr + ", 192.0.2.50, " + proxy2Addr}, "192.0.2.50"},
		{"chain with a proxy not listed", one, fromProxy, []string{forgedAddr + ", " + proxy2Addr}, proxy2Addr},
		{"chain with an invalid value", two, fromProxy, []string{forgedAddr + ", unknown, " + proxy2Addr}, proxy2Addr},
		{"chain with an empty value", two, fromProxy, []string{forgedAddr + ", , " + proxy2Addr}, proxy2Addr},
		{"every hop trusted", two, fromProxy, []string{proxyAddr + ", " + proxy2Addr}, proxyAddr},
		{"only the second proxy", two, fromProxy, []string{proxy2Addr}, proxy2Addr},

		{"no header", one, fromProxy, nil, proxyAddr},
		{"empty header", one, fromProxy, []string{""}, proxyAddr},
		{"only commas", one, fromProxy, []string{" , ,"}, proxyAddr},
		{"empty last value", one, fromProxy, []string{forgedAddr + ","}, proxyAddr},
		{"empty last line", one, fromProxy, []string{forgedAddr, ""}, proxyAddr},

		{"spaces", one, fromProxy, []string{forgedAddr + " ,\t " + clientAddr + " \t"}, clientAddr},
		{"address with a port", one, fromProxy, []string{forgedAddr + ":1, " + clientAddr + ":50000"}, clientAddr},
		{"IPv6", v6, "[2001:db8:1::1]:40000", []string{"2001:db8:bad::1, 2001:db8:2::7"}, "2001:db8:2::7"},
		{"IPv6, untrusted", v6, "[2001:db8:2::7]:40000", []string{"2001:db8:bad::1"}, "2001:db8:2::7"},
		{"IPv6 with a port", v6, "[2001:db8:1::1]:40000", []string{"[2001:db8:2::7]:50000"}, "2001:db8:2::7"},
		{"IPv6 written in full", v6, "[2001:db8:1::1]:40000", []string{"2001:DB8:2:0:0:0:0:7"}, "2001:db8:2::7"},
		{"IPv6 proxy, IPv4 client", v6, "[2001:db8:1::1]:40000", []string{clientAddr}, clientAddr},
		{"mapped connection", one, "[::ffff:" + proxyAddr + "]:40000", []string{clientAddr}, clientAddr},
		{"mapped hops", two, fromProxy, []string{forgedAddr + ", ::ffff:" + clientAddr + ", ::ffff:" + proxy2Addr}, clientAddr},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := Describer(config.ModeServer, c.proxies)(request(c.remote, c.forwarded...)); got != c.want {
				t.Errorf("device = %q, want %q", got, c.want)
			}
		})
	}
}

// What is not an address is never saved, nor is what stands before it.
func TestInvalidForwardedValues(t *testing.T) {
	describe := Describer(config.ModeServer, prefixes(proxyAddr+"/32"))
	for _, v := range []string{
		"unknown", "_hidden", "client.example", "198.51.100", "198.51.100.256", "198.51.100.007",
		"198.51.100.0/24", "198.51.100.7:99999", "198.51.100.7 203.0.113.9", `"198.51.100.7"`,
		"for=198.51.100.7", "2001:db8::g", "<b>198.51.100.7</b>", strings.Repeat("9", 4000),
	} {
		if got := describe(request(proxyAddr+":40000", forgedAddr+", "+v)); got != proxyAddr {
			t.Errorf("%.40q: device = %q, want %q", v, got, proxyAddr)
		}
	}
}

func TestOtherHeadersIgnored(t *testing.T) {
	describe := Describer(config.ModeServer, prefixes(proxyAddr+"/32"))
	for _, c := range []struct {
		name      string
		remote    string
		forwarded []string
		want      string
	}{
		{"untrusted", clientAddr, nil, clientAddr},
		{"trusted", proxyAddr, nil, proxyAddr},
		{"trusted, with X-Forwarded-For", proxyAddr, []string{clientAddr}, clientAddr},
	} {
		r := request(c.remote+":40000", c.forwarded...)
		r.Header.Set("X-Real-IP", forgedAddr)
		r.Header.Set("Forwarded", "for="+forgedAddr)
		if got := describe(r); got != c.want {
			t.Errorf("%s: device = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestForwardedAddressAfterBrowserAndSystem(t *testing.T) {
	r := request(proxyAddr+":40000", forgedAddr+", "+clientAddr)
	r.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64; "+forgedAddr+") Gecko/20100101 Firefox/133.0")
	want := "Firefox, Windows, " + clientAddr
	if got := Describer(config.ModeServer, prefixes(proxyAddr+"/32"))(r); got != want {
		t.Errorf("device = %q, want %q", got, want)
	}
}

func TestDesktopIsTheComputerName(t *testing.T) {
	host, err := os.Hostname()
	if err != nil || host == "" {
		t.Skip("this computer has no name")
	}
	r := request(proxyAddr+":40000", clientAddr)
	if got := Describer(config.ModeDesktop, prefixes(proxyAddr+"/32"))(r); got != host {
		t.Errorf("device = %q, want the name of the computer (%q)", got, host)
	}
}

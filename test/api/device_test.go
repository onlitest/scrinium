package apitest

// US-29: the device of each consultation (fetta-7 §3.1).

import (
	"encoding/json"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"testing"

	"github.com/onlitest/scrinium/internal/config"
)

const clientAddress = "192.0.2.10" // the remote address of handlerTransport

// lastDevice returns the device of the newest consultation from the table and
// checks that the API and the audit row say the same.
func (f *KeyFixture) lastDevice(action string) string {
	f.t.Helper()
	db := asStrPtr(f.E.query("SELECT device FROM consultation ORDER BY occurred_at DESC, rowid DESC LIMIT 1")[0][0])
	if db == nil {
		f.t.Fatal("device is NULL")
	}
	rows := auditRowsFor(f.E.auditRows(), "consultation", action)
	if len(rows) == 0 {
		f.t.Fatalf("no consultation/%s row", action)
	}
	var after struct {
		Device *string `json:"device"`
	}
	if err := json.Unmarshal([]byte(f.afterData(&rows[len(rows)-1])), &after); err != nil {
		f.t.Fatal(err)
	}
	if !strIs(after.Device, *db) {
		f.t.Errorf("device in the audit row = %v, in the table %q", after.Device, *db)
	}
	return *db
}

func TestUS29_DeviceFromTheRequest(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir)
	ini := f.inYear(f.First, "Tutor di matematica", "2027-06-30", f.addStudents("Rossini"))
	const webkit = " AppleWebKit/537.36 (KHTML, like Gecko) "
	for _, c := range []struct{ agent, want string }{
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64)" + webkit + "Chrome/131.0.0.0 Safari/537.36", "Chrome, Windows"},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64)" + webkit + "Chrome/131.0.0.0 Safari/537.36 Edg/131.0.0.0", "Edge, Windows"},
		{"Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0", "Firefox, Linux"},
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Safari/605.1.15", "Safari, macOS"},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1", "Safari, iOS"},
		{"Mozilla/5.0 (Linux; Android 10; K)" + webkit + "Chrome/131.0.0.0 Mobile Safari/537.36", "Chrome, Android"},
		{"Mozilla/5.0 (X11; CrOS x86_64 14541.0.0)" + webkit + "Chrome/131.0.0.0 Safari/537.36", "Chrome, ChromeOS"},
		{"Mozilla/5.0 (Windows NT 10.0) Sconosciuto/1.0", "Windows"},
		{"sonda/1.0", ""},
		{"", ""},
		{repeatStr("x", 4000), ""},
	} {
		// The address is the one of the connection, whatever the headers say.
		r := f.C.Raw(http.MethodPost, exportPath(ini.ID), []byte(`{"reason":"audit"}`), map[string]string{
			"User-Agent": c.agent, "X-Forwarded-For": "198.51.100.7", "X-Real-IP": "198.51.100.7",
		})
		wantStatus(t, r, http.StatusOK)
		want := clientAddress
		if c.want != "" {
			want = c.want + ", " + clientAddress
		}
		if got := f.lastDevice("recorded"); got != want {
			t.Errorf("%.60q: device = %q, want %q", c.agent, got, want)
		}
		if got := f.C.consultationList(f.Year.ID).Items[0].Device; !strIs(got, want) {
			t.Errorf("%.60q: device in the list = %v, want %q", c.agent, got, want)
		}
		f.E.Advance(1e9)
	}
	f.wantAuditOK()
}

func TestUS29_DeviceOfRefusedAndEmptyLookups(t *testing.T) {
	t.Parallel()
	s := newRegisterScene(t)
	for i, item := range s.C.consultationList(s.Year.ID).Items {
		if !strIs(item.Device, clientAddress) {
			t.Errorf("row %d (%s %s): device = %v, want %s", i, item.Operation, item.Outcome, item.Device, clientAddress)
		}
	}
	wantFieldError(t, s.Teacher.C.deniedLookup(), "reason")
	if got := s.lastDevice("denied"); got != clientAddress {
		t.Errorf("device of a refused lookup = %q, want %q", got, clientAddress)
	}
	s.E.Advance(1e9)
	wantStatus(t, s.Teacher.C.lookup(pseudonymBody("audit", lookupEntry(s.Math.ID, randBytes(t, 32)))), http.StatusNotFound)
	if got := s.lastDevice("recorded"); got != clientAddress {
		t.Errorf("device of an empty lookup = %q, want %q", got, clientAddress)
	}
}

func TestUS29_DeviceBehindATrustedProxy(t *testing.T) {
	t.Parallel()
	f := newKeyFixture(t, noBackupDir, func(c *config.Config) {
		c.TrustedProxies = []netip.Prefix{netip.MustParsePrefix(clientAddress + "/32")}
	})
	ini := f.inYear(f.First, "Tutor di matematica", "2027-06-30", f.addStudents("Rossini"))
	// The client wrote the first address, the proxy added the second.
	const want = "198.51.100.7"
	headers := map[string]string{"User-Agent": "", "X-Forwarded-For": "203.0.113.9, " + want, "X-Real-IP": "203.0.113.9"}
	check := func(action string) {
		t.Helper()
		if got := f.lastDevice(action); got != want {
			t.Errorf("%s: device = %q, want %q", action, got, want)
		}
		if got := f.C.consultationList(f.Year.ID).Items[0].Device; !strIs(got, want) {
			t.Errorf("%s: device in the list = %v, want %q", action, got, want)
		}
	}

	wantStatus(t, f.C.Raw(http.MethodPost, exportPath(ini.ID), []byte(`{"reason":"audit"}`), headers), http.StatusOK)
	check("recorded")

	f.E.Advance(1e9)
	body, err := json.Marshal(studentLookupBody("", newUUID(t), newUUID(t)))
	if err != nil {
		t.Fatal(err)
	}
	wantFieldError(t, f.C.Raw(http.MethodPost, consultationsPath, body, headers), "reason")
	check("denied")
	f.wantAuditOK()
}

func TestUS29_DeviceInDesktopMode(t *testing.T) {
	t.Parallel()
	host, err := os.Hostname()
	if err != nil || host == "" {
		t.Skip("this computer has no name")
	}
	f := newKeyFixture(t, noBackupDir, desktopMode)
	ini := f.inYear(f.First, "Tutor di matematica", "2027-06-30", f.addStudents("Rossini"))
	f.exportOK(ini.ID, map[string]any{"reason": "audit"})
	// The domain, when there is one, may be left out.
	short, _, _ := strings.Cut(host, ".")
	if got := f.lastDevice("recorded"); got != host && got != short {
		t.Errorf("device = %q, want the name of the computer (%q)", got, host)
	}
}

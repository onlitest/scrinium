package links_test

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/onlitest/scrinium/internal/links"
)

// Spec: docs/specs/informazioni.md §2.4 and §3.

const (
	source  = "https://github.com/onlitest/scrinium"
	schools = "https://www.onlitest.it/scuole/"
	guides  = "https://scrinium.onlitest.it/docs/"
	guide   = guides + "guide/studenti-e-classi/"
	email   = "mailto:scrinium@onlitest.it"
	issue   = source + "/issues/new/choose"
	usage   = "https://scrinium.onlitest.it/usiamo-scrinium/"
	// The new version and the list of all of them (aggiornamenti.md §6.1).
	download = "https://scrinium.onlitest.it/scarica/"
	releases = "https://scrinium.onlitest.it/docs/riferimento/versioni/"
	// The email that reports an error: encoded as encodeURIComponent does, lines
	// separated by CRLF, but with the apostrophe as %27.
	issueEmail = email + "?subject=Errore%20in%20Scrinium" +
		"&body=Che%20cosa%20succede%3A%0D%0A%0D%0AChe%20cosa%20stavi%20facendo%3A%0D%0A%0D%0A" +
		"Windows%2C%20macOS%20o%20server%20d%27istituto%3A%0D%0A" +
		"Versione%20(%C3%A8%20nella%20pagina%20Informazioni)%3A"
	report = "https://scrinium.onlitest.it/contatti/#errori"
)

// guideNames are the guides of the table in §2.4.
var guideNames = []string{
	"primo-anno", "docenti-e-abilitazioni", "studenti-e-classi", "iniziativa-ia", "altra-piattaforma",
	"google-workspace", "consultare-la-tabella", "backup-e-recupero", "chiudere-l-anno",
}

func TestGuides(t *testing.T) {
	if links.GuidesHome != guides {
		t.Errorf("GuidesHome = %q, want %q", links.GuidesHome, guides)
	}
	if !links.Allowed(guides) {
		t.Errorf("Allowed(%q) = false, want true", guides)
	}
	var want []string
	for _, name := range guideNames {
		want = append(want, guides+"guide/"+name+"/")
	}
	got := slices.Sorted(slices.Values(links.Guides()))
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("Guides() = %q, want %q", got, want)
	}
	for _, url := range want {
		if !links.Allowed(url) {
			t.Errorf("Allowed(%q) = false, want true", url)
		}
	}
}

var (
	guidesObject = regexp.MustCompile(`(?s)\bconst GUIDES\b[^={]*=\s*\{(.*?)\}`)
	guideLine    = regexp.MustCompile(`^\s*['"]([^'"]+)['"]:\s*(?:'[^']+'|"[^"]+"),?\s*$`)
)

// The guides of the web pages and those that the desktop app opens are two
// lists: neither can change alone.
func TestGuidesMatchTheWebApp(t *testing.T) {
	const file = "../../web/src/app/core/links.ts"
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	object := guidesObject.FindSubmatch(raw)
	if object == nil {
		t.Fatalf("%s has no GUIDES object", file)
	}
	var web []string
	for line := range strings.Lines(string(object[1])) {
		if strings.TrimSpace(line) == "" {
			continue
		}
		m := guideLine.FindStringSubmatch(line)
		if m == nil {
			t.Fatalf("%s: %q is not «'guide': 'title',»", file, line)
		}
		web = append(web, guides+"guide/"+m[1]+"/")
	}
	desktop := slices.Clone(links.Guides())
	slices.Sort(web)
	slices.Sort(desktop)
	if len(web) == 0 || !slices.Equal(web, desktop) {
		t.Errorf("guides of the web app = %q, Guides() = %q", web, desktop)
	}
}

// The Help menu opens this address by itself: no page may ask for it.
func TestReport(t *testing.T) {
	if links.Report != report {
		t.Errorf("Report = %q, want %q", links.Report, report)
	}
	if links.Allowed(links.Report) {
		t.Errorf("Allowed(%q) = true, want false", links.Report)
	}
}

func TestAllowed(t *testing.T) {
	for name, url := range map[string]string{
		"source code":                 source,
		"Onlitest for schools":        schools,
		"email address alone":         email,
		"form for the schools":        usage,
		"download":                    download,
		"list of the versions":        releases,
		"error report on GitHub":      issue,
		"error report by email":       issueEmail,
		"subject only":                email + "?subject=Errore%20in%20Scrinium",
		"body only":                   email + "?body=Buongiorno",
		"body before subject":         email + "?body=Buongiorno&subject=Errore%20in%20Scrinium",
		"encoded ampersand in a text": email + "?subject=Scuola%20A%26cc%3DB",
	} {
		t.Run(name, func(t *testing.T) {
			if !links.Allowed(url) {
				t.Errorf("Allowed(%q) = false, want true", url)
			}
		})
	}
}

func TestNotAllowed(t *testing.T) {
	for name, url := range map[string]string{
		"empty":         "",
		"space":         " ",
		"relative path": "/informazioni",
		"no scheme":     "www.onlitest.it/scuole/",

		// Other schemes.
		"http source":     "http://github.com/onlitest/scrinium",
		"http schools":    "http://www.onlitest.it/scuole/",
		"scheme relative": "//www.onlitest.it/scuole/",
		"javascript":      "javascript:alert(1)",
		"data":            "data:text/html,<h1>x</h1>",
		"file":            "file:///etc/passwd",
		"ftp":             "ftp://www.onlitest.it/scuole/",
		"custom scheme":   "ms-settings:privacy",
		"program path":    `C:\Windows\System32\calc.exe`,
		"command option":  "--help",

		// Other domains.
		"other domain":        "https://example.org/",
		"domain as a prefix":  "https://www.onlitest.it.example.org/scuole/",
		"domain as user info": "https://www.onlitest.it@example.org/scuole/",
		"address as a query":  "https://example.org/?u=" + source,
		"without www":         "https://onlitest.it/scuole/",
		"other subdomain":     "https://x.onlitest.it/scuole/",
		"domain with dot":     "https://www.onlitest.it./scuole/",

		// The right domain, but not the exact address.
		"site root":               "https://www.onlitest.it/",
		"schools without slash":   "https://www.onlitest.it/scuole",
		"source with slash":       source + "/",
		"other project":           "https://github.com/onlitest/other",
		"longer path":             source + "/-/releases",
		"path that goes up":       schools + "../",
		"query":                   schools + "?x=1",
		"fragment":                schools + "#x",
		"port":                    "https://www.onlitest.it:443/scuole/",
		"user info":               "https://user:secret@www.onlitest.it/scuole/",
		"encoded path":            "https://www.onlitest.it/scuol%65/",
		"backslashes":             `https:\\www.onlitest.it\scuole\`,
		"two addresses":           source + " " + schools,
		"address and an argument": source + " --option",

		// Near the error report on GitHub.
		"issues":                source + "/issues",
		"new issue":             source + "/issues/new",
		"new issue, slash":      source + "/issues/new/",
		"report, slash":         issue + "/",
		"report, query":         issue + "?title=x",
		"report, empty query":   issue + "?",
		"report, fragment":      issue + "#x",
		"report, over http":     "http://github.com/onlitest/scrinium/issues/new/choose",
		"report, other project": "https://github.com/onlitest/other/issues/new/choose",
		"report, other owner":   "https://github.com/other/scrinium/issues/new/choose",
		"report, longer path":   issue + "/x",
		"report, capitals":      source + "/issues/new/Choose",
		"report, space after":   issue + " ",

		// Near the explanation on the website.
		"contacts, no fragment": "https://scrinium.onlitest.it/contatti/",
		"contacts, over http":   "http://scrinium.onlitest.it/contatti/#errori",

		// Near the form for the schools.
		"form, over http":     "http://scrinium.onlitest.it/usiamo-scrinium/",
		"form, no slash":      strings.TrimSuffix(usage, "/"),
		"form, query":         usage + "?scuola=x",
		"form, empty query":   usage + "?",
		"form, fragment":      usage + "#x",
		"form, longer path":   usage + "x/",
		"form, www":           "https://www.onlitest.it/usiamo-scrinium/",
		"form, www subdomain": "https://www.scrinium.onlitest.it/usiamo-scrinium/",
		"form, space after":   usage + " ",

		// Near the download and the list of the versions.
		"download, over http":      "http://scrinium.onlitest.it/scarica/",
		"download, no slash":       strings.TrimSuffix(download, "/"),
		"download, query":          download + "?versione=0.1.0",
		"download, empty query":    download + "?",
		"download, fragment":       download + "#windows",
		"download, a file":         download + "scrinium.exe",
		"download, other site":     "https://www.onlitest.it/scarica/",
		"download, domain prefix":  "https://scrinium.onlitest.it.example.org/scarica/",
		"download, user info":      "https://scrinium.onlitest.it@example.org/scarica/",
		"download, port":           "https://scrinium.onlitest.it:443/scarica/",
		"download, capitals":       "https://scrinium.onlitest.it/Scarica/",
		"download, space after":    download + " ",
		"download, goes up":        download + "../",
		"the file of the versions": "https://scrinium.onlitest.it/updates.json",
		"versions, over http":      "http://scrinium.onlitest.it/docs/riferimento/versioni/",
		"versions, no slash":       strings.TrimSuffix(releases, "/"),
		"versions, query":          releases + "?da=0.1.0",
		"versions, fragment":       releases + "#0.2.0",
		"versions, longer path":    releases + "0.2.0/",
		"versions, folder":         guides + "riferimento/",
		"versions, as a guide":     guides + "guide/versioni/",
		"versions, line feed":      releases + "\n",
		"releases on GitHub":       source + "/releases",

		// Near the guides.
		"guides over http":         "http://scrinium.onlitest.it/docs/",
		"guides without slash":     "https://scrinium.onlitest.it/docs",
		"guides, site root":        "https://scrinium.onlitest.it/",
		"guides, fragment":         guides + "#x",
		"guides, query":            guides + "?x=1",
		"guides, other page":       guides + "installazione/",
		"list of the guides":       guides + "guide/",
		"unknown guide":            guides + "guide/altro/",
		"guide without folder":     guides + "studenti-e-classi/",
		"guide over http":          "http://scrinium.onlitest.it/docs/guide/studenti-e-classi/",
		"guide without slash":      strings.TrimSuffix(guide, "/"),
		"guide, two slashes":       guide + "/",
		"guide, fragment":          guide + "#importare",
		"guide, empty fragment":    guide + "#",
		"guide, query":             guide + "?classe=3A",
		"guide, empty query":       guide + "?",
		"guide, index":             guide + "index.html",
		"guide, longer path":       guide + "x/",
		"guide, goes up":           guide + "../",
		"guide, up to another":     guides + "guide/../guide/studenti-e-classi/",
		"guide, up to the root":    guide + "../../../",
		"guide, encoded traversal": guide + "%2e%2e/",
		"guide, other subdomain":   "https://docs.onlitest.it/docs/guide/studenti-e-classi/",
		"guide, www":               "https://www.onlitest.it/docs/guide/studenti-e-classi/",
		"guide, nested subdomain":  "https://x.scrinium.onlitest.it/docs/guide/studenti-e-classi/",
		"guide, domain prefix":     "https://scrinium.onlitest.it.example.org/docs/guide/studenti-e-classi/",
		"guide, user info":         "https://scrinium.onlitest.it@example.org/docs/guide/studenti-e-classi/",
		"guide, port":              "https://scrinium.onlitest.it:443/docs/guide/studenti-e-classi/",
		"guide in capitals":        guides + "guide/Studenti-e-classi/",
		"guide, space after":       guide + " ",
		"guide, line feed after":   guide + "\n",
		"two guides":               guide + " " + guide,

		// Added capitals, spaces and control characters.
		"scheme in capitals":         "HTTPS://www.onlitest.it/scuole/",
		"domain in capitals":         "https://www.Onlitest.it/scuole/",
		"path in capitals":           "https://www.onlitest.it/Scuole/",
		"space before":               " " + source,
		"space after":                source + " ",
		"line feed after":            source + "\n",
		"CRLF after":                 schools + "\r\n",
		"tab inside":                 "https://www.onlitest.it/\tscuole/",
		"NUL after":                  source + "\x00",
		"DEL after":                  source + "\x7f",
		"mailto in capitals":         "MAILTO:scrinium@onlitest.it",
		"recipient in capitals":      "mailto:Scrinium@onlitest.it",
		"parameter in capitals":      email + "?SUBJECT=x",
		"space before mailto":        " " + email,
		"space before recipient":     "mailto: scrinium@onlitest.it",
		"space after recipient":      email + " ",
		"line feed after email":      email + "\n",
		"space in the subject":       email + "?subject=Errore in Scrinium",
		"CRLF in the body":           email + "?body=a\r\nb",
		"NUL in the body":            email + "?body=a\x00b",
		"space after the query":      issueEmail + " ",
		"line feed after a query":    issueEmail + "\n",
		"raw apostrophe in the body": strings.Replace(issueEmail, "%27", "'", 1),
		"space before a parameter":   email + "? subject=x",

		// Other recipients.
		"other recipient":                "mailto:x@example.org",
		"no recipient":                   "mailto:",
		"no recipient, with a subject":   "mailto:?subject=x",
		"former recipient":               "mailto:scuole@onlitest.it",
		"former recipient, with a query": "mailto:scuole@onlitest.it?subject=Usiamo%20Scrinium&body=Scuola%3A",
		"former recipient, second":       email + ",scuole@onlitest.it",
		"other user of the domain":       "mailto:info@onlitest.it",
		"recipient with a suffix":        email + ".example.org",
		"second recipient":               email + ",x@example.org",
		"second recipient, encoded":      email + "%2Cx@example.org",
		"second recipient, semicolon":    email + ";x@example.org",
		"mailto with slashes":            "mailto://scrinium@onlitest.it",
		"cc":                             email + "?cc=x@example.org",
		"bcc":                            email + "?bcc=x@example.org",
		"to":                             email + "?to=x@example.org",
		"cc after the subject":           email + "?subject=x&cc=x@example.org",
		"bcc after the app's email":      issueEmail + "&bcc=x@example.org",
		"cc after the error report":      issueEmail + "&cc=x@example.org",
		"recipient suffix, with a query": email + ".example.org?subject=x",
		"to before the subject":          email + "?to=x@example.org&subject=x",
		"cc in capitals":                 email + "?CC=x@example.org",
		"cc, encoded name":               email + "?%63c=x@example.org",
		"cc after an HTML ampersand":     email + "?subject=x&amp;cc=x@example.org",

		// Other parameters and malformed queries.
		"attachment":               email + "?attach=/etc/passwd",
		"other parameter":          email + "?subject=x&in-reply-to=y",
		"incomplete escape":        email + "?subject=100%",
		"wrong escape":             email + "?subject=%zz",
		"wrong escape in the body": email + "?subject=x&body=%0",
		"semicolon as separator":   email + "?subject=x;cc=x@example.org",
		"fragment after the email": email + "#x",
		"ampersand, no query":      email + "&subject=x",
	} {
		t.Run(name, func(t *testing.T) {
			if links.Allowed(url) {
				t.Errorf("Allowed(%q) = true, want false", url)
			}
		})
	}
}

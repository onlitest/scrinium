// Package links lists the only external addresses the desktop app opens for a
// page (docs/specs/informazioni.md §3), so that the page cannot make the
// system open anything else.
package links

import (
	"net/url"
	"slices"
	"strings"
)

const (
	// Source is the public page of the project.
	Source = "https://github.com/onlitest/scrinium"
	// GuidesHome is the index of the guides.
	GuidesHome = "https://scrinium.onlitest.it/docs/"
	// Report explains on the site how to report an error. Only the menu of the
	// desktop app opens it.
	Report = "https://scrinium.onlitest.it/contatti/#errori"

	schools  = "https://www.onlitest.it/scuole/"
	issue    = Source + "/issues/new/choose"
	usage    = "https://scrinium.onlitest.it/usiamo-scrinium/"
	download = "https://scrinium.onlitest.it/scarica/"
	releases = GuidesHome + "riferimento/versioni/"
	contact  = "mailto:scrinium@onlitest.it"
)

// guides are the guides opened by the pages, the same as in
// web/src/app/core/links.ts.
var guides = []string{
	GuidesHome + "guide/primo-anno/",
	GuidesHome + "guide/docenti-e-abilitazioni/",
	GuidesHome + "guide/studenti-e-classi/",
	GuidesHome + "guide/iniziativa-ia/",
	GuidesHome + "guide/altra-piattaforma/",
	GuidesHome + "guide/google-workspace/",
	GuidesHome + "guide/consultare-la-tabella/",
	GuidesHome + "guide/backup-e-recupero/",
	GuidesHome + "guide/chiudere-l-anno/",
}

// Guides returns the addresses of the guides.
func Guides() []string { return slices.Clone(guides) }

// Allowed reports whether address is one of the known links: the exact web
// pages, or an email to Onlitest with nothing but a subject and a body.
func Allowed(address string) bool {
	if slices.Contains([]string{Source, issue, schools, usage, download, releases, contact, GuidesHome}, address) || slices.Contains(guides, address) {
		return true
	}
	query, ok := strings.CutPrefix(address, contact+"?")
	return ok && onlySubjectAndBody(query)
}

func onlySubjectAndBody(query string) bool {
	if query == "" || strings.ContainsFunc(query, notInQuery) {
		return false
	}
	values, err := url.ParseQuery(query)
	if err != nil {
		return false
	}
	for name := range values {
		if name != "subject" && name != "body" {
			return false
		}
	}
	return true
}

// notInQuery matches what must be percent-encoded in a query: spaces, control
// and non-ASCII characters, the fragment mark and quotes.
func notInQuery(r rune) bool {
	return r <= ' ' || r > '~' || strings.ContainsRune("#\"'<>\\^`{|}", r)
}

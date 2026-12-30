package templates

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/onlitest/scrinium/internal/httpapi"
)

// Limits of the parameters, in characters.
const (
	maxOrgUnit       = 200
	maxAccountLabel  = 60
	maxRecoveryEmail = 254
)

const domainPattern = `[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+`

var (
	googlePrefixRe = regexp.MustCompile(`^[a-z0-9_-]{0,16}$`)
	googleSuffixRe = regexp.MustCompile(`^@` + domainPattern + `$`)
	// recoveryRe: printable ASCII without spaces, quotes, commas or a second '@'.
	recoveryRe = regexp.MustCompile(`^[!#-+\--?A-~]+@` + domainPattern + `$`)

	// pseudonymRes are the bodies of the formats Google accepts.
	pseudonymRes = map[string]string{
		"hex":       `[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`,
		"syllables": syllable + `(-` + syllable + `){7}`,
	}
)

const syllable = `[bdfghjklmnprstvz][aiou][bdfghjklmnprstvz][aiou][bdfghjklmnprstvz]`

// googleServices are the services in the order they are stored.
var googleServices = []string{"gemini", "gemini-notebook"}

// googleParams are the stored parameters of googleWorkspace.
type googleParams struct {
	Services      []string `json:"services"`
	OrgUnit       string   `json:"org_unit"`
	AccountLabel  string   `json:"account_label"`
	RecoveryEmail string   `json:"recovery_email"`
}

// googleWorkspace is Google Workspace, for Gemini and Gemini Notebook.
type googleWorkspace struct{}

func (googleWorkspace) ID() string { return "google-workspace" }

// CheckAccounts wants what Google does: an email address in lowercase and a
// first password. The uppercase digits of base32 would be lost.
func (googleWorkspace) CheckAccounts(f httpapi.Fields, a Accounts) {
	if !a.RequiresInitialPassword {
		f.Add("requires_initial_password", "The template requires initial passwords.")
	}
	if _, ok := pseudonymRes[a.IDFormat]; !ok {
		f.Add("id_format", "The template requires hex or syllables.")
	}
	if !googlePrefixRe.MatchString(a.IDPrefix) {
		f.Add("id_prefix", "At most 16 characters among lowercase letters, digits, '_' and '-'.")
	}
	if !googleSuffixRe.MatchString(a.IDSuffix) {
		f.Add("id_suffix", "Must be '@' and a domain in lowercase with at least one dot.")
	}
}

func (googleWorkspace) Normalize(f httpapi.Fields, p Params, a Accounts) any {
	for name := range p {
		switch name {
		case "services", "org_unit", "account_label", "recovery_email":
		default:
			f.Add(Field(name), "Unknown parameter.")
		}
	}
	return googleParams{
		Services:      services(f, p["services"]),
		OrgUnit:       orgUnit(f, p["org_unit"]),
		AccountLabel:  accountLabel(f, p["account_label"]),
		RecoveryEmail: recoveryEmail(f, p["recovery_email"], a),
	}
}

func services(f httpapi.Fields, raw json.RawMessage) []string {
	var in []string
	chosen := map[string]bool{}
	valid := json.Unmarshal(raw, &in) == nil && len(in) > 0
	for _, s := range in {
		valid = valid && !chosen[s]
		chosen[s] = true
	}
	out := []string{}
	for _, s := range googleServices {
		if chosen[s] {
			out = append(out, s)
		}
	}
	if !valid || len(out) != len(in) {
		f.Add(Field("services"), "Must contain gemini, gemini-notebook or both.")
	}
	return out
}

// text reads a string parameter, trimmed; a missing one is empty.
func text(f httpapi.Fields, name string, raw json.RawMessage) string {
	var s string
	if len(raw) > 0 && json.Unmarshal(raw, &s) != nil {
		f.Add(Field(name), "Must be a string.")
	}
	return strings.TrimSpace(s)
}

func orgUnit(f httpapi.Fields, raw json.RawMessage) string {
	s := text(f, "org_unit", raw)
	if !strings.HasPrefix(s, "/") || utf8.RuneCountInString(s) > maxOrgUnit || hasAny(s, `,"`) {
		f.Add(Field("org_unit"), "Must start with '/': at most 200 characters, no commas, quotes or control characters.")
	}
	return s
}

func accountLabel(f httpapi.Fields, raw json.RawMessage) string {
	s := text(f, "account_label", raw)
	if n := utf8.RuneCountInString(s); n < 1 || n > maxAccountLabel || hasAny(s, `<>",`) || strings.ContainsRune("=+-@", rune(s[0])) {
		f.Add(Field("account_label"), "Must be 1 to 60 characters without '<', '>', '\"', ',' or control characters, and not start with '=', '+', '-' or '@'.")
	}
	return s
}

func recoveryEmail(f httpapi.Fields, raw json.RawMessage, a Accounts) string {
	s := strings.ToLower(text(f, "recovery_email", raw))
	if s == "" {
		return s
	}
	if len(s) > maxRecoveryEmail || !recoveryRe.MatchString(s) || strings.ContainsRune("=+-@", rune(s[0])) {
		f.Add(Field("recovery_email"), "Must be one ASCII email address of at most 254 characters.")
	} else if isPseudonym(s, a) {
		f.Add(Field("recovery_email"), "Must not be a pseudonym of the initiative.")
	}
	return s
}

func isPseudonym(s string, a Accounts) bool {
	body, ok := pseudonymRes[a.IDFormat]
	return ok && regexp.MustCompile(`^`+regexp.QuoteMeta(a.IDPrefix)+body+regexp.QuoteMeta(a.IDSuffix)+`$`).MatchString(s)
}

// hasAny reports whether s contains one of the characters or a control one:
// the file for Google has no quoting.
func hasAny(s, chars string) bool {
	return strings.ContainsFunc(s, func(r rune) bool {
		return unicode.IsControl(r) || strings.ContainsRune(chars, r)
	})
}

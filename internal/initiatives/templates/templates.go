// Package templates holds the platform templates of the AI initiatives
// (docs/specs/modelli-iniziativa.md, US-42). A template restricts the accounts
// of an initiative to what its platform accepts and checks its own parameters;
// the files for the platform are written by the client, which alone can read
// the pseudonyms. Adding a platform means adding a Template to registry.
package templates

import (
	"encoding/json"
	"fmt"

	"github.com/onlitest/scrinium/internal/httpapi"
)

// Accounts are the settings of an initiative that shape its accounts; they
// never change after the creation.
type Accounts struct {
	IDFormat, IDPrefix, IDSuffix string
	RequiresInitialPassword      bool
}

// Params are the parameters of a template as received.
type Params map[string]json.RawMessage

// Template is a platform.
type Template interface {
	// ID is stored in the initiative.
	ID() string
	// CheckAccounts adds the errors of the settings the platform refuses,
	// under the names of the initiative fields.
	CheckAccounts(f httpapi.Fields, a Accounts)
	// Normalize checks the parameters and returns the value to store. The
	// errors are under Field(name).
	Normalize(f httpapi.Fields, p Params, a Accounts) any
}

// None is the id of an initiative without a template.
const None = ""

// NoParams are the stored parameters of an initiative without a template.
const NoParams = "{}"

const paramsField = "template_params"

var registry = []Template{googleWorkspace{}}

// Find returns the template with the given id.
func Find(id string) (Template, bool) {
	for _, t := range registry {
		if t.ID() == id {
			return t, true
		}
	}
	return nil, false
}

// Field is the error field of a parameter.
func Field(name string) string { return paramsField + "." + name }

// ForCreation checks the template of a new initiative and returns its
// parameters to store. Errors go to f.
func ForCreation(f httpapi.Fields, id string, p Params, a Accounts) (string, error) {
	if id != None {
		t, ok := Find(id)
		if !ok {
			f.Add("template_id", "Unknown template.")
			return NoParams, nil
		}
		t.CheckAccounts(f, a)
	}
	return Normalize(f, id, p, a)
}

// Normalize checks the parameters for the template of an initiative and
// returns them as JSON to store. Errors go to f.
func Normalize(f httpapi.Fields, id string, p Params, a Accounts) (string, error) {
	if id == None {
		if len(p) > 0 {
			f.Add(paramsField, "The initiative has no template.")
		}
		return NoParams, nil
	}
	t, ok := Find(id)
	if !ok {
		return "", fmt.Errorf("templates: unknown stored template %q", id)
	}
	b, err := json.Marshal(t.Normalize(f, p, a))
	if err != nil {
		return "", fmt.Errorf("templates: encode: %w", err)
	}
	return string(b), nil
}

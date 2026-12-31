package compliance

import (
	"time"

	"github.com/onlitest/scrinium/internal/audit"
	"github.com/onlitest/scrinium/internal/docs"
	"github.com/onlitest/scrinium/internal/school"
)

// facts is what the application knows of the installation when it writes a
// document: the checklists only state what follows from here.
type facts struct {
	version     string
	desktop     bool
	externalIdP bool

	managedBy string       // school.ManagedBySchool, school.ManagedByPartner or empty: nobody said it yet
	partner   docs.Partner // only with a partner

	principals int64
	teachers   int64

	log        audit.Report
	anchoring  bool
	lastBackup *time.Time
	deletions  int64

	routes     []string
	unapproved []string
}

func (f facts) routesOK() bool { return len(f.unapproved) == 0 }

// byManager picks a text according to who manages Scrinium.
func (f facts) byManager(unset, bySchool, byPartner string) string {
	switch f.managedBy {
	case school.ManagedBySchool:
		return bySchool
	case school.ManagedByPartner:
		return byPartner
	}
	return unset
}

func (f facts) installation() string {
	if f.desktop {
		return "App desktop su un computer della scuola"
	}
	return "Server d'istituto"
}

// initiativeFacts is what it knows of one initiative.
type initiativeFacts struct {
	aiPartner  string
	expiresOn  string // DD/MM/YYYY
	yearEndsOn string // DD/MM/YYYY
	teachers   int    // authorised, as listed in the dossier

	// Whether the principal wrote something in the authorization report.
	dpoOpinion    bool
	trainingNotes bool
}

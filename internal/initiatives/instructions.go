package initiatives

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/onlitest/scrinium/internal/httpapi"
)

// Limits of student_instructions: what fits on a delivery slip.
const (
	maxInstructionLines  = 4
	maxInstructionLength = 60
)

// instructionsField normalizes the instructions for the student (trimmed
// lines, no empty ones) and checks what is left against the limits. A missing
// or empty text means the default one, which belongs to the client.
func instructionsField(f httpapi.Fields, v *string) string {
	if v == nil {
		return ""
	}
	var lines []string
	tooLong := false
	for line := range strings.SplitSeq(*v, "\n") {
		// TrimSpace also drops the '\r' of a CRLF.
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		tooLong = tooLong || utf8.RuneCountInString(line) > maxInstructionLength
		lines = append(lines, line)
	}
	if tooLong || len(lines) > maxInstructionLines {
		f.Add("student_instructions", fmt.Sprintf("At most %d lines of %d characters.", maxInstructionLines, maxInstructionLength))
	}
	return strings.Join(lines, "\n")
}

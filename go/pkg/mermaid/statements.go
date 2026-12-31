package mermaid

import (
	"regexp"
	"slices"
	"strings"
)

// The statement forms the architecture model and the template palette both
// read, so the two never disagree on what a diagram declares.
var (
	// C4Macro captures a C4 call's name, arguments, and opening brace.
	C4Macro = regexp.MustCompile(`^([A-Za-z_]+)\((.*)\)\s*(\{)?$`)
	// ClassMember captures the class of a member line, such as `Record : +ID`.
	ClassMember = regexp.MustCompile(`^([A-Za-z_][\w-]*)\s*:`)
	// Edge captures an arrow's source, arrow, pipe label, target, and colon label.
	Edge = regexp.MustCompile(`^([A-Za-z_][\w-]*)\s*(?:"[^"]*"\s*)?(<-->|<\|--|<\|\.\.|<--|<\.\.|\*--|o--|--\*|--o|--x|--\|>|\.\.\|>|-->|-\.->|==>|\.\.>|---|--|\.\.)\s*(?:"[^"]*"\s*)?(?:\|([^|]*)\|\s*)?([A-Za-z_][\w-]*)\s*(?::\s*(.*))?$`)
)

var c4Elements = strings.Fields("Person System SystemDb SystemQueue Container ContainerDb ContainerQueue Component ComponentDb ComponentQueue Boundary Enterprise_Boundary System_Boundary Container_Boundary")

// IsC4Element reports a macro that declares an element or a boundary.
func IsC4Element(name string) bool {
	return slices.Contains(c4Elements, strings.TrimSuffix(name, "_Ext"))
}

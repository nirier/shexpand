// Package model defines versioned analysis results.
package model

type Status string

const (
	Resolved   Status = "RESOLVED"
	Partial    Status = "PARTIALLY_RESOLVED"
	Unresolved Status = "UNRESOLVED"
	Unknown    Status = "UNKNOWN"
	Error      Status = "ERROR"
	Skipped    Status = "SKIPPED"
)
const (
	Host    = "Host Environment"
	User    = "User Supplied Environment"
	Script  = "Script Defined Variables"
	Builtin = "Builtin Variables"
	Missing = "Unknown Variables"
)

type Location struct {
	File   string `json:"file"`
	Line   uint   `json:"line"`
	Column uint   `json:"column"`
}
type Result struct {
	Location
	Original     string   `json:"original"`
	Value        string   `json:"value"`
	Status       Status   `json:"status"`
	Reason       string   `json:"reason,omitempty"`
	Inner        string   `json:"inner,omitempty"`
	Dependencies []string `json:"dependencies,omitempty"`
	Fields       []string `json:"fields,omitempty"`
	Possible     []string `json:"possible_values,omitempty"`
}
type Assignment struct {
	Name string `json:"name"`
	Result
}
type Variable struct {
	Name string `json:"name"`
	Result
	Type               string            `json:"type"`
	Origin             string            `json:"origin"`
	IsSet              bool              `json:"is_set"`
	IsExported         bool              `json:"is_exported"`
	IsReadonly         bool              `json:"is_readonly"`
	IsLocal            bool              `json:"is_local"`
	IsArray            bool              `json:"is_array"`
	IsAssociativeArray bool              `json:"is_associative_array"`
	Elements           map[string]string `json:"elements,omitempty"`
	History            []int             `json:"assignment_history"`
	References         []Location        `json:"references,omitempty"`
	Confidence         string            `json:"confidence"`
}
type File struct {
	Depth    int    `json:"depth"`
	Path     string `json:"path"`
	Original string `json:"original"`
	Expanded string `json:"expanded"`
	Entry    bool   `json:"entry"`
}
type Source struct {
	Location
	// Operand retains the expanded input for interactive path completion.
	Operand string `json:"-"`
	Path    string `json:"path"`
	Depth   int    `json:"depth"`
	Status  Status `json:"status"`
	Reason  string `json:"reason,omitempty"`
}
type Report struct {
	Version     string              `json:"schema_version"`
	Files       []*File             `json:"files"`
	Sources     []Source            `json:"source_dependencies"`
	Variables   map[string]Variable `json:"variables"`
	Assignments []Assignment        `json:"assignments"`
	Results     []Result            `json:"expansion_results"`
	Unresolved  []Result            `json:"unresolved_expressions"`
	Diagnostics []Result            `json:"diagnostics"`
	Confidence  string              `json:"confidence"`
	Graph       map[string][]string `json:"dependency_graph"`
}

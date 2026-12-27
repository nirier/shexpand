package output

import (
	"strings"
	"testing"

	"shexpand/pkg/model"
)

func TestViews(t *testing.T) {
	r := &model.Report{Files: []*model.File{{Path: "test.sh", Original: "echo $A", Expanded: "echo ok", Entry: true}},
		Variables:  map[string]model.Variable{"X": {Name: "X", Result: model.Result{Status: model.Unknown, Reason: "dynamic condition", Possible: []string{"linux", "windows"}}}},
		Sources:    []model.Source{{Path: "common.sh", Status: model.Resolved, Depth: 1}},
		Unresolved: []model.Result{{Status: model.Unresolved, Reason: "command substitution", Inner: "echo ok"}}}
	for _, tc := range []struct{ cmd, format, expected string }{
		{"vars", "plain", "linux, windows"}, {"sources", "plain", "common.sh"}, {"expand", "diff", "+ echo ok"}, {"expand", "json", "source_dependencies"}, {"expand", "bash", "# source:"}, {"expand", "plain", "echo ok"},
	} {
		var out, stderr strings.Builder
		err := Write(t.Context(), &out, &stderr, r, tc.cmd, Options{Format: tc.format})
		if err != nil || !strings.Contains(out.String(), tc.expected) {
			t.Error(err, out.String())
		}
		if tc.cmd == "expand" && tc.format == "plain" && !strings.Contains(stderr.String(), "echo ok") {
			t.Error(stderr.String())
		}
	}
}

package spl

import (
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

func TestRenameLeadingWildcardAuthored(t *testing.T) {
	for _, tc := range []struct {
		stage string
		pairs [][2]string
	}{
		{`rename *UK AS EMEA*`, [][2]string{{"*UK", "EMEA*"}}},
		{`rename EU* AS *EMEA`, [][2]string{{"EU*", "*EMEA"}}},
		{`rename EU* AS EMEA* *UK AS EMEA*`, [][2]string{{"EU*", "EMEA*"}, {"*UK", "EMEA*"}}},
		{`rename EU* AS EMEA*, *UK AS *EMEA`, [][2]string{{"EU*", "EMEA*"}, {"*UK", "*EMEA"}}},
		{`rename foo AS bar *UK AS EMEA*`, [][2]string{{"foo", "bar"}, {"*UK", "EMEA*"}}},
	} {
		t.Run(tc.stage, func(t *testing.T) {
			checkRenameWildcard(t, tc.stage, false, true)
			query := "index=main | " + tc.stage
			listener := &errorListener{}
			parser := NewSPLParser(antlr.NewCommonTokenStream(NewSPLLexer(antlr.NewInputStream(query)), antlr.TokenDefaultChannel))
			parser.RemoveErrorListeners()
			parser.AddErrorListener(listener)
			root := parser.Root()
			if len(listener.errors) > 0 {
				t.Fatalf("clean authored syntax: %v", listener.errors)
			}
			specs := root.Query().AllPipelineStage()[1].RenameCommand().AllRenameSpec()
			if len(specs) != len(tc.pairs) {
				t.Fatalf("expected %d rename pairs, got %d", len(tc.pairs), len(specs))
			}
			for i, spec := range specs {
				source, destination := renameSpecNames(spec, nil)
				if source != tc.pairs[i][0] || destination != tc.pairs[i][1] {
					t.Errorf("pair %d decoded as (%q, %q), want (%q, %q)", i, source, destination, tc.pairs[i][0], tc.pairs[i][1])
				}
			}
		})
	}
}

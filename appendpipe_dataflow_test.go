package spl

import (
	"strings"
	"testing"
)

func TestAppendpipeDataflowKeepsOuterCommandBoundary(t *testing.T) {
	for _, child := range []string{
		`search index=child status=500`,
		`where count>2`,
		`stats count | where count>2`,
	} {
		t.Run(child, func(t *testing.T) {
			query := `search index=main | appendpipe [` + child + `]`
			parsed := ExtractConditions(query)
			semantic := AnalyzeQuery(query)
			for name, dataflow := range map[string]*QueryDataflow{
				"ExtractConditions": parsed.Dataflow,
				"AnalyzeQuery":      semantic.Dataflow,
			} {
				if dataflow == nil || len(dataflow.Stages) != 2 {
					t.Fatalf("%s dataflow stages: %#v", name, dataflow)
				}
				stage := dataflow.Stages[1]
				if stage.Command != "appendpipe" || stage.Effect != "opaque" {
					t.Errorf("%s classified outer appendpipe from nested child %q: %#v", name, child, stage)
				}
				if dataflow.Complete {
					t.Errorf("%s claimed complete dataflow for an opaque appendpipe", name)
				}
				if len(dataflow.Diagnostics) == 0 || dataflow.Diagnostics[len(dataflow.Diagnostics)-1].Code != "unsupported_stage_dataflow" {
					t.Errorf("%s lost the opaque-stage diagnostic: %+v", name, dataflow.Diagnostics)
				}
			}
			if len(parsed.Errors) != 0 || len(semantic.Errors) != 0 {
				t.Fatalf("unexpected parse errors: parsed=%v semantic=%v", parsed.Errors, semantic.Errors)
			}
			if len(parsed.Warnings) == 0 || len(semantic.Warnings) == 0 {
				t.Fatalf("opaque appendpipe should retain incompleteness warnings: parsed=%v semantic=%v", parsed.Warnings, semantic.Warnings)
			}
			if parsed.Dataflow.Stages[0].Command != "search" || semantic.Dataflow.Stages[0].Command != "search" {
				t.Fatal("outer search control was not preserved")
			}
		})
	}
}

func TestAppendpipeCommandRecognitionDoesNotCaptureOrdinaryStages(t *testing.T) {
	for _, tc := range []struct{ query, command string }{
		{`appendpipe [search index=child]`, "search"},
		{`search index=main | search status=500`, "search"},
		{`search index=main | search appendpipe [search index=child]`, "search"},
		{`search index=main | stats count`, "stats"},
		{`search index=main | appendpipe [ stats count ] | where count>2`, "where"},
		{`search index=main | appendpipe run_in_preview=false [ stats count ]`, "appendpipe"},
	} {
		parsed := ExtractConditions(tc.query)
		if len(parsed.Errors) != 0 || parsed.Dataflow == nil || len(parsed.Dataflow.Stages) == 0 {
			t.Fatalf("%s parse/dataflow: errors=%v dataflow=%#v", tc.query, parsed.Errors, parsed.Dataflow)
		}
		last := parsed.Dataflow.Stages[len(parsed.Dataflow.Stages)-1]
		if last.Command != tc.command {
			t.Errorf("%s final command = %q, want %q; warnings=%s", tc.query, last.Command, tc.command, strings.Join(parsed.Warnings, "; "))
		}
	}
}

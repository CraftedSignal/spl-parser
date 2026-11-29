package spl

import (
	"context"
	"strings"
	"testing"
)

// keepevents keeps duplicate rows but removes dedup fields from them:
// https://help.splunk.com/en/splunk-enterprise/spl-search-reference/10.0/search-commands/dedup
// Boolean aliases: https://help.splunk.com/en/splunk-enterprise/spl-search-reference/10.0/introduction/understanding-spl-syntax
func TestDedupKeepeventsDoesNotRetainFieldScope(t *testing.T) {
	for _, value := range []string{"true", "True", "t", "T", "TRUE", "yes", "Yes", "1", "custom", `"true"`} {
		for _, prefix := range []string{`search index=main`, `search index=main | eval user="alice"`} {
			query := prefix + ` | dedup user keepevents=` + value + ` | where user="alice"`
			t.Run(query, func(t *testing.T) {
				for name, result := range map[string]*ParseResult{"extract": ExtractConditions(query), "extract-context": ExtractConditionsContext(context.Background(), query)} {
					assertDedupScopeUnknown(t, name, result.Dataflow, result.Conditions, result.Errors)
				}
				for name, result := range map[string]*SemanticQuery{"semantic": AnalyzeQuery(query), "semantic-context": AnalyzeQueryContext(context.Background(), query)} {
					assertDedupScopeUnknown(t, name, result.Dataflow, result.Conditions, result.Errors)
				}
			})
		}
	}
}

func assertDedupScopeUnknown(t *testing.T, name string, flow *QueryDataflow, conditions []Condition, errs []string) {
	t.Helper()
	if len(errs) != 0 || flow == nil || flow.Complete {
		t.Fatalf("%s claims unchanged fields: errors=%v flow=%+v", name, errs, flow)
	}
	stage := flow.Stages[len(flow.Stages)-2]
	if stage.Command != "dedup" || stage.Effect != "opaque" || !strings.Contains(stage.Source, "keepevents=") {
		t.Fatalf("%s lost mutating stage: %+v", name, stage)
	}
	last := conditions[len(conditions)-1]
	if last.Field != "user" || last.FieldBinding == nil || last.FieldBinding.Kind != "unknown" || last.LHS == nil || last.LHS.FieldBinding == nil || last.LHS.FieldBinding.Kind != "unknown" {
		t.Fatalf("%s falsely retained prior field: %+v", name, last)
	}
	first := conditions[0]
	if first.Field != "index" || first.Value != "main" || first.FieldBinding == nil || first.FieldBinding.Kind != "input" {
		t.Fatalf("%s altered prior search metadata: %+v", name, first)
	}
	found := false
	for _, d := range flow.Diagnostics {
		if d.Code == "unsupported_stage_dataflow" && d.StageID == stage.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("%s missing owning-stage diagnostic: %+v", name, flow.Diagnostics)
	}
}

func TestDedupNonmutatingOptionsRetainScope(t *testing.T) {
	for _, options := range []string{"", " keepevents=false", " keepevents=f", " keepevents=F", " keepevents=FALSE", " keepevents=no", " keepevents=No", " keepevents=0", " keepempty=true", " consecutive=true", " keepevents=false keepempty=true", " keepevents=false keepevents=0"} {
		result := AnalyzeQuery(`search index=main | eval user="alice" | dedup user` + options + ` | where user="alice"`)
		if len(result.Errors) != 0 || result.Dataflow == nil || !result.Dataflow.Complete || result.Dataflow.Stages[2].Effect != "retain" || result.Conditions[len(result.Conditions)-1].FieldBinding.BindingID != result.Dataflow.Bindings[0].ID {
			t.Errorf("%q changed known retained field: %+v", options, result)
		}
	}
}

func TestDedupUnresolvedAndConflictingKeepevents(t *testing.T) {
	for _, options := range []string{
		`keepevents=setting.value`, `keepevents="false"`, `KEEPEVENTS=true`,
		`keepevents=true keepevents=false`, `keepevents=false keepevents=true`,
		`keepevents=custom keepevents=0`,
	} {
		result := ExtractConditions(`search index=main | dedup user ` + options + ` | where user="alice"`)
		if len(result.Errors) != 0 || result.Dataflow == nil || result.Dataflow.Complete || result.Conditions[len(result.Conditions)-1].FieldBinding.Kind != "unknown" {
			t.Errorf("%q claimed field retention: %+v", options, result)
		}
	}
	for _, query := range []string{
		`search index=main | dedup user keepevents=if(x, true, false) | where user="alice"`,
		`search index=main | dedup user keepevents=1+1 | where user="alice"`,
	} {
		if result := ExtractConditions(query); len(result.Errors) == 0 && result.Dataflow != nil && result.Dataflow.Complete {
			t.Errorf("unsupported option expression claims complete scope: %+v", result)
		}
	}
}

func TestDedupLaterAssignmentRecoversItsBinding(t *testing.T) {
	query := `search index=main | eval user="before" | where user="before" | dedup user keepevents=true | eval user="after" | where user="after"`
	for name, result := range map[string]*SemanticQuery{"direct": AnalyzeQuery(query), "context": AnalyzeQueryContext(context.Background(), query)} {
		if len(result.Errors) != 0 || result.Dataflow == nil || result.Dataflow.Complete || len(result.Dataflow.Bindings) != 2 || len(result.Conditions) != 3 {
			t.Fatalf("%s malformed recovered scope: %+v", name, result)
		}
		before, after := result.Conditions[1], result.Conditions[2]
		if before.FieldBinding == nil || after.FieldBinding == nil || before.FieldBinding.BindingID != result.Dataflow.Bindings[0].ID || after.FieldBinding.BindingID != result.Dataflow.Bindings[1].ID || after.FieldBinding.Kind != "binding" || result.Dataflow.Bindings[1].Expression != `"after"` {
			t.Errorf("%s lost independent writes: before=%+v after=%+v", name, before, after)
		}
	}
}

func TestDedupKeepeventsChildScope(t *testing.T) {
	result := AnalyzeQuery(`search index=outer | append [search index=main | dedup user keepevents=yes | where user="alice"]`)
	if len(result.Errors) != 0 || len(result.Joins) != 1 || result.Joins[0].Subquery == nil {
		t.Fatalf("missing child scope: %+v", result)
	}
	child := result.Joins[0].Subquery
	assertDedupScopeUnknown(t, "child", child.Dataflow, child.Conditions, child.Errors)
	if result.Conditions[0].Field != "index" || result.Conditions[0].Value != "outer" {
		t.Fatal("child option changed parent search")
	}
}

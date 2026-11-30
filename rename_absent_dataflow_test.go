package spl

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// Splunk says an absent rename source removes an existing destination's data;
// if neither field exists, the rename does nothing.
// https://help.splunk.com/en/splunk-enterprise/search/spl-search-reference/10.6/search-commands/rename
func TestRenameFromAbsentFieldDoesNotInventAlias(t *testing.T) {
	for _, tc := range []struct {
		name, query, kind string
		complete          bool
		target            string
	}{
		{"overwrites selected destination", `search index=main | table B | rename A AS B | where B=1`, "absent", false, "B"},
		{"both fields absent", `search index=main | table C | rename A AS B | where B=1`, "absent", false, "B"},
		{"absent after exclusion", `search index=main | fields - A | rename A AS B | where B=1`, "absent", false, "B"},
		{"absence through projection", `search index=main | table C | table A | rename A AS B | where B=1`, "absent", false, "B"},
		{"absence through prior rename", `search index=main | table C | rename A AS B | table B | rename B AS D | where D=1`, "absent", false, "D"},
		{"assignment shadows absence", `search index=main | table C | rename A AS B | eval B=1 | rename B AS D | where D=1`, "binding", true, "D"},
		{"known source", `search index=main | table A | rename A AS B | where B=1`, "binding", true, "B"},
		{"known source and destination", `search index=main | table A B | rename A AS B | where B=1`, "binding", true, "B"},
		{"open input remains symbolic", `search index=main | rename A AS B | where B=1`, "binding", true, "B"},
		{"opaque input remains unknown", `search index=main | dedup A keepevents=true | rename A AS B | where B=1`, "unknown", false, "B"},
		{"opaque projection remains unknown", `search index=main | dedup A keepevents=true | table A | rename A AS B | where B=1`, "unknown", false, "B"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, api := range []struct {
				name string
				call func(string) any
			}{
				{"extract", func(q string) any { return ExtractConditions(q) }},
				{"extract context", func(q string) any { return ExtractConditionsContext(context.Background(), q) }},
				{"analyze", func(q string) any { return AnalyzeQuery(q) }},
				{"analyze context", func(q string) any { return AnalyzeQueryContext(context.Background(), q) }},
			} {
				t.Run(api.name, func(t *testing.T) {
					data, err := json.Marshal(api.call(tc.query))
					if err != nil {
						t.Fatal(err)
					}
					var view struct {
						Errors     []string       `json:"errors"`
						Conditions []Condition    `json:"conditions"`
						Dataflow   *QueryDataflow `json:"dataflow"`
					}
					if err := json.Unmarshal(data, &view); err != nil {
						t.Fatal(err)
					}
					if len(view.Errors) != 0 || view.Dataflow == nil || view.Dataflow.Complete != tc.complete {
						t.Fatalf("unexpected dataflow: %s", data)
					}
					var condition *Condition
					for i := range view.Conditions {
						if view.Conditions[i].Field == tc.target {
							condition = &view.Conditions[i]
						}
					}
					if condition == nil || condition.FieldBinding == nil || condition.FieldBinding.Kind != tc.kind {
						t.Fatalf("%s reference should be %s: %s", tc.target, tc.kind, data)
					}
					if tc.kind == "absent" && (condition.IsComputed || condition.SourceField != "") {
						t.Fatalf("absent destination retained invented provenance: %s", data)
					}
					for _, binding := range view.Dataflow.Bindings {
						if binding.Kind == "alias" && binding.Field == tc.target && tc.kind != "binding" {
							t.Fatalf("invented alias from absent or unknown source: %s", data)
						}
					}
				})
			}
		})
	}
}

func TestRenameSourceUsesSharedWorkBudget(t *testing.T) {
	limits := defaultParseLimits()
	limits.maxWork = 0
	budget, cancel := newParseBudget(context.Background(), limits)
	defer cancel()
	builder := &splDataflowBuilder{budget: budget, flow: &QueryDataflow{}}
	defer func() {
		abort, ok := recover().(budgetAbort)
		if !ok || !strings.Contains(abort.err.Error(), "work budget") {
			t.Errorf("rename source lookup escaped work budget: %#v", abort)
		}
	}()
	builder.renameSource("s0", "A")
}

func TestRenameAbsentSourceKeepsIndependentWritesAndOpaquePatterns(t *testing.T) {
	query := `search index=main | table B C | rename A AS B C AS D | where B=1 AND D=2`
	type view struct {
		flow       *QueryDataflow
		conditions []Condition
		errors     []string
	}
	parsed, semantic := ExtractConditions(query), AnalyzeQuery(query)
	for name, result := range map[string]view{
		"extract": {parsed.Dataflow, parsed.Conditions, parsed.Errors},
		"analyze": {semantic.Dataflow, semantic.Conditions, semantic.Errors},
	} {
		t.Run(name, func(t *testing.T) {
			if len(result.errors) != 0 || result.flow == nil || result.flow.Complete {
				t.Fatalf("unexpected graph: %+v", result)
			}
			var b, d *Condition
			for i := range result.conditions {
				switch result.conditions[i].Field {
				case "B":
					b = &result.conditions[i]
				case "D":
					d = &result.conditions[i]
				}
			}
			if b == nil || b.FieldBinding == nil || b.FieldBinding.Kind != "absent" || d == nil || d.FieldBinding == nil || d.FieldBinding.Kind != "binding" {
				t.Fatalf("independent rename outcomes lost: B=%+v D=%+v", b, d)
			}
			found := false
			for _, binding := range result.flow.Bindings {
				if binding.ID == d.FieldBinding.BindingID && binding.Kind == "alias" && binding.Field == "D" && binding.Expression == "C" {
					found = true
				}
			}
			if !found {
				t.Fatalf("independent alias missing: %+v", result.flow.Bindings)
			}
		})
	}
	for _, query := range []string{
		`search index=main | rename A* AS B* | where B=1`,
		`search index=main | rename A AS B C AS B | where B=1`,
		`search index=main | rename A AS B B AS C | where B=1`,
	} {
		result := ExtractConditions(query)
		if len(result.Errors) != 0 || result.Dataflow == nil || result.Dataflow.Complete || result.Dataflow.Stages[1].Effect != "opaque" {
			t.Fatalf("ambiguous rename should remain opaque: %s: %+v", query, result)
		}
	}
}

func TestRenameAbsentSourceRemovesDestinationWithoutReference(t *testing.T) {
	query := `search index=main | table B | rename A AS B`
	for name, flow := range map[string]*QueryDataflow{
		"extract": ExtractConditions(query).Dataflow,
		"analyze": AnalyzeQuery(query).Dataflow,
	} {
		t.Run(name, func(t *testing.T) {
			if flow == nil || !flow.Complete || len(flow.Stages) != 3 || flow.Stages[2].Effect != "rename" || len(flow.Stages[2].BindingIDs) != 0 {
				t.Fatalf("known field removal should remain representable: %+v", flow)
			}
			var output *FieldScope
			for i := range flow.Scopes {
				if flow.Scopes[i].ID == flow.Stages[2].OutputScopeID {
					output = &flow.Scopes[i]
				}
			}
			if output == nil || !slices.Contains(output.RemovedFields, "B") {
				t.Fatalf("destination was not removed: %+v", output)
			}
		})
	}
}

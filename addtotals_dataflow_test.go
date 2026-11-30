package spl

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestAddtotalsRowBindingFlowsThroughBothAPIsAndJSON(t *testing.T) {
	query := `| makeresults | eval Grand=stale, a=1, b=2 | addtotals a b fieldname=Grand | where Grand>2`
	parsed, semantic := ExtractConditions(query), AnalyzeQuery(query)
	for api, result := range map[string]struct {
		flow       *QueryDataflow
		conditions []Condition
		warnings   []string
		errors     []string
	}{
		"extract": {parsed.Dataflow, parsed.Conditions, parsed.Warnings, parsed.Errors},
		"analyze": {semantic.Dataflow, semantic.Conditions, semantic.Warnings, semantic.Errors},
	} {
		t.Run(api, func(t *testing.T) {
			if len(result.errors) != 0 || len(result.warnings) != 0 || result.flow == nil || !result.flow.Complete {
				t.Fatalf("row-only addtotals should have complete dataflow: errors=%q warnings=%q flow=%+v", result.errors, result.warnings, result.flow)
			}
			if len(result.flow.Stages) != 4 {
				t.Fatalf("stages = %+v", result.flow.Stages)
			}
			stage := result.flow.Stages[2]
			if stage.Command != "addtotals" || stage.Effect != "assign" || len(stage.BindingIDs) != 1 {
				t.Fatalf("addtotals stage = %+v", stage)
			}
			binding := fieldBindingByID(t, result.flow, stage.BindingIDs[0])
			if binding.Field != "Grand" || binding.Kind != "generated" || binding.StageID != stage.ID ||
				binding.InputScopeID != stage.Inputs[0].ScopeID || binding.InputScopeID != result.flow.Stages[1].OutputScopeID {
				t.Fatalf("generated binding = %+v", binding)
			}
			if len(result.conditions) != 1 || result.conditions[0].Field != "Grand" ||
				result.conditions[0].FieldBinding == nil || result.conditions[0].FieldBinding.Kind != "binding" ||
				result.conditions[0].FieldBinding.BindingID != binding.ID {
				t.Fatalf("where did not bind to addtotals output (stale eval must be overridden): %+v", result.conditions)
			}
		})
	}

	for api, value := range map[string]any{"extract": parsed, "analyze": semantic} {
		encoded, err := json.Marshal(value)
		if err != nil {
			t.Fatalf("%s marshal: %v", api, err)
		}
		var restored struct {
			Dataflow   QueryDataflow `json:"dataflow"`
			Conditions []Condition   `json:"conditions"`
		}
		if err := json.Unmarshal(encoded, &restored); err != nil {
			t.Fatalf("%s unmarshal: %v", api, err)
		}
		if !restored.Dataflow.Complete || len(restored.Dataflow.Stages) != 4 ||
			restored.Dataflow.Stages[2].Command != "addtotals" || len(restored.Dataflow.Bindings) != 4 ||
			len(restored.Conditions) != 1 || restored.Conditions[0].FieldBinding == nil ||
			restored.Conditions[0].FieldBinding.BindingID != restored.Dataflow.Stages[2].BindingIDs[0] {
			t.Fatalf("%s JSON lost addtotals dataflow or field binding: %+v", api, restored)
		}
	}
}

func TestAddtotalsDefaultRowNameAndUnsafeColumnForms(t *testing.T) {
	for _, tc := range []struct {
		name, query, wantField string
		complete               bool
		wantEffect             string
	}{
		{name: "default field name", query: `| eval a=1,b=2 | addtotals a b | where Total>2`, wantField: "Total", complete: true, wantEffect: "assign"},
		{name: "ignored label with default row", query: `| eval a=1,b=2 | addtotals label="Custom" | where Total>2`, wantField: "Total", complete: true, wantEffect: "assign"},
		{name: "ignored label with no rows", query: `| eval a=1,b=2 | addtotals row=f col=f label="Custom" | where a=1`, complete: true, wantEffect: "retain"},
		{name: "column total", query: `| eval a=1,b=2 | addtotals col=true fieldname=Grand | where Grand>2`, complete: false, wantEffect: "opaque"},
		{name: "row and column total", query: `| eval a=1,b=2 | addtotals row=true col=true fieldname=Grand | where Grand>2`, complete: false, wantEffect: "opaque"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parsed, semantic := ExtractConditions(tc.query), AnalyzeQuery(tc.query)
			for api, flow := range map[string]*QueryDataflow{"extract": parsed.Dataflow, "analyze": semantic.Dataflow} {
				if flow == nil || flow.Complete != tc.complete || len(flow.Stages) != 3 ||
					flow.Stages[1].Command != "addtotals" || flow.Stages[1].Effect != tc.wantEffect {
					t.Fatalf("%s command scope: %+v", api, flow)
				}
				if tc.complete {
					if tc.wantEffect == "assign" && (len(flow.Stages[1].BindingIDs) != 1 || fieldBindingByID(t, flow, flow.Stages[1].BindingIDs[0]).Field != tc.wantField) {
						t.Fatalf("%s row binding: %+v", api, flow.Stages[1])
					}
					if tc.wantEffect == "retain" && len(flow.Stages[1].BindingIDs) != 0 {
						t.Fatalf("%s no-op addtotals created bindings: %+v", api, flow.Stages[1])
					}
				} else if len(flow.Stages[1].BindingIDs) != 0 || flow.Scopes[flowScopeIndex(t, flow, flow.Stages[1].OutputScopeID)].Mode != "opaque" {
					t.Fatalf("%s column totals invented a field scope: %+v", api, flow.Stages[1])
				}
			}
			if !tc.complete && (!containsWarning(parsed.Warnings, "unsupported_stage_dataflow") ||
				!containsWarning(semantic.Warnings, "unsupported_stage_dataflow")) {
				t.Fatalf("opaque form should report matching dataflow warnings: %q / %q", parsed.Warnings, semantic.Warnings)
			}
		})
	}
}

func TestAddtotalsPredicateAndNoRowControls(t *testing.T) {
	for api, flow := range map[string]*QueryDataflow{
		"extract predicate": ExtractConditions(`| addtotals=foo`).Dataflow,
		"analyze predicate": AnalyzeQuery(`| addtotals=foo`).Dataflow,
	} {
		if flow == nil || !flow.Complete || len(flow.Stages) != 1 || flow.Stages[0].Command != "search" || flow.Stages[0].Effect != "filter" {
			t.Errorf("%s: field predicate misclassified as addtotals command: %+v", api, flow)
		}
	}
	query := `| eval Total=stale | addtotals row=false | where Total=stale`
	parsed, semantic := ExtractConditions(query), AnalyzeQuery(query)
	for api, flow := range map[string]*QueryDataflow{"extract": parsed.Dataflow, "analyze": semantic.Dataflow} {
		if flow == nil || !flow.Complete || len(flow.Stages) != 3 || flow.Stages[1].Command != "addtotals" ||
			flow.Stages[1].Effect != "retain" || len(flow.Stages[1].BindingIDs) != 0 {
			t.Errorf("%s: row=false should retain the input scope: %+v", api, flow)
		}
		scope := flow.Scopes[flowScopeIndex(t, flow, flow.Stages[1].OutputScopeID)]
		if scope.Mode != "inherit" || scope.ParentID != flow.Stages[0].OutputScopeID || len(scope.BindingIDs) != 0 {
			t.Errorf("%s: row=false changed field scope: %+v", api, flow.Stages[1])
		}
	}
	if !reflect.DeepEqual(parsed.Conditions, semantic.Conditions) {
		t.Errorf("API conditions diverged: %+v / %+v", parsed.Conditions, semantic.Conditions)
	}
}

func TestAddtotalsRejectsAmbiguousRowOptions(t *testing.T) {
	for _, query := range []string{
		`| addtotals row=maybe fieldname=Grand`,
		`| addtotals row=false fieldname=Grand`,
		`| addtotals labelfield=kind`,
		`| addtotals col=true labelfield=kind label="Custom"`,
		`| addtotals fieldname=*`,
	} {
		t.Run(query, func(t *testing.T) {
			parsed, semantic := ExtractConditions(query), AnalyzeQuery(query)
			for api, flow := range map[string]*QueryDataflow{"extract": parsed.Dataflow, "analyze": semantic.Dataflow} {
				if flow == nil || flow.Complete || len(flow.Stages) != 1 || flow.Stages[0].Command != "addtotals" ||
					flow.Stages[0].Effect != "opaque" || len(flow.Stages[0].BindingIDs) != 0 {
					t.Errorf("%s did not fail closed for %q: %+v", api, query, flow)
				}
			}
		})
	}
}

func TestAddtotalsSharedBudgetAndCancellation(t *testing.T) {
	query := `index=main | addtotals a b fieldname=Grand | where Grand=3`
	baselineBudget, cancel := newParseBudget(context.Background(), defaultParseLimits())
	baseline := extractConditionsInternal(query, baselineBudget)
	usedWork, usedOutput := baselineBudget.work, baselineBudget.output
	cancel()
	if len(baseline.Errors) != 0 || baseline.Dataflow == nil || !baseline.Dataflow.Complete {
		t.Fatalf("baseline addtotals parse: %+v", baseline)
	}
	for _, tc := range []struct {
		name string
		set  func(*parseLimits)
	}{
		{"work", func(limits *parseLimits) { limits.maxWork = usedWork - 1 }},
		{"output", func(limits *parseLimits) { limits.maxOutputItems = usedOutput - 1 }},
	} {
		limits := defaultParseLimits()
		tc.set(&limits)
		for api, errors := range map[string][]string{
			"extract": extractConditionsContext(context.Background(), query, limits).Errors,
			"analyze": analyzeQueryContext(context.Background(), query, limits).Errors,
		} {
			if len(errors) != 1 || !strings.Contains(errors[0], "parser limit exceeded: "+tc.name) {
				t.Fatalf("%s %s-budget errors: %q", api, tc.name, errors)
			}
		}
	}
	ctx, stop := context.WithCancel(context.Background())
	stop()
	for api, errors := range map[string][]string{
		"extract": ExtractConditionsContext(ctx, query).Errors,
		"analyze": AnalyzeQueryContext(ctx, query).Errors,
	} {
		if len(errors) != 1 || !strings.Contains(errors[0], "context canceled") {
			t.Fatalf("%s cancellation errors: %q", api, errors)
		}
	}
}

func containsWarning(warnings []string, fragment string) bool {
	for _, warning := range warnings {
		if strings.Contains(warning, fragment) {
			return true
		}
	}
	return false
}

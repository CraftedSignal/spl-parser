package spl

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestReverseIsAnOrderOnlyStageAcrossBothAPIs(t *testing.T) {
	query := `index=main | reverse | where host="web"`
	parsed, semantic := ExtractConditions(query), AnalyzeQuery(query)
	classified := ClassifyPipelineStages(query)
	if len(classified) != 3 || classified[1].CommandType != "reverse" {
		t.Fatalf("reverse stage classification: %+v", classified)
	}
	for api, got := range map[string]struct {
		flow       *QueryDataflow
		conditions []Condition
		warnings   []string
		errors     []string
	}{
		"extract": {parsed.Dataflow, parsed.Conditions, parsed.Warnings, parsed.Errors},
		"analyze": {semantic.Dataflow, semantic.Conditions, semantic.Warnings, semantic.Errors},
	} {
		if len(got.errors) != 0 || len(got.warnings) != 0 || got.flow == nil || !got.flow.Complete {
			t.Fatalf("%s reverse should preserve complete dataflow: errors=%q warnings=%q flow=%+v", api, got.errors, got.warnings, got.flow)
		}
		if len(got.flow.Stages) != 3 || got.flow.Stages[1].Command != "reverse" || got.flow.Stages[1].Effect != "retain" ||
			got.flow.Stages[1].OutputScopeID == got.flow.Stages[1].Inputs[0].ScopeID {
			t.Fatalf("%s reverse should retain the input rows and scope: %+v", api, got.flow.Stages)
		}
		scope := got.flow.Scopes[flowScopeIndex(t, got.flow, got.flow.Stages[1].OutputScopeID)]
		if scope.Mode != "inherit" || scope.ParentID != got.flow.Stages[1].Inputs[0].ScopeID || len(scope.BindingIDs) != 0 {
			t.Fatalf("%s reverse should preserve the input scope contents: %+v", api, scope)
		}
		if !hasConditionField(got.conditions, "host") {
			t.Fatalf("%s lost the predicate after reverse: %+v", api, got.conditions)
		}
	}
	for api, value := range map[string]any{"extract": parsed, "analyze": semantic} {
		encoded, err := json.Marshal(value)
		if err != nil {
			t.Fatalf("%s marshal: %v", api, err)
		}
		var restored struct {
			Dataflow QueryDataflow `json:"dataflow"`
		}
		if err := json.Unmarshal(encoded, &restored); err != nil {
			t.Fatalf("%s unmarshal: %v", api, err)
		}
		if len(restored.Dataflow.Stages) != 3 || restored.Dataflow.Stages[1].Command != "reverse" ||
			restored.Dataflow.Stages[1].Effect != "retain" || !restored.Dataflow.Complete {
			t.Fatalf("%s JSON lost reverse stage classification: %+v", api, restored.Dataflow)
		}
	}
}

func TestReverseLookalikesAndUnsupportedArgumentsFailClosed(t *testing.T) {
	for _, query := range []string{
		`index=main | reverse=foo`,
		`index=main | reverse IN ("a", "b")`,
		`index=main | search reverse=foo`,
	} {
		t.Run(query, func(t *testing.T) {
			parsed, semantic := ExtractConditions(query), AnalyzeQuery(query)
			for api, got := range map[string]struct {
				flow       *QueryDataflow
				conditions []Condition
			}{
				"extract": {parsed.Dataflow, parsed.Conditions},
				"analyze": {semantic.Dataflow, semantic.Conditions},
			} {
				if got.flow == nil || !got.flow.Complete || got.flow.Stages[1].Command != "search" ||
					!hasConditionField(got.conditions, "reverse") {
					t.Fatalf("%s search lookalike was classified as reverse: flow=%+v conditions=%+v", api, got.flow, got.conditions)
				}
			}
		})
	}

	unsupported := `index=main | reverse host | where host="web"`
	for api, got := range map[string]struct {
		flow       *QueryDataflow
		incomplete bool
	}{
		"extract": {ExtractConditions(unsupported).Dataflow, ExtractConditions(unsupported).ExpressionIncomplete},
		"analyze": {AnalyzeQuery(unsupported).Dataflow, AnalyzeQuery(unsupported).ExpressionIncomplete},
	} {
		if got.flow == nil || got.flow.Stages[1].Command == "reverse" || !got.incomplete {
			t.Fatalf("%s unsupported arguments must not be recognized as reverse: flow=%+v incomplete=%v", api, got.flow, got.incomplete)
		}
	}
}

func TestReverseUsesSharedWorkAndCancellationLimits(t *testing.T) {
	query := `index=main | reverse | where host="web"`
	baselineBudget, cancel := newParseBudget(context.Background(), defaultParseLimits())
	baseline := extractConditionsInternal(query, baselineBudget)
	usedWork, usedOutput := baselineBudget.work, baselineBudget.output
	cancel()
	if len(baseline.Errors) != 0 || baseline.Dataflow == nil || !baseline.Dataflow.Complete {
		t.Fatalf("baseline reverse parse: %+v", baseline)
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

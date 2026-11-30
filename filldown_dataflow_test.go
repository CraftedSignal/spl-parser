package spl

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestFilldownStageFailsClosedAcrossBothAPIsAndJSON(t *testing.T) {
	for _, query := range []string{
		`index=main | filldown host | where host="web"`,
		`index=main | filldown | where host="web"`,
		`index=main | filldown host* | where host="web"`,
	} {
		t.Run(query, func(t *testing.T) {
			parsed, semantic := ExtractConditions(query), AnalyzeQuery(query)
			for api, result := range map[string]struct {
				flow       *QueryDataflow
				conditions []Condition
				warnings   []string
			}{
				"extract": {parsed.Dataflow, parsed.Conditions, parsed.Warnings},
				"analyze": {semantic.Dataflow, semantic.Conditions, semantic.Warnings},
			} {
				if result.flow == nil || result.flow.Complete || len(result.flow.Stages) != 3 {
					t.Fatalf("%s should report incomplete filldown dataflow: %+v", api, result.flow)
				}
				stage := result.flow.Stages[1]
				if stage.Command != "filldown" || stage.Effect != "opaque" || len(stage.BindingIDs) != 0 ||
					result.flow.Scopes[flowScopeIndex(t, result.flow, stage.OutputScopeID)].Mode != "opaque" {
					t.Fatalf("%s filldown stage: %+v", api, stage)
				}
				if !containsWarning(result.warnings, "unsupported_stage_dataflow") {
					t.Fatalf("%s missing fail-closed diagnostic: %q", api, result.warnings)
				}
				foundHost := false
				for _, condition := range result.conditions {
					if condition.Field == "host" {
						foundHost = true
						if condition.FieldBinding != nil && condition.FieldBinding.Kind == "binding" {
							t.Fatalf("%s guessed host lineage through filldown: %+v", api, condition)
						}
					}
				}
				if !foundHost {
					t.Fatalf("%s lost downstream host predicate: %+v", api, result.conditions)
				}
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
				if restored.Dataflow.Complete || len(restored.Dataflow.Stages) != 3 ||
					restored.Dataflow.Stages[1].Command != "filldown" || restored.Dataflow.Stages[1].Effect != "opaque" ||
					len(restored.Conditions) == 0 || restored.Conditions[len(restored.Conditions)-1].Field != "host" {
					t.Fatalf("%s JSON lost filldown boundary or predicate: %+v", api, restored)
				}
			}
		})
	}
}

func TestFilldownPredicatesAndExplicitSearchRemainSearches(t *testing.T) {
	for _, query := range []string{
		`index=main | filldown=foo`,
		`index=main | filldown IN ("a", "b")`,
		`index=main | search filldown=foo`,
	} {
		t.Run(query, func(t *testing.T) {
			parsed, semantic := ExtractConditions(query), AnalyzeQuery(query)
			for api, flow := range map[string]*QueryDataflow{"extract": parsed.Dataflow, "analyze": semantic.Dataflow} {
				if flow == nil || !flow.Complete || len(flow.Stages) != 2 ||
					flow.Stages[1].Command != "search" || flow.Stages[1].Effect != "filter" {
					t.Fatalf("%s search predicate was misclassified: %+v", api, flow)
				}
			}
			for api, conditions := range map[string][]Condition{"extract": parsed.Conditions, "analyze": semantic.Conditions} {
				found := false
				for _, condition := range conditions {
					if condition.Field == "filldown" {
						found = true
					}
				}
				if !found {
					t.Errorf("%s lost filldown field predicate: %+v", api, conditions)
				}
			}
		})
	}
}

func TestFilldownMalformedArgumentsAreNotTreatedAsCommand(t *testing.T) {
	query := `index=main | filldown host=web`
	parsed, semantic := ExtractConditions(query), AnalyzeQuery(query)
	for api, flow := range map[string]*QueryDataflow{"extract": parsed.Dataflow, "analyze": semantic.Dataflow} {
		if flow == nil || !flow.Complete || len(flow.Stages) != 2 ||
			flow.Stages[1].Command != "search" || flow.Stages[1].Effect != "filter" {
			t.Errorf("%s malformed command-like predicate was treated as filldown: %+v", api, flow)
		}
	}
	for api, conditions := range map[string][]Condition{"extract": parsed.Conditions, "analyze": semantic.Conditions} {
		found := false
		for _, condition := range conditions {
			if condition.Field == "index" && condition.Value == "main" {
				found = true
			}
		}
		if !found {
			t.Errorf("%s lost surrounding search predicate from malformed form: %+v", api, conditions)
		}
	}
}

func TestFilldownSharedBudgetAndCancellation(t *testing.T) {
	query := `index=main | filldown host | where host="web"`
	baselineBudget, cancel := newParseBudget(context.Background(), defaultParseLimits())
	baseline := extractConditionsInternal(query, baselineBudget)
	usedWork, usedOutput := baselineBudget.work, baselineBudget.output
	cancel()
	if len(baseline.Errors) != 0 || baseline.Dataflow == nil || baseline.Dataflow.Complete {
		t.Fatalf("baseline filldown parse: %+v", baseline)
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

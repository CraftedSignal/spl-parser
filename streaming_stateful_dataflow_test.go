package spl

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestStatefulCommandsFailClosedAcrossBothAPIsAndJSON(t *testing.T) {
	for _, query := range []string{
		`index=main | autoregress value as prev_value p=1 | where prev_value>10`,
		`index=main | autoregress value p=2-4 | where value_p2>10`,
		`index=main | accum revenue as running_total | where running_total>10`,
		`index=main | accum revenue | where revenue>10`,
	} {
		t.Run(query, func(t *testing.T) {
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
				if len(result.errors) != 0 || result.flow == nil || result.flow.Complete || len(result.flow.Stages) != 3 {
					t.Fatalf("%s should report incomplete stateful-command dataflow: errors=%q flow=%+v", api, result.errors, result.flow)
				}
				stage := result.flow.Stages[1]
				want := "autoregress"
				if strings.Contains(query, "| accum ") {
					want = "accum"
				}
				if stage.Command != want || stage.Effect != "opaque" || len(stage.BindingIDs) != 0 ||
					result.flow.Scopes[flowScopeIndex(t, result.flow, stage.OutputScopeID)].Mode != "opaque" {
					t.Fatalf("%s stage = %+v", api, stage)
				}
				unsupportedStageWarning := false
				for _, warning := range result.warnings {
					if strings.Contains(warning, "unsupported_stage_dataflow") {
						unsupportedStageWarning = true
						break
					}
				}
				if !unsupportedStageWarning {
					t.Fatalf("%s missing opaque-stage diagnostic: %q", api, result.warnings)
				}
				field := "prev_value"
				if strings.Contains(query, "value_p2") {
					field = "value_p2"
				} else if want == "accum" && strings.Contains(query, "running_total") {
					field = "running_total"
				} else if want == "accum" {
					field = "revenue"
				}
				if !hasConditionField(result.conditions, field) {
					t.Fatalf("%s lost downstream predicate on %s: %+v", api, field, result.conditions)
				}
				for _, condition := range result.conditions {
					if condition.Field == field && condition.FieldBinding != nil && condition.FieldBinding.Kind == "binding" {
						t.Fatalf("%s guessed lineage across %s: %+v", api, want, condition)
					}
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
					restored.Dataflow.Stages[1].Effect != "opaque" || len(restored.Conditions) == 0 {
					t.Fatalf("%s JSON lost the opaque stateful boundary: %+v", api, restored)
				}
			}
		})
	}
}

func TestStatefulCommandNamesInPredicatesAndSearchRemainSearches(t *testing.T) {
	for _, query := range []string{
		`index=main | autoregress=foo`,
		`index=main | autoregress IN ("a", "b")`,
		`index=main | search autoregress=foo`,
		`index=main | accum=foo`,
		`index=main | accum IN ("a", "b")`,
		`index=main | search accum=foo`,
	} {
		t.Run(query, func(t *testing.T) {
			parsed, semantic := ExtractConditions(query), AnalyzeQuery(query)
			for api, flow := range map[string]*QueryDataflow{"extract": parsed.Dataflow, "analyze": semantic.Dataflow} {
				if flow == nil || !flow.Complete || len(flow.Stages) != 2 ||
					flow.Stages[1].Command != "search" || flow.Stages[1].Effect != "filter" {
					t.Fatalf("%s search predicate was misclassified: %+v", api, flow)
				}
			}
			field := "autoregress"
			if strings.Contains(query, "accum") {
				field = "accum"
			}
			for api, conditions := range map[string][]Condition{"extract": parsed.Conditions, "analyze": semantic.Conditions} {
				if !hasConditionField(conditions, field) {
					t.Errorf("%s lost %s search predicate: %+v", api, field, conditions)
				}
			}
		})
	}
}

func TestStatefulCommandMalformedSyntaxDoesNotInventLineage(t *testing.T) {
	for _, query := range []string{
		`index=main | autoregress value p=not_a_number`,
		`index=main | autoregress value p=1-3 as prev`,
		`index=main | accum revenue extra`,
	} {
		t.Run(query, func(t *testing.T) {
			parsed, semantic := ExtractConditions(query), AnalyzeQuery(query)
			if !parsed.ExpressionIncomplete || !semantic.ExpressionIncomplete || parsed.Dataflow != nil || semantic.Dataflow != nil {
				t.Fatalf("unsupported command syntax should be incomplete without dataflow: extract=%+v analyze=%+v", parsed, semantic)
			}
		})
	}
}

func TestStatefulCommandsShareWorkLimitsAndCancellation(t *testing.T) {
	query := `index=main | autoregress value as prev_value p=1 | where prev_value>10`
	baselineBudget, cancel := newParseBudget(context.Background(), defaultParseLimits())
	baseline := extractConditionsInternal(query, baselineBudget)
	usedWork, usedOutput := baselineBudget.work, baselineBudget.output
	cancel()
	if len(baseline.Errors) != 0 || baseline.Dataflow == nil || baseline.Dataflow.Complete {
		t.Fatalf("baseline stateful parse: %+v", baseline)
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

func hasConditionField(conditions []Condition, field string) bool {
	for _, condition := range conditions {
		if condition.Field == field {
			return true
		}
	}
	return false
}

package spl

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestAddinfoGeneratesScopedBindings(t *testing.T) {
	query := `index=main | addinfo | where info_min_time=100 | where host="web"`
	parsed, semantic := ExtractConditions(query), AnalyzeQuery(query)
	for api, got := range map[string]struct {
		flow       *QueryDataflow
		conditions []Condition
		warnings   []string
		errors     []string
	}{
		"extract": {parsed.Dataflow, parsed.Conditions, parsed.Warnings, parsed.Errors},
		"analyze": {semantic.Dataflow, semantic.Conditions, semantic.Warnings, semantic.Errors},
	} {
		t.Run(api, func(t *testing.T) {
			if len(got.errors) != 0 || len(got.warnings) != 0 || got.flow == nil || !got.flow.Complete {
				t.Fatalf("addinfo should have complete dataflow: errors=%q warnings=%q flow=%+v", got.errors, got.warnings, got.flow)
			}
			if len(got.flow.Stages) != 4 || got.flow.Stages[1].Command != "addinfo" || got.flow.Stages[1].Effect != "assign" {
				t.Fatalf("addinfo stage classification: %+v", got.flow.Stages)
			}
			wantFields := []string{"info_min_time", "info_max_time", "info_sid", "info_search_time"}
			generated := make([]string, 0, len(wantFields))
			generatedIDs := make(map[string]string)
			for _, id := range got.flow.Stages[1].BindingIDs {
				for _, binding := range got.flow.Bindings {
					if binding.ID == id {
						if binding.Kind != "generated" || binding.InputScopeID != got.flow.Stages[1].Inputs[0].ScopeID || binding.StageID != got.flow.Stages[1].ID {
							t.Fatalf("invalid generated binding: %+v", binding)
						}
						generated = append(generated, binding.Field)
						generatedIDs[binding.Field] = binding.ID
					}
				}
			}
			if !reflect.DeepEqual(generated, wantFields) {
				t.Fatalf("generated fields = %q, want %q", generated, wantFields)
			}
			var minTime, host *Condition
			for i := range got.conditions {
				switch got.conditions[i].Field {
				case "info_min_time":
					minTime = &got.conditions[i]
				case "host":
					host = &got.conditions[i]
				}
			}
			if minTime == nil || minTime.FieldBinding == nil || minTime.FieldBinding.Kind != "binding" ||
				minTime.FieldBinding.BindingID != generatedIDs["info_min_time"] {
				t.Fatalf("generated field read was not bound: %+v", minTime)
			}
			if host == nil || host.FieldBinding == nil || host.FieldBinding.Kind != "input" {
				t.Fatalf("untouched input field lost its input provenance: %+v", host)
			}
		})
	}
	assertAddinfoJSON(t, parsed, semantic)
}

func TestAddinfoOverridesGeneratedNamesAndPreservesSelectedFields(t *testing.T) {
	query := `index=main | eval info_min_time=old, keep=source | addinfo | where info_min_time=100 | where keep="source" | where untouched="yes"`
	for api, got := range map[string]struct {
		conditions []Condition
		flow       *QueryDataflow
		warnings   []string
		errors     []string
	}{
		"extract": {ExtractConditions(query).Conditions, ExtractConditions(query).Dataflow, ExtractConditions(query).Warnings, ExtractConditions(query).Errors},
		"analyze": {AnalyzeQuery(query).Conditions, AnalyzeQuery(query).Dataflow, AnalyzeQuery(query).Warnings, AnalyzeQuery(query).Errors},
	} {
		conditions, flow, warnings, errors := got.conditions, got.flow, got.warnings, got.errors
		if len(errors) != 0 || len(warnings) != 0 || flow == nil || !flow.Complete {
			t.Fatalf("%s: incomplete addinfo override flow: errors=%q warnings=%q flow=%+v", api, errors, warnings, flow)
		}
		var minTime, keep, untouched *Condition
		for i := range conditions {
			switch conditions[i].Field {
			case "info_min_time":
				minTime = &conditions[i]
			case "keep":
				keep = &conditions[i]
			case "untouched":
				untouched = &conditions[i]
			}
		}
		if minTime == nil || minTime.FieldBinding == nil || minTime.FieldBinding.Kind != "binding" {
			t.Fatalf("%s: addinfo did not replace the prior info_min_time binding: %+v", api, minTime)
		}
		binding := fieldBindingByID(t, flow, minTime.FieldBinding.BindingID)
		if binding.Kind != "generated" || binding.StageID != flow.Stages[2].ID {
			t.Fatalf("%s: stale generated-field ownership: %+v", api, binding)
		}
		if keep == nil || keep.FieldBinding == nil || keep.FieldBinding.Kind != "binding" || fieldBindingByID(t, flow, keep.FieldBinding.BindingID).StageID != flow.Stages[1].ID {
			t.Fatalf("%s: untouched assignment lost: %+v", api, keep)
		}
		if untouched == nil || untouched.FieldBinding == nil || untouched.FieldBinding.Kind != "input" {
			t.Fatalf("%s: input field lost across addinfo: %+v", api, untouched)
		}
	}

	selected := `index=main | addinfo | table info_sid, info_max_time | where info_sid="sid"`
	for api, flow := range map[string]*QueryDataflow{
		"extract": ExtractConditions(selected).Dataflow,
		"analyze": AnalyzeQuery(selected).Dataflow,
	} {
		if flow == nil || !flow.Complete || len(flow.Stages) != 4 || flow.Stages[1].Command != "addinfo" ||
			flow.Scopes[flowScopeIndex(t, flow, flow.Stages[2].OutputScopeID)].Mode != "closed" {
			t.Fatalf("%s: selected addinfo fields were not preserved: %+v", api, flow)
		}
	}
}

func TestAddinfoCommandCaseAndArguments(t *testing.T) {
	query := `index=main | AdDiNfO | where info_sid="sid"`
	stages := ClassifyPipelineStages(query)
	if len(stages) != 3 || stages[1].CommandType != "addinfo" {
		t.Fatalf("case-insensitive addinfo classification: %+v", stages)
	}
	for api, flow := range map[string]*QueryDataflow{"extract": ExtractConditions(query).Dataflow, "analyze": AnalyzeQuery(query).Dataflow} {
		if flow == nil || !flow.Complete || flow.Stages[1].Command != "addinfo" || len(flow.Stages[1].BindingIDs) != 4 {
			t.Fatalf("%s: addinfo case handling: %+v", api, flow)
		}
	}

	malformed := `index=main | addinfo ignored | where info_min_time=100`
	for api, flow := range map[string]*QueryDataflow{"extract": ExtractConditions(malformed).Dataflow, "analyze": AnalyzeQuery(malformed).Dataflow} {
		if flow == nil || flow.Complete || flow.Stages[1].Command != "addinfo" || flow.Stages[1].Effect != "opaque" || len(flow.Stages[1].BindingIDs) != 0 {
			t.Fatalf("%s: unsupported addinfo arguments must fail closed: %+v", api, flow)
		}
	}
	searchPredicate := `index=main | addinfo=ignored`
	for api, flow := range map[string]*QueryDataflow{"extract": ExtractConditions(searchPredicate).Dataflow, "analyze": AnalyzeQuery(searchPredicate).Dataflow} {
		if flow == nil || !flow.Complete || flow.Stages[1].Command != "search" || flow.Stages[1].Effect != "filter" {
			t.Fatalf("%s: addinfo field predicate was misclassified: %+v", api, flow)
		}
	}
}

func TestAddinfoSharedBudgetAndCancellation(t *testing.T) {
	query := `index=main | addinfo | where info_min_time=100`
	baselineBudget, cancel := newParseBudget(context.Background(), defaultParseLimits())
	baseline := extractConditionsInternal(query, baselineBudget)
	usedWork, usedOutput := baselineBudget.work, baselineBudget.output
	cancel()
	if len(baseline.Errors) != 0 || baseline.Dataflow == nil || !baseline.Dataflow.Complete {
		t.Fatalf("baseline addinfo parse: %+v", baseline)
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
	for api, errors := range map[string][]string{"extract": ExtractConditionsContext(ctx, query).Errors, "analyze": AnalyzeQueryContext(ctx, query).Errors} {
		if len(errors) != 1 || !strings.Contains(errors[0], "context canceled") {
			t.Fatalf("%s cancellation errors: %q", api, errors)
		}
	}
}

func assertAddinfoJSON(t *testing.T, parsed *ParseResult, semantic *SemanticQuery) {
	t.Helper()
	for api, value := range map[string]any{"extract": parsed, "analyze": semantic} {
		encoded, err := json.Marshal(value)
		if err != nil {
			t.Fatalf("%s marshal: %v", api, err)
		}
		var payload struct {
			Dataflow QueryDataflow `json:"dataflow"`
		}
		if err := json.Unmarshal(encoded, &payload); err != nil {
			t.Fatalf("%s unmarshal: %v", api, err)
		}
		if !payload.Dataflow.Complete || len(payload.Dataflow.Stages) != 4 || payload.Dataflow.Stages[1].Command != "addinfo" || len(payload.Dataflow.Stages[1].BindingIDs) != 4 {
			t.Fatalf("%s JSON dataflow: %+v", api, payload.Dataflow)
		}
	}
}

func fieldBindingByID(t *testing.T, flow *QueryDataflow, id string) FieldBinding {
	t.Helper()
	for _, binding := range flow.Bindings {
		if binding.ID == id {
			return binding
		}
	}
	t.Fatalf("binding %q absent from dataflow %+v", id, flow.Bindings)
	return FieldBinding{}
}

func flowScopeIndex(t *testing.T, flow *QueryDataflow, id string) int {
	t.Helper()
	for i, scope := range flow.Scopes {
		if scope.ID == id {
			return i
		}
	}
	t.Fatalf("scope %q absent from dataflow %+v", id, flow.Scopes)
	return -1
}

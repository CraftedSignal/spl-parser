package spl

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestRegexPipelineStageMetadataPreservesOpaqueFilterSemantics(t *testing.T) {
	for _, query := range []string{
		`index=main | regex field="foo.*"`,
		`index=main | regex field!="foo.*"`,
		`index=main | regex "foo.*"`,
		`index=main | regex _raw="a|b\"c"`,
		`index=main | regex search="foo.*"`,
		"index=main | regex ``` regex command\n field=\"foo.*\"",
		`index=main | ReGeX field = "foo.*"`,
	} {
		t.Run(query, func(t *testing.T) {
			parsed := ExtractConditions(query)
			semantic := AnalyzeQuery(query)
			for name, got := range map[string]struct {
				incomplete    bool
				expressionNil bool
				warnings      []string
				dataflow      *QueryDataflow
				commands      []string
				conditions    []Condition
				errors        []string
			}{
				"extract": {parsed.ExpressionIncomplete, parsed.Expression == nil, parsed.Warnings, parsed.Dataflow, parsed.Commands, parsed.Conditions, parsed.Errors},
				"analyze": {semantic.ExpressionIncomplete, semantic.Expression == nil, semantic.Warnings, semantic.Dataflow, semantic.Commands, semantic.Conditions, semantic.Errors},
			} {
				if len(got.errors) != 0 || !got.incomplete || !got.expressionNil || len(got.warnings) == 0 {
					t.Errorf("%s did not preserve incomplete opaque regex semantics: %#v", name, got)
				}
				if got.dataflow == nil || !got.dataflow.Complete || len(got.dataflow.Stages) != 2 {
					t.Fatalf("%s lost stage metadata: %#v", name, got.dataflow)
				}
				stage := got.dataflow.Stages[1]
				wantSource := query[strings.Index(query, "|")+1:]
				if stage.Command != "regex" || stage.Effect != "filter" || stage.PipeStage != 1 || stage.Source != wantSource ||
					stage.OutputScopeID == "" || len(stage.Inputs) != 1 || stage.Inputs[0].ScopeID != "s1" || len(stage.BindingIDs) != 0 {
					t.Errorf("%s lost regex stage ownership/source/filter scope: %#v", name, stage)
				}
				var outputScope *FieldScope
				for i := range got.dataflow.Scopes {
					if got.dataflow.Scopes[i].ID == stage.OutputScopeID {
						outputScope = &got.dataflow.Scopes[i]
						break
					}
				}
				if outputScope == nil || outputScope.Mode != "inherit" || outputScope.ParentID != "s1" || len(got.conditions) != 1 || got.conditions[0].Field != "index" {
					t.Errorf("%s changed regex filter scope or fabricated a condition: scope=%#v conditions=%#v", name, outputScope, got.conditions)
				}
				if len(got.commands) != 1 || got.commands[0] != "regex" {
					t.Errorf("%s omitted regex command inventory: %#v", name, got.commands)
				}
			}
		})
	}
}

func TestRegexPipelineSearchPredicateControls(t *testing.T) {
	for _, test := range []struct {
		query, field string
		stageIndex   int
	}{
		{`index=main | regex=foo`, "regex", 1},
		{`index=main | regex IN (1,2)`, "regex", 1},
		{`regex field="foo.*"`, "field", 0},
	} {
		result := AnalyzeQuery(test.query)
		if len(result.Errors) != 0 || result.Dataflow == nil || len(result.Dataflow.Stages) <= test.stageIndex {
			t.Fatalf("control query failed: %q: %#v", test.query, result)
		}
		stage := result.Dataflow.Stages[test.stageIndex]
		found := false
		for _, condition := range result.Conditions {
			if condition.Field == test.field && condition.Operator != "" {
				found = true
			}
		}
		if stage.Command != "search" || !found {
			t.Fatalf("regex field predicate was reclassified as a command: %q: %#v", test.query, result)
		}
	}
	// Without separating whitespace, the token sequence is not the recognized
	// regex command shape. Keep it opaque/incomplete instead of guessing.
	adjacent := AnalyzeQuery(`index=main | regex"foo.*"`)
	if len(adjacent.Errors) == 0 && !adjacent.ExpressionIncomplete {
		t.Fatalf("adjacent regex token was unexpectedly accepted: %#v", adjacent)
	}
	if adjacent.Dataflow == nil || len(adjacent.Dataflow.Stages) < 2 || adjacent.Dataflow.Stages[1].Command == "regex" {
		t.Fatalf("adjacent regex token was incorrectly classified as a command: %#v", adjacent.Dataflow)
	}
}

func TestMalformedRegexPipelineRemainsIncomplete(t *testing.T) {
	for _, query := range []string{
		`index=main | regex field`,
		`index=main | regex field="unterminated`,
		`index=main | regex field=`,
	} {
		result := AnalyzeQuery(query)
		if len(result.Errors) == 0 && !result.ExpressionIncomplete {
			t.Errorf("malformed regex stage was accepted as complete: %q: %#v", query, result)
		}
		if result.Dataflow != nil && len(result.Dataflow.Stages) > 1 && result.Dataflow.Stages[1].Command == "regex" {
			t.Errorf("malformed regex stage received exact command metadata: %q: %#v", query, result.Dataflow.Stages[1])
		}
	}
}

func TestRegexPipelineHonorsCancellationAndWorkBudget(t *testing.T) {
	query := `index=main | regex field="foo.*"`
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if result := ExtractConditionsContext(ctx, query); result == nil || len(result.Errors) != 1 || !strings.Contains(result.Errors[0], "context canceled") {
		t.Fatalf("canceled extraction did not propagate cancellation: %#v", result)
	}
	if result := AnalyzeQueryContext(ctx, query); result == nil || len(result.Errors) != 1 || !strings.Contains(result.Errors[0], "context canceled") {
		t.Fatalf("canceled analysis did not propagate cancellation: %#v", result)
	}
	limits := defaultParseLimits()
	limits.maxWork = 1
	if result := extractConditionsContext(context.Background(), query, limits); result == nil || len(result.Errors) != 1 || !strings.Contains(result.Errors[0], "work budget") {
		t.Fatalf("regex inventory escaped the shared work budget: %#v", result)
	}
	if result := analyzeQueryContext(context.Background(), query, limits); result == nil || len(result.Errors) != 1 || !strings.Contains(result.Errors[0], "work budget") {
		t.Fatalf("regex analysis escaped the shared work budget: %#v", result)
	}
}

func TestRegexPipelineJSONRetainsStageSource(t *testing.T) {
	query := `index=main | regex _raw="a|b\"c"`
	result := ExtractConditions(query)
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var restored ParseResult
	if err := json.Unmarshal(encoded, &restored); err != nil {
		t.Fatal(err)
	}
	if len(restored.Dataflow.Stages) != 2 || restored.Dataflow.Stages[1].Command != "regex" ||
		restored.Dataflow.Stages[1].Source != ` regex _raw="a|b\"c"` {
		t.Fatalf("JSON round trip lost regex stage source: %#v", restored.Dataflow)
	}
	semantic := AnalyzeQuery(query)
	encoded, err = json.Marshal(semantic)
	if err != nil {
		t.Fatal(err)
	}
	var restoredSemantic SemanticQuery
	if err := json.Unmarshal(encoded, &restoredSemantic); err != nil {
		t.Fatal(err)
	}
	if len(restoredSemantic.Dataflow.Stages) != 2 || restoredSemantic.Dataflow.Stages[1].Command != "regex" ||
		restoredSemantic.Dataflow.Stages[1].Source != ` regex _raw="a|b\"c"` {
		t.Fatalf("semantic JSON round trip lost regex stage source: %#v", restoredSemantic.Dataflow)
	}
}

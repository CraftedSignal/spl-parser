package spl

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestImplicitPipelineFieldConditionsAreExtracted(t *testing.T) {
	for _, query := range []string{
		`index=main | foo IN (1,2)`,
		`index=main | kv IN (1,2)`,
		`index=main | foo IN (1,2) | where bar=3`,
		`index=main | (foo IN (1,2) OR bar IN (3,4))`,
		`index=main | foo=bar`,
		`index=main | foo>1`,
		`index=main | NOT foo=bar`,
		`index=main | (foo=bar OR baz IN (1,2))`,
	} {
		t.Run(query, func(t *testing.T) {
			parsed := ExtractConditions(query)
			semantic := AnalyzeQuery(query)
			for name, result := range map[string]struct {
				conditions []Condition
				errors     []string
			}{
				"extract": {parsed.Conditions, parsed.Errors},
				"analyze": {semantic.Conditions, semantic.Errors},
			} {
				if len(result.errors) != 0 {
					t.Fatalf("%s: %v", name, result.errors)
				}
				var found int
				for _, condition := range result.conditions {
					if condition.PipeStage == 1 {
						found++
						if condition.LHS == nil || condition.LHS.Source != condition.Field || condition.RHS == nil || condition.RHS.Source == "" {
							t.Errorf("%s lost predicate source: %#v", name, condition)
						}
						if condition.Operator == "in" {
							want := []string{"1", "2"}
							if condition.Field == "bar" || condition.Field == "baz" {
								want = []string{"3", "4"}
								if condition.Field == "baz" {
									want = []string{"1", "2"}
								}
							}
							if len(condition.Alternatives) != 2 || condition.Alternatives[0] != want[0] || condition.Alternatives[1] != want[1] ||
								len(condition.RHS.Items) != 2 || condition.RHS.Items[0].Source != want[0] || condition.RHS.Items[1].Source != want[1] {
								t.Errorf("%s lost IN values/source: %#v", name, condition)
							}
						}
					}
				}
				want := 1
				if strings.Contains(query, " OR ") {
					want = 2
				}
				if found != want {
					t.Errorf("%s: got %d pipeline conditions, want %d: %#v", name, found, want, result.conditions)
				}
			}
			encoded, err := json.Marshal(parsed)
			if err != nil {
				t.Fatal(err)
			}
			var restored ParseResult
			if err := json.Unmarshal(encoded, &restored); err != nil {
				t.Fatal(err)
			}
			if len(restored.Conditions) != len(parsed.Conditions) {
				t.Fatalf("JSON round trip lost conditions: %#v", restored.Conditions)
			}
			encoded, err = json.Marshal(semantic)
			if err != nil {
				t.Fatal(err)
			}
			var restoredSemantic SemanticQuery
			if err := json.Unmarshal(encoded, &restoredSemantic); err != nil {
				t.Fatal(err)
			}
			if len(restoredSemantic.Conditions) != len(semantic.Conditions) {
				t.Fatalf("semantic JSON round trip lost conditions: %#v", restoredSemantic.Conditions)
			}
		})
	}
}

func TestImplicitPipelineConditionsInNestedQuery(t *testing.T) {
	result := AnalyzeQuery(`index=main | join id [search index=other | foo IN (1,2)]`)
	if len(result.Errors) != 0 || len(result.Joins) != 1 || result.Joins[0].Subquery == nil {
		t.Fatalf("nested query failed: %#v", result)
	}
	var found bool
	for _, condition := range result.Joins[0].Subquery.Conditions {
		if condition.Field == "foo" && condition.Operator == "in" {
			found = condition.PipeStage == 1 && len(condition.Alternatives) == 2 && condition.Alternatives[0] == "1" && condition.Alternatives[1] == "2"
		}
	}
	if !found {
		t.Fatalf("implicit IN condition missing from nested query: %#v", result.Joins[0].Subquery.Conditions)
	}
}

func TestImplicitPipelineINControlsAndCommandOperands(t *testing.T) {
	for _, query := range []string{
		`index=main | search foo IN (1,2)`,
		`index=main | search foo=bar`,
	} {
		result := ExtractConditions(query)
		if len(result.Errors) != 0 || result.Dataflow == nil {
			t.Fatalf("control query failed: %q: %#v", query, result)
		}
	}

	// These are grammar fallbacks for extraction commands with options. Their
	// operands must not be reinterpreted as search predicates.
	for _, query := range []string{
		`index=main | extract reload=true | where username="u"`,
		`index=main | kv pairdelim="," kvdelim="=" | where username="u"`,
		`index=main | extract kv IN (1,2)`,
		`index=main | map search="index=foo"`,
		`index=main | mystery foo=bar`,
		`index=main | mystery foo IN (1,2)`,
	} {
		result := ExtractConditions(query)
		for _, condition := range result.Conditions {
			if condition.PipeStage == 1 {
				t.Errorf("ambiguous command option became a search predicate: %q: %#v", query, condition)
			}
		}
	}
}

func TestImplicitPipelineSearchINHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	query := `index=main | foo IN (1,2)`
	if result := ExtractConditionsContext(ctx, query); result == nil || len(result.Errors) != 1 ||
		!strings.Contains(result.Errors[0], "context canceled") || len(result.Conditions) != 0 {
		t.Fatalf("cancelled extract returned partial conditions: %#v", result)
	}
	if result := AnalyzeQueryContext(ctx, query); result == nil || len(result.Errors) != 1 ||
		!strings.Contains(result.Errors[0], "context canceled") || len(result.Conditions) != 0 {
		t.Fatalf("cancelled analysis returned partial conditions: %#v", result)
	}
}

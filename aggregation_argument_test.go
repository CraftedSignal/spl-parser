package spl

import (
	"context"
	"reflect"
	"testing"
)

func TestNativeAggregationArgumentReferences(t *testing.T) {
	cases := []struct {
		name       string
		query      string
		functions  []string
		fields     [][]string
		complete   []bool
		kinds      []AggregationArgumentKind
		plainField []string
	}{
		{
			name:      "nested eval references computed tag",
			query:     `| union [search index=a x=1 | eval tag="a"] [search index=b y=2 | eval tag="b"] | stats dc(eval(if(in(tag, "a", "b"), tag, null()))) as rules by host | where rules >= 2`,
			functions: []string{"eval"}, fields: [][]string{{"tag"}}, complete: []bool{true}, kinds: []AggregationArgumentKind{AggregationArgumentCall},
		},
		{
			name:      "double quoted literal is not a field",
			query:     `| stats dc(eval("tag")) as rules`,
			functions: []string{"eval"}, fields: [][]string{{}}, complete: []bool{true}, kinds: []AggregationArgumentKind{AggregationArgumentCall},
		},
		{
			name:      "single quoted field is a reference",
			query:     `| stats dc(eval('tag')) as rules`,
			functions: []string{"eval"}, fields: [][]string{{"tag"}}, complete: []bool{true}, kinds: []AggregationArgumentKind{AggregationArgumentCall},
		},
		{
			name:      "multiple arguments preserve order and plain field behavior",
			query:     `| stats dc(eval(if(tag="a", tag, null()))) as rules, sum(bytes) as total, count`,
			functions: []string{"eval", "", ""}, fields: [][]string{{"tag"}, nil, nil}, complete: []bool{true, false, false}, kinds: []AggregationArgumentKind{AggregationArgumentCall, "", ""}, plainField: []string{"", "bytes", ""},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := ExtractConditions(tc.query)
			if len(result.Errors) != 0 {
				t.Fatalf("query rejected: %v", result.Errors)
			}
			if len(result.Aggregations) != len(tc.functions) {
				t.Fatalf("got %d aggregations, want %d: %+v", len(result.Aggregations), len(tc.functions), result.Aggregations)
			}
			for i, aggregation := range result.Aggregations {
				if aggregation.Function != "dc" && aggregation.Function != "sum" && aggregation.Function != "count" {
					t.Errorf("aggregation %d function changed: %+v", i, aggregation)
				}
				if tc.plainField != nil && aggregation.Field != tc.plainField[i] {
					t.Errorf("aggregation %d legacy field = %q, want %q", i, aggregation.Field, tc.plainField[i])
				}
				if tc.kinds[i] == "" {
					if aggregation.Argument != nil {
						t.Errorf("aggregation %d unexpectedly gained argument: %+v", i, aggregation.Argument)
					}
					continue
				}
				if aggregation.Argument == nil {
					t.Fatalf("aggregation %d missing native argument", i)
				}
				if aggregation.Argument.Kind != tc.kinds[i] || aggregation.Argument.Function != tc.functions[i] || aggregation.Argument.Complete != tc.complete[i] || !reflect.DeepEqual(aggregation.Argument.ReferencedFields, tc.fields[i]) {
					t.Errorf("aggregation %d argument = %+v, want kind=%q function=%q fields=%v complete=%t", i, aggregation.Argument, tc.kinds[i], tc.functions[i], tc.fields[i], tc.complete[i])
				}
			}
		})
	}
}

func TestSemanticAggregationArgumentOwnership(t *testing.T) {
	budget, cancel := newParseBudget(context.Background(), defaultParseLimits())
	defer cancel()
	native := &ParseResult{Aggregations: []Aggregation{{
		Command: "stats", Function: "dc",
		Argument: &AggregationArgument{
			Kind: AggregationArgumentCall, Function: "eval",
			ReferencedFields: []string{"tag", "host"}, Complete: true,
		},
	}}}
	semantic := semanticFromExtraction(native, budget)
	if len(semantic.Aggregations) != 1 || semantic.Aggregations[0].Argument == nil || !reflect.DeepEqual(semantic.Aggregations[0], native.Aggregations[0]) || semantic.Aggregations[0].Argument.ReferencedFields == nil {
		t.Fatalf("semantic conversion changed aggregation fact shape: native=%+v semantic=%+v", native.Aggregations, semantic.Aggregations)
	}

	semantic.Aggregations[0].Argument.Function = "changed-semantic"
	semantic.Aggregations[0].Argument.ReferencedFields[0] = "changed-semantic"
	if native.Aggregations[0].Argument.Function != "eval" || native.Aggregations[0].Argument.ReferencedFields[0] != "tag" {
		t.Fatalf("semantic mutation reached extraction aggregation: %+v", native.Aggregations[0])
	}
	native.Aggregations[0].Argument.Kind = AggregationArgumentExpression
	native.Aggregations[0].Argument.ReferencedFields[1] = "changed-native"
	if semantic.Aggregations[0].Argument.Kind != AggregationArgumentCall || semantic.Aggregations[0].Argument.ReferencedFields[1] != "host" {
		t.Fatalf("extraction mutation reached semantic aggregation: %+v", semantic.Aggregations[0])
	}

	emptyNative := &ParseResult{Aggregations: []Aggregation{{
		Command: "stats", Function: "dc",
		Argument: &AggregationArgument{Kind: AggregationArgumentCall, Function: "eval", ReferencedFields: []string{}, Complete: true},
	}}}
	emptySemantic := semanticFromExtraction(emptyNative, budget)
	if emptySemantic.Aggregations[0].Argument == nil || emptySemantic.Aggregations[0].Argument.ReferencedFields == nil || len(emptySemantic.Aggregations[0].Argument.ReferencedFields) != 0 {
		t.Fatalf("semantic conversion lost explicit empty reference slice: %+v", emptySemantic.Aggregations)
	}
}

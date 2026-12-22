package spl

import "testing"

func TestSearchSubsearchBooleanSource(t *testing.T) {
	tests := []struct {
		name, query, source string
		operator            BooleanOperator
		conditions          int
	}{
		{"and", "index=outer [ search index=inner ]", "[ search index=inner ]", BooleanAnd, 1},
		{"or", "index=outer OR [search index=inner]", "[search index=inner]", BooleanOr, 1},
		{"only", "[search index=inner]", "[search index=inner]", "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ExtractConditions(tt.query)
			if result.ExpressionIncomplete || result.Expression == nil {
				t.Fatalf("expected complete expression, got incomplete=%t expression=%+v errors=%v", result.ExpressionIncomplete, result.Expression, result.Errors)
			}
			if len(result.Conditions) != tt.conditions {
				t.Fatalf("conditions=%+v, want %d", result.Conditions, tt.conditions)
			}
			if tt.operator != "" && result.Expression.Operator != tt.operator {
				t.Fatalf("operator=%q, want %q", result.Expression.Operator, tt.operator)
			}
			var scalar *ScalarPredicate
			if result.Expression.Operator == BooleanScalar {
				scalar = result.Expression.Scalar
			} else {
				for _, child := range result.Expression.Children {
					if child.Operator == BooleanScalar {
						scalar = child.Scalar
					}
				}
			}
			if scalar == nil || scalar.Expression != tt.source || scalar.Context != PredicateSearch || scalar.PipeStage != 0 {
				t.Fatalf("scalar=%+v, want exact opaque subsearch source at search stage", scalar)
			}
			if len(result.Subsearches) != 1 || len(result.Subsearches[0].Conditions) != 1 || result.Subsearches[0].Conditions[0].Field != "index" {
				t.Fatalf("nested query was not preserved independently: %+v", result.Subsearches)
			}
		})
	}
}

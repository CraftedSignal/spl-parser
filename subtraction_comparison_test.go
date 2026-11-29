package spl

import (
	"context"
	"testing"
)

// Subtraction is arithmetic on two numbers, including numeric fields.
// https://help.splunk.com/en/splunk-enterprise/spl-search-reference/10.6/search-commands/eval
func TestSubtractionComparisonRemainsWhole(t *testing.T) {
	for _, expression := range []string{`x=2-1`, `x=2 - 1`, `x=a-b`, `x=a - b`, `x=-2-1`, `x=2--1`, `x=(a-b)`, `a-b>x`, `x=lower(a)-b`, `x=a-b-c`} {
		t.Run(expression, func(t *testing.T) {
			query := "| where " + expression
			for name, r := range map[string]*ParseResult{"extract": ExtractConditions(query), "extract-context": ExtractConditionsContext(context.Background(), query)} {
				if len(r.Errors) > 0 || r.ExpressionIncomplete || len(r.Conditions) != 0 || r.Expression == nil || r.Expression.Operator != BooleanScalar || r.Expression.Scalar == nil || r.Expression.Scalar.Expression != expression {
					t.Errorf("%s truncated arithmetic comparison: %+v", name, r)
				}
			}
			r := AnalyzeQuery(query)
			if len(r.Errors) > 0 || r.ExpressionIncomplete || len(r.Conditions) != 0 || r.Expression == nil || r.Expression.Operator != BooleanScalar || r.Expression.Scalar == nil || r.Expression.Scalar.Expression != expression {
				t.Errorf("analyze truncated arithmetic comparison: %+v", r)
			}
		})
	}
}

func TestSubtractionComparisonBooleanComposition(t *testing.T) {
	const query = `search index=main | where NOT (x=a-b) OR status=200`
	r := ExtractConditions(query)
	if len(r.Errors) > 0 || r.ExpressionIncomplete || r.Expression == nil || len(r.Conditions) != 2 {
		t.Fatalf("comparison composition: %+v", r)
	}
	if r.Expression.Operator != BooleanAnd || len(r.Expression.Children) != 2 {
		t.Fatalf("scope conjunction: %+v", r.Expression)
	}
	branch := r.Expression.Children[1]
	if branch.Operator != BooleanOr || len(branch.Children) != 2 || branch.Children[0].Scalar == nil || !branch.Children[0].Scalar.Negated || branch.Children[0].Scalar.Expression != `x=a-b` {
		t.Fatalf("lost negated subtraction: %+v", branch)
	}
	scalar := branch.Children[0].Scalar
	if scalar.Context != PredicateEval || scalar.StageID == "" || scalar.InputScopeID == "" {
		t.Fatalf("lost scalar provenance: %+v", scalar)
	}
	assertHasCondition(t, r.Conditions, ExpectedCondition{Field: "status", Value: "200"})
}

func TestSubtractionDoesNotChangeSearchBareValues(t *testing.T) {
	for _, query := range []string{`host=web-01`, `search host=web-01`, `search host=web-01 | where status=200`} {
		r := ExtractConditions(query)
		if len(r.Errors) > 0 || r.ExpressionIncomplete {
			t.Fatalf("search hyphen value: %+v", r)
		}
		assertHasCondition(t, r.Conditions, ExpectedCondition{Field: "host", Value: "web-01"})
	}
}

func TestAmbiguousSubtractionMultiplicationIsNotCertified(t *testing.T) {
	for _, query := range []string{`| where x=a - b*2`, `| where x=a-b*2`, `| where x=2*-1`} {
		r := ExtractConditions(query)
		if !r.ExpressionIncomplete || r.Expression != nil || len(r.Warnings) == 0 {
			t.Fatalf("partial arithmetic certified complete for %q: %+v", query, r)
		}
		s := AnalyzeQuery(query)
		if !s.ExpressionIncomplete || s.Expression != nil || len(s.Warnings) == 0 {
			t.Fatalf("partial semantic arithmetic certified complete for %q: %+v", query, s)
		}
	}
}

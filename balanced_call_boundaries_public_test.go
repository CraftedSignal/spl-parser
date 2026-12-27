package spl_test

import (
	"testing"

	spl "github.com/craftedsignal/spl-parser"
)

func TestBalancedWhereUppercaseBoundaries(t *testing.T) {
	for _, tc := range []struct {
		word string
		op   spl.BooleanOperator
	}{{"AND", spl.BooleanAnd}, {"OR", spl.BooleanOr}} {
		if !t.Run(tc.word, func(t *testing.T) {
			q := spl.AnalyzeQuery(`| where isnull(a) ` + tc.word + ` isnull(b)`)
			if len(q.Errors) != 0 || q.ExpressionIncomplete || q.Expression == nil || q.Expression.Operator != tc.op || len(q.Conditions) != 2 || q.Conditions[0].Field != "a" || q.Conditions[1].Field != "b" || q.Conditions[0].Operator != "isnull" || q.Conditions[1].Operator != "isnull" {
				t.Fatalf("uppercase boolean scope lost: %#v", q)
			}
		}) {
			return
		}
	}
}
func TestBalancedComputedMatchSource(t *testing.T) {
	source := `match(a,"x" . lower(b))`
	q := spl.AnalyzeQuery(`| where ` + source)
	if len(q.Errors) != 0 || q.ExpressionIncomplete || q.Expression == nil || q.Expression.Operator != spl.BooleanScalar || q.Expression.Scalar == nil || q.Expression.Scalar.Expression != source {
		t.Fatalf("computed source lost: %#v", q)
	}
	for _, c := range q.Conditions {
		if c.Operator == "matches" {
			t.Fatalf("invented typed match: %#v", c)
		}
	}
}
func TestBalancedOuterSuffixAuthoredSource(t *testing.T) {
	for _, expr := range []string{`f(a+1)+1`, `f(a+1)=1`, `f(a+1) IN (1,2)`, `f(a+1) NOT IN (1,2)`, `f(a+1) LIKE "x%"`, `f(a+1) g(b)`} {
		if !t.Run(expr, func(t *testing.T) {
			q := spl.AnalyzeQuery(`search index=main | eval alias=` + expr + ` | where alias="ok"`)
			if len(q.Errors) != 0 || q.Dataflow == nil || len(q.Dataflow.Bindings) != 1 || q.Dataflow.Bindings[0].Expression != expr {
				t.Fatalf("full outer suffix unavailable: errors=%q flow=%#v", q.Errors, q.Dataflow)
			}
			binding := q.Dataflow.Bindings[0]
			found := false
			for _, c := range q.Conditions {
				if c.Field == "a" || c.Field == "b" {
					t.Fatalf("inner field leaked: %#v", c)
				}
				if c.Field == "alias" {
					found = true
					if c.FieldBinding == nil || c.FieldBinding.BindingID != binding.ID {
						t.Fatalf("alias binding changed: %#v", c)
					}
				}
			}
			if !found {
				t.Fatal("alias filter absent")
			}
		}) {
			return
		}
	}
}

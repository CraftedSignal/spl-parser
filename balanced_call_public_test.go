package spl_test

import (
	"strings"
	"testing"

	spl "github.com/craftedsignal/spl-parser"
)

func TestBalancedEvalComplexAuthoredOwnership(t *testing.T) {
	for _, expr := range []string{`f(a+1)`, `f("x" . lower(b))`, `f((a=b))`, `f(a.b)`, `f(-2)`, `f((a=b),a+1,g(-2),a b)`} {
		if !t.Run(expr, func(t *testing.T) {
			q := spl.AnalyzeQuery(`search index=main | eval alias=` + expr + ` | where alias="ok"`)
			if len(q.Errors) != 0 || q.Dataflow == nil || len(q.Dataflow.Stages) != 3 || len(q.Dataflow.Bindings) != 1 {
				t.Fatalf("authored scope unavailable: errors=%q flow=%#v", q.Errors, q.Dataflow)
			}
			b := q.Dataflow.Bindings[0]
			if b.Field != "alias" || b.Expression != expr || q.Dataflow.Stages[0].Command != "search" || q.Dataflow.Stages[1].Command != "eval" || q.Dataflow.Stages[2].Command != "where" || !strings.Contains(q.Dataflow.Stages[1].Source, `eval alias=`+expr) {
				t.Fatalf("authored binding/stages lost: %#v", q.Dataflow)
			}
			found := false
			for _, c := range q.Conditions {
				if c.Field == "a" || c.Field == "b" || c.Field == "a.b" {
					t.Fatalf("internal predicate leaked: %#v", c)
				}
				if c.Field == "alias" {
					found = true
					if c.FieldBinding == nil || c.FieldBinding.BindingID != b.ID {
						t.Fatalf("filter binding lost: %#v", c)
					}
				}
			}
			if !found {
				t.Fatal("authored alias filter absent")
			}
		}) {
			return
		}
	}
}

func TestBalancedWhereComputedMatchOpaque(t *testing.T) {
	source := `match(path,"^" . replace(root,"x","y"))`
	q := spl.AnalyzeQuery(`| where ` + source)
	if len(q.Errors) != 0 || q.ExpressionIncomplete || q.Expression == nil || q.Expression.Operator != spl.BooleanScalar || q.Expression.Scalar == nil || q.Expression.Scalar.Expression != source || q.Expression.Scalar.Context != spl.PredicateEval {
		t.Fatalf("computed match scalar changed: %#v", q)
	}
	for _, c := range q.Conditions {
		if c.Operator == "matches" {
			t.Fatalf("computed regex fabricated typed predicate: %#v", c)
		}
	}
	if q.Dataflow == nil || len(q.Dataflow.Stages) != 1 || !strings.Contains(q.Dataflow.Stages[0].Source, source) {
		t.Fatalf("authored where source lost: %#v", q.Dataflow)
	}
}

func TestBalancedWhereORAndXOROwnership(t *testing.T) {
	q := spl.AnalyzeQuery(`| where (isnull(x) OR NOT match(x,"p"))`)
	if len(q.Errors) != 0 || q.ExpressionIncomplete || q.Expression == nil || q.Expression.Operator != spl.BooleanOr || len(q.Conditions) != 2 {
		t.Fatalf("OR grouping changed: %#v", q)
	}
	a, b := q.Conditions[0], q.Conditions[1]
	if a.Field != "x" || a.Operator != "isnull" || a.Negated || b.Field != "x" || b.Operator != "matches" || !b.Negated || b.RHS == nil || b.RHS.Kind != spl.OperandString || b.RHS.Source != `"p"` {
		t.Fatalf("typed OR operands changed: %#v", q.Conditions)
	}
	q = spl.AnalyzeQuery(`| where isnull(a) XOR isnull(b)`)
	if len(q.Errors) != 0 || q.ExpressionIncomplete || q.Expression == nil || q.Expression.Operator != spl.BooleanScalar || q.Expression.Scalar == nil || q.Expression.Scalar.Expression != `isnull(a) XOR isnull(b)` || len(q.Conditions) != 0 {
		t.Fatalf("XOR scalar changed: %#v", q)
	}
}

func TestBalancedMalformedIncomplete(t *testing.T) {
	for _, query := range []string{`| eval alias=f((a=))`, `| where match(a,"x" .) OR`, `| eval alias=f(,a)`, `| eval alias=f(a,)`, `| eval alias=f(a,,b)`, `| eval alias=f(a+1))`, `| eval alias=f((a=)), other=7 | where other=7`, `| eval alias=f(g(a+),b)`} {
		if !t.Run(query, func(t *testing.T) {
			q := spl.AnalyzeQuery(query)
			if len(q.Errors) == 0 && len(q.Warnings) == 0 && !q.ExpressionIncomplete {
				t.Fatalf("malformed input certified complete: %#v", q)
			}
		}) {
			return
		}
	}
}

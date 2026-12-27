package spl_test

import (
	"strings"
	"testing"

	spl "github.com/craftedsignal/spl-parser"
)

func TestStandaloneFunctionAuthoredSource(t *testing.T) {
	for _, expr := range []string{`f(a)`, `eval(a)`, `in(a,1)`, `match(a,"v")`, `like(a,"v%")`, `cidrmatch("10.0.0.0/8",a)`, `isnotnull(a)`, `isnull(a)`, `f()`, `eval()`, `f(g(a,1,"x,()"),2,"q")`, `f(a b)`, `f(a) garbage`} {
		if !t.Run(expr, func(t *testing.T) {
			q := spl.AnalyzeQuery(`search index=main | eval alias=` + expr + ` | where alias="ok"`)
			if len(q.Errors) != 0 || q.Dataflow == nil || !q.Dataflow.Complete || len(q.Dataflow.Bindings) != 1 {
				t.Fatalf("authored valid query failed: errors=%q flow=%#v", q.Errors, q.Dataflow)
			}
			b := q.Dataflow.Bindings[0]
			if b.Field != "alias" || b.Expression != expr {
				t.Fatalf("authored binding: %#v", b)
			}
			if len(q.Dataflow.Stages) != 3 || q.Dataflow.Stages[0].Command != "search" || q.Dataflow.Stages[1].Command != "eval" || q.Dataflow.Stages[2].Command != "where" || !strings.Contains(q.Dataflow.Stages[1].Source, `eval alias=`+expr) {
				t.Fatalf("authored stages: %#v", q.Dataflow.Stages)
			}
			found := false
			for _, c := range q.Conditions {
				if c.Field == "a" {
					t.Fatalf("eval arg leaked: %#v", c)
				}
				if c.Field == "alias" {
					found = true
					if c.FieldBinding == nil || c.FieldBinding.BindingID != b.ID {
						t.Fatalf("filter binding: %#v", c)
					}
				}
			}
			if !found {
				t.Fatal("where alias condition absent")
			}
		}) {
			return
		}
	}
}

func TestStandaloneFunctionValidBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, query, expr string
		child             bool
		wantBindings      int
	}{
		{"eof", `| eval alias=f(a)`, `f(a)`, false, 1},
		{"pipe", `| eval alias=f(a) | where alias="ok"`, `f(a)`, false, 1},
		{"comma", `| eval alias=f(a), other=g(b)`, `f(a)`, false, 2},
		{"rparen", `| eval alias=g(f(a))`, `g(f(a))`, false, 1},
		{"rbracket", `index=outer | append [ search index=inner | eval alias=f(a) ]`, `f(a)`, true, 1},
	} {
		if !t.Run(tc.name, func(t *testing.T) {
			q := spl.AnalyzeQuery(tc.query)
			if len(q.Errors) != 0 {
				t.Fatalf("valid boundary errors: %q", q.Errors)
			}
			owner := q
			if tc.child {
				if len(q.Joins) != 1 || q.Joins[0].Subquery == nil {
					t.Fatalf("child missing: %#v", q.Joins)
				}
				owner = q.Joins[0].Subquery
				for _, c := range q.Conditions {
					if c.Field == "a" {
						t.Fatalf("child arg leaked: %#v", c)
					}
				}
			}
			if owner.Dataflow == nil || len(owner.Dataflow.Bindings) != tc.wantBindings || owner.Dataflow.Bindings[0].Field != "alias" || owner.Dataflow.Bindings[0].Expression != tc.expr {
				t.Fatalf("boundary owner: %#v", owner.Dataflow)
			}
		}) {
			return
		}
	}
}

func TestStandaloneFunctionMalformedBoundaries(t *testing.T) {
	for _, expr := range []string{`in()`, `in(a)`, `match()`, `like()`, `cidrmatch()`, `isnotnull()`, `isnull()`, `f(`, `f(a`, `f(,a)`, `f(a,,b)`, `f(a,`, `f())`, `f(a),`, `f(a))`, `f(a)]`, `f(a)| | where z=1`} {
		if !t.Run(expr, func(t *testing.T) {
			q := spl.AnalyzeQuery(`| eval alias=` + expr)
			incomplete := q.ExpressionIncomplete || (q.Dataflow != nil && !q.Dataflow.Complete)
			if len(q.Errors) == 0 && !incomplete {
				t.Fatalf("malformed expression accepted complete: errors=%q incomplete=%v flow=%#v", q.Errors, q.ExpressionIncomplete, q.Dataflow)
			}
		}) {
			return
		}
	}
}

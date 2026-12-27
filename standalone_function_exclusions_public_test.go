package spl_test

import (
	"testing"

	spl "github.com/craftedsignal/spl-parser"
)

// These authored expressions are outside the proposed tiny-call subset.
func TestStandaloneFunctionSuffixAuthoredSource(t *testing.T) {
	for _, expr := range []string{`f(a)+1`, `f(a)=1`, `f(a) IN (1,2)`, `f(a) LIKE "x%"`, `f(a) AND g(b)`, `f(a) g(b)`, `f()+(a=b)`, `f(a.b)`} {
		if !t.Run(expr, func(t *testing.T) {
			q := spl.AnalyzeQuery(`search index=main | eval alias=` + expr + ` | where alias="ok"`)
			if len(q.Errors) != 0 || q.Dataflow == nil || len(q.Dataflow.Bindings) != 1 {
				t.Fatalf("authored expression unavailable: errors=%q flow=%#v", q.Errors, q.Dataflow)
			}
			b := q.Dataflow.Bindings[0]
			if b.Field != "alias" || b.Expression != expr {
				t.Fatalf("source changed: %#v", b)
			}
			var found bool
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

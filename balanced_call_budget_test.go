package spl

import (
	"context"
	"strings"
	"testing"
)

func TestBalancedComplexRepeatedBudgets(t *testing.T) {
	query := `search index=main | eval a=f(g(x+1),h("a" . lower(y)),(z=1)), b=f(g(x+1),h("a" . lower(y)),(z=1)), c=f(g(x+1),h("a" . lower(y)),(z=1)) | where a="ok"`
	limits := defaultParseLimits()
	limits.maxWork = 64
	q := extractConditionsContext(context.Background(), query, limits)
	if q == nil || len(q.Errors) == 0 || !strings.Contains(strings.Join(q.Errors, " "), "work") || len(q.Conditions) != 0 {
		t.Fatalf("complex work failure was not atomic: %#v", q)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	q = ExtractConditionsContext(ctx, query)
	if len(q.Errors) == 0 || !strings.Contains(strings.Join(q.Errors, " "), "context canceled") || len(q.Conditions) != 0 {
		t.Fatalf("complex cancellation was not atomic: %#v", q)
	}
	semantic := AnalyzeQuery(query)
	if len(semantic.Errors) != 0 || semantic.Dataflow == nil || len(semantic.Dataflow.Bindings) != 3 {
		t.Fatalf("complex repeated authored bindings unavailable: %#v", semantic)
	}
	for _, b := range semantic.Dataflow.Bindings {
		if b.Expression != `f(g(x+1),h("a" . lower(y)),(z=1))` {
			t.Fatalf("complex source lost: %#v", b)
		}
	}
}

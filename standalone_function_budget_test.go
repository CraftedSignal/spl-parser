package spl

import (
	"context"
	"strings"
	"testing"
)

func TestStandaloneFunctionSharedBudgets(t *testing.T) {
	query := `search index=main | eval alias=f(g(a)) | where alias="ok"`
	for _, tc := range []struct {
		name, want string
		configure  func(*parseLimits)
	}{
		{"input", "input", func(l *parseLimits) { l.maxInputBytes = 4 }},
		{"tokens", "token", func(l *parseLimits) { l.maxTokens = 2 }},
		{"nesting", "nesting", func(l *parseLimits) { l.maxNestingDepth = 1 }},
		{"work", "work", func(l *parseLimits) { l.maxWork = 1 }},
		{"output", "output", func(l *parseLimits) { l.maxOutputItems = 1 }},
	} {
		if !t.Run(tc.name, func(t *testing.T) {
			limits := defaultParseLimits()
			tc.configure(&limits)
			q := extractConditionsContext(context.Background(), query, limits)
			if q == nil || len(q.Errors) == 0 || !strings.Contains(strings.Join(q.Errors, " "), tc.want) || len(q.Conditions) != 0 {
				t.Fatalf("budget failure not atomic: %#v", q)
			}
		}) {
			return
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	q := ExtractConditionsContext(ctx, query)
	if len(q.Errors) == 0 || !strings.Contains(strings.Join(q.Errors, " "), "context canceled") || len(q.Conditions) != 0 {
		t.Fatalf("cancellation not atomic: %#v", q)
	}
}

func TestStandaloneFunctionRepeatedNestedBindings(t *testing.T) {
	query := `search index=main | eval a=f(g(h(x))), b=f(g(h(x))), c=f(g(h(x))), d=f(g(h(x)))`
	q := AnalyzeQuery(query)
	if len(q.Errors) != 0 || q.Dataflow == nil || len(q.Dataflow.Bindings) != 4 {
		t.Fatalf("nested bindings unavailable: %#v", q)
	}
	for i, b := range q.Dataflow.Bindings {
		if b.Field != string(rune('a'+i)) || b.Expression != `f(g(h(x)))` {
			t.Fatalf("binding %d: %#v", i, b)
		}
	}
}

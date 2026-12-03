package spl

import (
	"context"
	"strings"
	"testing"
)

func TestMalformedNOTRecoveryAcrossAPIs(t *testing.T) {
	for _, query := range []string{`search NOT (`, `search NOT ()`, `search status=200 OR NOT (`, `search status=200 OR NOT ()`, `search NOT OR`, `search NOT AND`, `search status=200 OR NOT OR`, `search status=200 OR NOT AND`, `search status=200 OR NOT`, `search status=200 NOT`, `index=main | search NOT`, `search NOT`, `search status=200 OR NOT NOT NOT`, `search status=200 OR (NOT NOT)`, `index=main | where status=200 OR NOT`, `index=main | where NOT NOT`} {
		t.Run(query, func(t *testing.T) {
			a, b := ExtractConditions(query), AnalyzeQuery(query)
			c, d := ExtractConditionsContext(context.Background(), query), AnalyzeQueryContext(context.Background(), query)
			for _, r := range []struct {
				errors     []string
				incomplete bool
				expression bool
				conditions []Condition
			}{{a.Errors, a.ExpressionIncomplete, a.Expression != nil, a.Conditions}, {b.Errors, b.ExpressionIncomplete, b.Expression != nil, b.Conditions}, {c.Errors, c.ExpressionIncomplete, c.Expression != nil, c.Conditions}, {d.Errors, d.ExpressionIncomplete, d.Expression != nil, d.Conditions}} {
				if strings.Contains(strings.Join(r.errors, " "), "panic") {
					t.Errorf("parser panic: %v", r.errors)
				}
				if !r.incomplete || r.expression {
					t.Errorf("fabricated complete expression: incomplete=%v expression=%+v", r.incomplete, r.expression)
				}
				if strings.Contains(query, "status=200") && !hasCondition(r.conditions, "status", "=", "200") {
					t.Errorf("lost sibling: %+v", r.conditions)
				}
			}
		})
	}
}

func TestMalformedNOTSubsearchRecovery(t *testing.T) {
	for _, query := range []string{`status=ok | join host [search host=x OR NOT (]`, `status=ok | join host [search host=x OR NOT ()]`, `status=ok | join host [search NOT OR]`, `status=ok | join host [search NOT AND]`, `status=ok | join host [search host=x OR NOT]`, `status=ok | join host [search NOT NOT]`, `status=ok | join host [search host=x | where NOT]`} {
		for _, r := range []*ParseResult{ExtractConditions(query), ExtractConditionsContext(context.Background(), query)} {
			if len(r.Subsearches) != 1 {
				t.Fatalf("missing child: %+v", r)
			}
			c := r.Subsearches[0]
			if !c.ExpressionIncomplete || c.Expression != nil || !hasCondition(r.Conditions, "status", "=", "ok") || strings.Contains(strings.Join(r.Errors, " "), "panic") {
				t.Errorf("invalid recovered child/parent: %+v", r)
			}
			if strings.Contains(query, "host=x") && !hasCondition(c.Conditions, "host", "=", "x") {
				t.Errorf("lost child sibling: %+v", c)
			}
		}
		for _, r := range []*SemanticQuery{AnalyzeQuery(query), AnalyzeQueryContext(context.Background(), query)} {
			if len(r.Subsearches) != 1 {
				t.Fatalf("missing semantic child: %+v", r)
			}
			c := r.Subsearches[0]
			if !c.ExpressionIncomplete || c.Expression != nil || !hasCondition(r.Conditions, "status", "=", "ok") || strings.Contains(strings.Join(r.Errors, " "), "panic") {
				t.Errorf("invalid semantic recovery: %+v", r)
			}
		}
	}
}

func TestNOTWildcardRecoveryMatrix(t *testing.T) {
	for _, prefix := range []string{"", "NOT ", "NOT NOT ", "NOT NOT NOT "} {
		for _, value := range []string{"", "*", "foo*bar", "*foo*", "(", "="} {
			query := "search status=200 OR " + prefix + "field=" + value + " NOT"
			for _, r := range []*ParseResult{ExtractConditions(query), ExtractConditionsContext(context.Background(), query)} {
				if strings.Contains(strings.Join(r.Errors, " "), "panic") || !r.ExpressionIncomplete || r.Expression != nil || !hasCondition(r.Conditions, "status", "=", "200") {
					t.Errorf("%q: %+v", query, r)
				}
			}
		}
	}
	for n := 0; n < 4; n++ {
		query := "search " + strings.Repeat("NOT ", n) + "field=foo*bar"
		r := AnalyzeQuery(query)
		if len(r.Errors) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 1 || r.Conditions[0].Negated != (n%2 == 1) || r.Conditions[0].Value != "foo*bar" {
			t.Errorf("valid negation changed %q: %+v", query, r)
		}
	}
}

func TestMalformedNOTResourceLimits(t *testing.T) {
	query := "search status=200 OR " + strings.Repeat("NOT ", 32)
	limits := defaultParseLimits()
	limits.maxWork = 1
	r := extractConditionsContext(context.Background(), query, limits)
	if len(r.Errors) == 0 || len(r.Conditions) != 0 {
		t.Errorf("work limit ignored: %+v", r)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, r := range []*ParseResult{ExtractConditionsContext(ctx, query)} {
		if len(r.Errors) == 0 || !strings.Contains(r.Errors[0], "context canceled") || len(r.Conditions) != 0 {
			t.Errorf("cancel ignored: %+v", r)
		}
	}
	s := AnalyzeQueryContext(ctx, query)
	if len(s.Errors) == 0 || !strings.Contains(s.Errors[0], "context canceled") || len(s.Conditions) != 0 {
		t.Errorf("semantic cancel ignored: %+v", s)
	}
}

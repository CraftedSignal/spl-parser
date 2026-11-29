package spl

import (
	"context"
	"strings"
	"testing"
)

// Classic SPL eval's arithmetic operators accept numeric literals and fields.
// https://help.splunk.com/en/splunk-enterprise/spl-search-reference/10.6/search-commands/eval
func TestStrictEvalArithmeticPreservesWholeComparison(t *testing.T) {
	for _, expression := range []string{
		`x=a-b*2`, `x=a - b*2`, `x=2*-1`, `x=a*b-2`, `x=2*b`, `x=(b-c)*2`,
		`x=a/b-2`, `x=a%b-2`, `x=a-(b*2)`, `x=a-b*-2`, `x=a--b*2`,
		`a-b*2>x`, `a*b-2>x`, `a*b>x-c`, `a*b>x*c`, `a*b>x`,
		`x=pow(b*2,2)-c`, `x=abs(-b)*2-c`, `x=items[0].value*2-c`,
		`x='field-name'*2-c`, `x=event.value*2-c`, `x=a . strlen("a*b")`, `x=from*2-c`, `x=a-from*2`,
	} {
		t.Run(expression, func(t *testing.T) {
			query := "| where " + expression
			for name, r := range map[string]*ParseResult{"extract": ExtractConditions(query), "extract-context": ExtractConditionsContext(context.Background(), query)} {
				if len(r.Errors) > 0 || r.ExpressionIncomplete || len(r.Conditions) != 0 || r.Expression == nil || r.Expression.Operator != BooleanScalar || r.Expression.Scalar == nil || r.Expression.Scalar.Expression != expression {
					t.Errorf("%s partial arithmetic: %+v", name, r)
				}
			}
			for name, r := range map[string]*SemanticQuery{"analyze": AnalyzeQuery(query), "analyze-context": AnalyzeQueryContext(context.Background(), query)} {
				if len(r.Errors) > 0 || r.ExpressionIncomplete || len(r.Conditions) != 0 || r.Expression == nil || r.Expression.Operator != BooleanScalar || r.Expression.Scalar == nil || r.Expression.Scalar.Expression != expression {
					t.Errorf("%s partial arithmetic: %+v", name, r)
				}
			}
		})
	}
}

func TestStrictArithmeticCannotCertifyWildcardRemainders(t *testing.T) {
	for _, query := range []string{`| where x=a-access*`, `| where x=a-foo*.bar`, `| where x=a-2*`, `| where x=*`, `| where x=foo*`} {
		r := ExtractConditions(query)
		if !r.ExpressionIncomplete || r.Expression != nil || len(r.Warnings) == 0 {
			t.Fatalf("unsupported wildcard certified for %q: %+v", query, r)
		}
		s := AnalyzeQuery(query)
		if !s.ExpressionIncomplete || s.Expression != nil || len(s.Warnings) == 0 {
			t.Fatalf("unsupported semantic wildcard certified for %q: %+v", query, s)
		}
	}
}

func TestStrictArithmeticPreservesBooleanScope(t *testing.T) {
	const query = `search index=main | where NOT (x=a-b*2) OR status=200`
	r := ExtractConditions(query)
	if len(r.Errors) > 0 || r.ExpressionIncomplete || len(r.Conditions) != 2 || !reviewScalar(r.Expression, `x=a-b*2`, true) {
		t.Fatalf("Boolean arithmetic: %+v", r)
	}
	var visit func(*ConditionExpression)
	visit = func(e *ConditionExpression) {
		if e == nil {
			return
		}
		if e.Scalar != nil && (e.Scalar.StageID == "" || e.Scalar.InputScopeID == "" || e.Scalar.Context != PredicateEval) {
			t.Errorf("missing provenance: %+v", e.Scalar)
		}
		for _, c := range e.Children {
			visit(c)
		}
	}
	visit(r.Expression)
	const nested = `search index=outer | append [search index=inner | where x=a-b*2] | where outer="after"`
	r = ExtractConditions(nested)
	if len(r.Errors) > 0 || len(r.Conditions) != 2 || len(r.Joins) != 1 || r.Joins[0].Subsearch == nil {
		t.Fatalf("nested arithmetic ownership: %+v", r)
	}
	child := r.Joins[0].Subsearch
	if child.ExpressionIncomplete || len(child.Conditions) != 1 || !reviewScalar(child.Expression, `x=a-b*2`, false) {
		t.Fatalf("child arithmetic lost: %+v", child)
	}
}

func TestStrictArithmeticUnresolvedOperandsAndLimits(t *testing.T) {
	for _, query := range []string{"| where x=a-`macro`*2", `| where x=a-[search y=1]*2`, `| where x=2*`, `| where x=a-`} {
		r := ExtractConditions(query)
		if !r.ExpressionIncomplete || r.Expression != nil {
			t.Fatalf("unresolved arithmetic certified for %q: %+v", query, r)
		}
	}
	const query = `| where x=a-b*2`
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for name, errs := range map[string][]string{"extract": ExtractConditionsContext(ctx, query).Errors, "analyze": AnalyzeQueryContext(ctx, query).Errors} {
		if !strings.Contains(strings.Join(errs, " "), "context canceled") {
			t.Errorf("%s missed cancellation: %v", name, errs)
		}
	}
	limits := defaultParseLimits()
	limits.maxWork = 1
	r := extractConditionsContext(context.Background(), query, limits)
	if len(r.Conditions) != 0 || r.Expression != nil || !strings.Contains(strings.Join(r.Errors, " "), "work budget") {
		t.Fatalf("work limit emitted partial arithmetic: %+v", r)
	}
}

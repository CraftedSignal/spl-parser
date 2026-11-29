package spl

import (
	"context"
	"strings"
	"testing"
)

// Splunk documents infix LIKE as the same pattern operation as like(str,pattern):
// https://help.splunk.com/en/splunk-enterprise/spl-search-reference/9.1/evaluation-functions/comparison-and-conditional-functions
func TestWhereInfixLikePublicAPIs(t *testing.T) {
	query := `| where 'user-id' LIKE "a_b%*?"`
	for _, r := range []*ParseResult{ExtractConditions(query), ExtractConditionsContext(context.Background(), query)} {
		if len(r.Errors) != 0 || len(r.Warnings) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 1 {
			t.Fatalf("infix LIKE became separate predicates: %#v", r)
		}
		assertInfixLikeCondition(t, r.Conditions[0])
	}
	for _, r := range []*SemanticQuery{AnalyzeQuery(query), AnalyzeQueryContext(context.Background(), query)} {
		if len(r.Errors) != 0 || len(r.Warnings) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 1 || r.Expression == nil || r.Expression.Operator != BooleanCondition {
			t.Fatalf("semantic LIKE predicate lost: %#v", r)
		}
		assertInfixLikeCondition(t, r.Conditions[0])
	}
}

func assertInfixLikeCondition(t *testing.T, c Condition) {
	t.Helper()
	if c.Field != "user-id" || c.Operator != "like" || c.Context != PredicateEval || c.LHS == nil || c.LHS.Kind != OperandField || c.LHS.Source != `'user-id'` || c.RHS == nil || c.RHS.Kind != OperandString || c.RHS.Source != `"a_b%*?"` || c.RHS.Value != "a_b%*?" {
		t.Fatalf("LIKE operand roles/pattern lost: %#v", c)
	}
}

func TestWhereInfixLikeGroupingAndNegation(t *testing.T) {
	query := `| where NOT ('user-id' lIkE "a_b%*?" OR match(other,"bad")) AND isnotnull(host)`
	r := AnalyzeQuery(query)
	if len(r.Errors) != 0 || len(r.Warnings) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 3 || r.Expression == nil || r.Expression.Operator != BooleanAnd {
		t.Fatalf("LIKE grouping: %#v", r)
	}
	assertInfixLikeCondition(t, r.Conditions[0])
	if !r.Conditions[0].Negated || !r.Conditions[1].Negated || r.Conditions[2].Negated {
		t.Fatalf("LIKE negation scope: %#v", r.Conditions)
	}
	if len(r.Expression.Children) != 3 {
		t.Fatalf("De Morgan conjunction lost: %#v", r.Expression)
	}
}

func TestWhereInfixLikeKeepsUnsupportedOperandsWhole(t *testing.T) {
	for _, atom := range []string{`"a" LIKE "a%"`, `x LIKE pattern`, `x LIKE 'pattern'`, `lower(x) LIKE "a%"`, `(x+1)LIKE"a%"`, `x LIKE lower(pattern)`, `x LIKE "a"."%"`, `x*2 LIKE "a%"`, `x.y LIKE "a%"`} {
		for _, parsed := range []*ParseResult{ExtractConditions(`| where NOT (` + atom + `)`), ExtractConditionsContext(context.Background(), `| where NOT (`+atom+`)`)} {
			if len(parsed.Errors)+len(parsed.Warnings) != 0 || parsed.ExpressionIncomplete || len(parsed.Conditions) != 0 || parsed.Expression == nil || parsed.Expression.Operator != BooleanScalar || parsed.Expression.Scalar == nil || parsed.Expression.Scalar.Expression != atom || !parsed.Expression.Scalar.Negated {
				t.Errorf("LIKE extraction split a non-direct operand: %q %#v", atom, parsed)
			}
		}
		r := AnalyzeQuery(`| where NOT (` + atom + `)`)
		if len(r.Errors) != 0 || len(r.Warnings) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 0 || r.Expression == nil || r.Expression.Operator != BooleanScalar || r.Expression.Scalar == nil || r.Expression.Scalar.Expression != atom || !r.Expression.Scalar.Negated {
			t.Errorf("LIKE atom split or operand roles fabricated: %q %#v", atom, r)
		}
	}
}

func TestWhereInfixLikeIncompleteOrAmbiguousInputIsDiagnosed(t *testing.T) {
	for _, query := range []string{`| where x LIKE`, `| where x LIKE AND y=1`, `| where x LIKE "a%" LIKE "b%"`, `| where x LIKE "unterminated`, `| where x LIKE "a%" OR`, `| where x.1 LIKE "a%"`} {
		for _, r := range []*ParseResult{ExtractConditions(query), ExtractConditionsContext(context.Background(), query)} {
			if len(r.Errors)+len(r.Warnings) == 0 || (len(r.Errors) == 0 && !r.ExpressionIncomplete) || r.Expression != nil {
				t.Errorf("malformed LIKE certified complete: %q %#v", query, r)
			}
		}
		for _, r := range []*SemanticQuery{AnalyzeQuery(query), AnalyzeQueryContext(context.Background(), query)} {
			if len(r.Errors)+len(r.Warnings) == 0 || (len(r.Errors) == 0 && !r.ExpressionIncomplete) || r.Expression != nil {
				t.Errorf("malformed semantic LIKE certified: %q %#v", query, r)
			}
		}
	}
}

func TestWhereInfixLikeMatchesFunctionOperandSemantics(t *testing.T) {
	for _, pattern := range []string{`""`, `"a_b%*?"`, `"a\\b\\\"c%"`, `"line\nnext%"`} {
		infix := AnalyzeQuery(`| where 'user-id' LIKE ` + pattern)
		call := AnalyzeQuery(`| where like('user-id',` + pattern + `)`)
		if len(infix.Errors)+len(infix.Warnings)+len(call.Errors)+len(call.Warnings) != 0 || len(infix.Conditions) != 1 || len(call.Conditions) != 1 {
			t.Fatalf("LIKE forms: %s infix=%#v call=%#v", pattern, infix, call)
		}
		a, b := infix.Conditions[0], call.Conditions[0]
		if a.Field != b.Field || a.Operator != b.Operator || a.Context != b.Context || a.Value != b.Value || a.RHS == nil || b.RHS == nil || a.RHS.Kind != b.RHS.Kind || a.RHS.Value != b.RHS.Value || a.RHS.Source != pattern {
			t.Errorf("LIKE pattern differs from function: %s %#v %#v", pattern, a, b)
		}
	}
}

func TestWhereInfixLikeRetainsComputedAndStageMetadata(t *testing.T) {
	r := AnalyzeQuery(`search index=main | eval alias=original | where alias LIKE "a%"`)
	if len(r.Errors)+len(r.Warnings) != 0 || len(r.Conditions) != 2 {
		t.Fatalf("computed LIKE: %#v", r)
	}
	c := r.Conditions[1]
	if c.Field != "alias" || !c.IsComputed || c.SourceField != "original" || c.PipeStage != 2 || c.StageID == "" || c.InputScopeID == "" || c.FieldBinding == nil || c.LHS == nil || c.LHS.FieldBinding == nil {
		t.Fatalf("LIKE lost dataflow metadata: %#v", c)
	}
}

func TestWhereInfixLikeLimitsAndCancellation(t *testing.T) {
	query := `| where x LIKE "a%" AND y LIKE "b_"`
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if r := ExtractConditionsContext(ctx, query); len(r.Errors) != 1 || !strings.Contains(r.Errors[0], "context canceled") || len(r.Conditions) != 0 || r.Expression != nil || r.Dataflow != nil {
		t.Fatalf("canceled LIKE extraction: %#v", r)
	}
	if r := AnalyzeQueryContext(ctx, query); len(r.Errors) != 1 || !strings.Contains(r.Errors[0], "context canceled") || len(r.Conditions) != 0 || r.Expression != nil || r.Dataflow != nil {
		t.Fatalf("canceled LIKE analysis: %#v", r)
	}
	for _, kind := range []string{"token", "work", "output"} {
		limits := defaultParseLimits()
		switch kind {
		case "token":
			limits.maxTokens = 3
		case "work":
			limits.maxWork = 1
		case "output":
			limits.maxOutputItems = 1
		}
		r := extractConditionsContext(context.Background(), query, limits)
		if len(r.Errors) != 1 || !strings.Contains(r.Errors[0], kind) || len(r.Conditions) != 0 || r.Expression != nil || r.Dataflow != nil {
			t.Errorf("LIKE %s extraction budget: %#v", kind, r)
		}
		semantic := analyzeQueryContext(context.Background(), query, limits)
		if len(semantic.Errors) != 1 || !strings.Contains(semantic.Errors[0], kind) || len(semantic.Conditions) != 0 || semantic.Expression != nil || semantic.Dataflow != nil {
			t.Errorf("LIKE %s analysis budget: %#v", kind, semantic)
		}
	}
}

func TestWhereInfixLikeDoesNotChangeSearchContext(t *testing.T) {
	for _, query := range []string{`search LIKE="a_b%"`, `search x=a | search LIKE="a_b%"`} {
		r := AnalyzeQuery(query)
		if len(r.Errors)+len(r.Warnings) != 0 || r.ExpressionIncomplete || len(r.Conditions) == 0 {
			t.Errorf("search LIKE handling changed: %q %#v", query, r)
			continue
		}
		for _, c := range r.Conditions {
			if c.Context != PredicateSearch || c.Operator == "like" {
				t.Errorf("search token became eval LIKE: %q %#v", query, c)
			}
		}
	}
	// These unsupported search forms must retain their existing diagnostics,
	// rather than acquiring WHERE's infix semantics.
	for _, query := range []string{`search x LIKE "a%"`, `x LIKE "a%"`} {
		r := AnalyzeQuery(query)
		if !r.ExpressionIncomplete || len(r.Errors)+len(r.Warnings) == 0 || r.Expression != nil {
			t.Errorf("search acquired infix semantics: %q %#v", query, r)
		}
		for _, c := range r.Conditions {
			if c.Context != PredicateSearch || c.Operator == "like" {
				t.Errorf("search became eval LIKE: %q %#v", query, c)
			}
		}
	}
	for _, query := range []string{`| where LIKE="a_b%"`, `| where 'LIKE'="a_b%"`, `| where x=1 AND LIKE="a_b%"`} {
		r := AnalyzeQuery(query)
		if len(r.Errors)+len(r.Warnings) != 0 || r.ExpressionIncomplete || len(r.Conditions) == 0 {
			t.Errorf("LIKE field handling changed: %q %#v", query, r)
			continue
		}
		c := r.Conditions[len(r.Conditions)-1]
		if c.Field != "LIKE" || c.Operator != "=" || c.RHS == nil || c.RHS.Value != "a_b%" {
			t.Errorf("LIKE field changed roles: %q %#v", query, c)
		}
	}
}

func TestWhereInfixLikeMixedBooleanTree(t *testing.T) {
	r := AnalyzeQuery(`| where x LIKE "a%" OR (y LIKE "b_" AND NOT (z LIKE "c*?"))`)
	if len(r.Errors)+len(r.Warnings) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 3 || r.Expression == nil || r.Expression.Operator != BooleanOr || len(r.Expression.Children) != 2 {
		t.Fatalf("LIKE OR grouping: %#v", r)
	}
	right := r.Expression.Children[1]
	if right.Operator != BooleanAnd || len(right.Children) != 2 || !r.Conditions[2].Negated || r.Conditions[0].Negated || r.Conditions[1].Negated {
		t.Fatalf("LIKE AND/NOT grouping: %#v", r)
	}
}

func TestWhereInfixLikeUnresolvedOperandsAreIncomplete(t *testing.T) {
	for _, query := range []string{"| where x LIKE `pattern`", `| where x LIKE [ search y=a ]`, `| where x LIKE *`} {
		r := AnalyzeQuery(query)
		if !r.ExpressionIncomplete || len(r.Errors)+len(r.Warnings) == 0 || r.Expression != nil {
			t.Errorf("unresolved LIKE expression certified: %q %#v", query, r)
		}
	}
}

func TestWhereInfixLikeParenthesizedOperands(t *testing.T) {
	for _, query := range []string{`| where x LIKE ("a_b%")`, `| where (x) LIKE (("a_b%"))`, `| where NOT ((x) LIKE ("a_b%"))`} {
		for _, r := range []*ParseResult{ExtractConditions(query), ExtractConditionsContext(context.Background(), query)} {
			if len(r.Errors)+len(r.Warnings) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 1 || r.Conditions[0].Field != "x" || r.Conditions[0].Operator != "like" || r.Conditions[0].RHS == nil || r.Conditions[0].RHS.Kind != OperandString || r.Conditions[0].RHS.Value != "a_b%" || r.Conditions[0].Value != "a_b*" {
				t.Errorf("parentheses lost LIKE predicate: %q %#v", query, r)
			}
		}
		for _, r := range []*SemanticQuery{AnalyzeQuery(query), AnalyzeQueryContext(context.Background(), query)} {
			if len(r.Errors)+len(r.Warnings) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 1 || r.Expression == nil || r.Expression.Operator != BooleanCondition || r.Conditions[0].Negated != strings.Contains(query, "NOT") {
				t.Errorf("parenthesized semantic predicate lost: %q %#v", query, r)
			}
		}
	}
}

func TestWhereInfixLikeQuotedDottedFieldIsDirect(t *testing.T) {
	r := AnalyzeQuery(`| where ('x.y') LIKE ("a_b%")`)
	if len(r.Errors)+len(r.Warnings) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 1 {
		t.Fatalf("quoted dotted field lost: %#v", r)
	}
	c := r.Conditions[0]
	if c.Field != "x.y" || c.Operator != "like" || c.LHS == nil || c.LHS.Source != `('x.y')` || c.RHS == nil || c.RHS.Source != `("a_b%")` || c.RHS.Value != "a_b%" || c.Value != "a_b*" {
		t.Fatalf("parenthesized authored sources lost: %#v", c)
	}
}

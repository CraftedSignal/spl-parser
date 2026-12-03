package spl

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

type booleanAPIResult struct {
	errors     []string
	incomplete bool
	conditions []Condition
	expression *booleanTestExpression
}

type booleanTestExpression struct {
	operator  BooleanOperator
	condition *Condition
	children  []*booleanTestExpression
}

func booleanAPIs(query string) map[string]booleanAPIResult {
	parsed := ExtractConditions(query)
	parsedWithContext := ExtractConditionsContext(context.Background(), query)
	semantic := AnalyzeQuery(query)
	semanticWithContext := AnalyzeQueryContext(context.Background(), query)
	var semanticExpression func(*SemanticExpression) *booleanTestExpression
	semanticExpression = func(expr *SemanticExpression) *booleanTestExpression {
		if expr == nil {
			return nil
		}
		copy := &booleanTestExpression{operator: expr.Operator, condition: expr.Condition}
		for _, child := range expr.Children {
			copy.children = append(copy.children, semanticExpression(child))
		}
		return copy
	}
	parsedExpression := func(result *ParseResult) *booleanTestExpression {
		var convert func(*ConditionExpression) *booleanTestExpression
		convert = func(expr *ConditionExpression) *booleanTestExpression {
			if expr == nil {
				return nil
			}
			copy := &booleanTestExpression{operator: expr.Operator}
			if expr.Operator == BooleanCondition && expr.ConditionIndex >= 0 && expr.ConditionIndex < len(result.Conditions) {
				condition := result.Conditions[expr.ConditionIndex]
				copy.condition = &condition
			}
			for _, child := range expr.Children {
				copy.children = append(copy.children, convert(child))
			}
			return copy
		}
		return convert(result.Expression)
	}
	return map[string]booleanAPIResult{
		"extract":         {parsed.Errors, parsed.ExpressionIncomplete, parsed.Conditions, parsedExpression(parsed)},
		"extract_context": {parsedWithContext.Errors, parsedWithContext.ExpressionIncomplete, parsedWithContext.Conditions, parsedExpression(parsedWithContext)},
		"analyze":         {semantic.Errors, semantic.ExpressionIncomplete, semantic.Conditions, semanticExpression(semantic.Expression)},
		"analyze_context": {semanticWithContext.Errors, semanticWithContext.ExpressionIncomplete, semanticWithContext.Conditions, semanticExpression(semanticWithContext.Expression)},
	}
}

func describeBooleanTestExpression(expr *booleanTestExpression) string {
	if expr == nil {
		return "<nil>"
	}
	if expr.condition != nil {
		return fmt.Sprintf("%s(%s:%s)", expr.operator, expr.condition.Field, expr.condition.Value)
	}
	children := make([]string, 0, len(expr.children))
	for _, child := range expr.children {
		children = append(children, describeBooleanTestExpression(child))
	}
	return fmt.Sprintf("%s(%s)", expr.operator, strings.Join(children, ", "))
}

func assertCompleteBooleanResult(t *testing.T, query string, want []ExpectedCondition, operator BooleanOperator) {
	t.Helper()
	for api, result := range booleanAPIs(query) {
		if len(result.errors) != 0 || result.incomplete || len(result.conditions) != len(want) || len(want) > 1 && result.expression == nil {
			t.Errorf("%s %q: errors=%q incomplete=%v expression=%+v conditions=%+v", api, query, result.errors, result.incomplete, result.expression, result.conditions)
			continue
		}
		for i, expected := range want {
			got := result.conditions[i]
			if got.Field != expected.Field || got.Operator != expected.Operator || got.Value != expected.Value || got.Negated {
				t.Errorf("%s %q condition %d = %+v, want %+v without negation", api, query, i, got, expected)
			}
		}
		if len(want) > 1 && (result.expression == nil || result.expression.operator != operator) {
			t.Errorf("%s %q expression = %s, want root operator %q", api, query, describeBooleanTestExpression(result.expression), operator)
		}
	}
}

func TestLowercaseAndMixedCaseBooleanWordsRemainSearchTerms(t *testing.T) {
	cases := []struct {
		query string
		want  []ExpectedCondition
	}{
		{`search index=x and host=y`, []ExpectedCondition{{"index", "=", "x"}, {"_raw", "contains", "and"}, {"host", "=", "y"}}},
		{`search index=x or host=y`, []ExpectedCondition{{"index", "=", "x"}, {"_raw", "contains", "or"}, {"host", "=", "y"}}},
		{`search index=x not host=y`, []ExpectedCondition{{"index", "=", "x"}, {"_raw", "contains", "not"}, {"host", "=", "y"}}},
		{`search status=xor`, []ExpectedCondition{{"status", "=", "xor"}}},
		{`search status=XoR`, []ExpectedCondition{{"status", "=", "XoR"}}},
		{`search status="XOR"`, []ExpectedCondition{{"status", "=", "XOR"}}},
		{`search index=x AnD host=y`, []ExpectedCondition{{"index", "=", "x"}, {"_raw", "contains", "AnD"}, {"host", "=", "y"}}},
		{`search index=x Or host=y`, []ExpectedCondition{{"index", "=", "x"}, {"_raw", "contains", "Or"}, {"host", "=", "y"}}},
		{`search index=x nOt host=y`, []ExpectedCondition{{"index", "=", "x"}, {"_raw", "contains", "nOt"}, {"host", "=", "y"}}},
		{`search and`, []ExpectedCondition{{"_raw", "contains", "and"}}},
		{`search Or`, []ExpectedCondition{{"_raw", "contains", "Or"}}},
		{`search status=and`, []ExpectedCondition{{"status", "=", "and"}}},
		{`search status=oR`, []ExpectedCondition{{"status", "=", "oR"}}},
		{`search status="and"`, []ExpectedCondition{{"status", "=", "and"}}},
		{`search "and"`, []ExpectedCondition{{"_raw", "contains", "and"}}},
	}
	for _, tc := range cases {
		assertCompleteBooleanResult(t, tc.query, tc.want, BooleanAnd)
	}
}

func TestBooleanWordsInsideMacrosRemainOpaque(t *testing.T) {
	query := "search index=x `my_macro(and OR not xor XOR XoR)`"
	for api, result := range booleanAPIs(query) {
		if !result.incomplete {
			t.Errorf("%s %q should preserve the macro as opaque/incomplete, got %+v", api, query, result)
		}
		for _, condition := range result.conditions {
			if condition.Value == "and" || condition.Value == "OR" || condition.Value == "not" || condition.Value == "xor" || condition.Value == "XOR" || condition.Value == "XoR" {
				t.Errorf("%s %q interpreted macro contents as search terms: %+v", api, query, condition)
			}
		}
	}
}

func TestLowercaseBooleanWordsDoNotBecomeWhereOperators(t *testing.T) {
	for _, query := range []string{
		`| where a=1 and b=2`,
		`| where a=1 or b=2`,
		`| where not a=1`,
		`| where a=1 nOt b=2`,
	} {
		for api, result := range booleanAPIs(query) {
			if len(result.errors) == 0 && !result.incomplete || result.expression != nil {
				t.Errorf("%s %q silently recognized lowercase operator: errors=%q incomplete=%v expression=%+v", api, query, result.errors, result.incomplete, result.expression)
			}
		}
	}
}

func TestUppercaseBooleanOperatorsRemainOperators(t *testing.T) {
	for _, tc := range []struct {
		query    string
		operator BooleanOperator
		negated  bool
	}{
		{`search index=x AND host=y`, BooleanAnd, false},
		{`search index=x OR host=y`, BooleanOr, false},
		{`search index=x NOT host=y`, BooleanAnd, true},
		{`| where a=1 AND b=2`, BooleanAnd, false},
		{`| where a=1 OR b=2`, BooleanOr, false},
	} {
		want := []ExpectedCondition{{"index", "=", "x"}, {"host", "=", "y"}}
		if strings.HasPrefix(tc.query, "| where") {
			want = []ExpectedCondition{{"a", "=", "1"}, {"b", "=", "2"}}
		}
		for api, result := range booleanAPIs(tc.query) {
			if len(result.errors) != 0 || result.incomplete || result.expression == nil || result.expression.operator != tc.operator || len(result.conditions) != len(want) {
				t.Errorf("%s %q: errors=%q incomplete=%v expression=%+v conditions=%+v", api, tc.query, result.errors, result.incomplete, result.expression, result.conditions)
				continue
			}
			for i, expected := range want {
				got := result.conditions[i]
				if got.Field != expected.Field || got.Operator != expected.Operator || got.Value != expected.Value || got.Negated != (tc.negated && i == 1) {
					t.Errorf("%s %q condition %d = %+v, want %+v", api, tc.query, i, got, expected)
				}
			}
		}
	}
}

func TestLowercaseAndUppercaseBooleanPrecedence(t *testing.T) {
	query := `search index=x or host=y OR source=z`
	want := []ExpectedCondition{{"index", "=", "x"}, {"_raw", "contains", "or"}, {"host", "=", "y"}, {"source", "=", "z"}}
	for api, result := range booleanAPIs(query) {
		if len(result.errors) != 0 || result.incomplete || len(result.conditions) != len(want) || result.expression == nil || result.expression.operator != BooleanAnd || len(result.expression.children) != 3 {
			t.Errorf("%s %q: unexpected expression/conditions: %s", api, query, describeBooleanTestExpression(result.expression))
			continue
		}
		first, second, third := result.expression.children[0], result.expression.children[1], result.expression.children[2]
		if first.condition == nil || first.condition.Field != "index" || second.condition == nil || second.condition.Field != "_raw" || second.condition.Value != "or" || third.operator != BooleanOr || len(third.children) != 2 || third.children[0].condition == nil || third.children[0].condition.Field != "host" || third.children[1].condition == nil || third.children[1].condition.Field != "source" {
			t.Errorf("%s %q has wrong grouping: %s", api, query, describeBooleanTestExpression(result.expression))
			continue
		}
	}
}

func TestLowercaseXORIsASearchTermButUppercaseXORIsNotASearchOperator(t *testing.T) {
	for _, query := range []string{`search error xor failed`, `search error XoR failed`} {
		word := "xor"
		if strings.Contains(query, "XoR") {
			word = "XoR"
		}
		want := []ExpectedCondition{{"_raw", "contains", "error"}, {"_raw", "contains", word}, {"_raw", "contains", "failed"}}
		assertCompleteBooleanResult(t, query, want, BooleanAnd)
	}

	query := `search error XOR failed`
	for api, result := range booleanAPIs(query) {
		if len(result.errors) == 0 && !result.incomplete {
			t.Errorf("%s %q accepted unsupported search XOR: %+v", api, query, result)
		}
	}
	assertCompleteBooleanResult(t, `search error "XOR" failed`, []ExpectedCondition{{"_raw", "contains", "error"}, {"_raw", "contains", "XOR"}, {"_raw", "contains", "failed"}}, BooleanAnd)
}

func TestXORCaseIsContextSensitive(t *testing.T) {
	const validEval = `| eval z=if(a XOR b, 1, 0) | where z=1`
	assertCompleteBooleanResult(t, validEval, []ExpectedCondition{{"z", "=", "1"}}, BooleanCondition)

	for _, query := range []string{
		`| eval z=if(a xor b, 1, 0) | where z=1`,
		`| eval z=if(a XoR b, 1, 0) | where z=1`,
	} {
		for api, result := range booleanAPIs(query) {
			if len(result.errors) == 0 && !result.incomplete {
				t.Errorf("%s %q accepted non-uppercase eval XOR: %+v", api, query, result)
			}
		}
	}

	for _, query := range []string{`| where a=1 xor b=2`, `| where a=1 XoR b=2`} {
		for api, result := range booleanAPIs(query) {
			if len(result.errors) == 0 && !result.incomplete || result.expression != nil {
				t.Errorf("%s %q did not fail closed for non-uppercase where XOR: errors=%q incomplete=%v expression=%+v", api, query, result.errors, result.incomplete, result.expression)
			}
		}
	}
}

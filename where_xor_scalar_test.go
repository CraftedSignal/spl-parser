package spl

import (
	"context"
	"strings"
	"testing"
)

func TestWhereXORPublicAPIsPreserveExactScalarSource(t *testing.T) {
	query := `search index=main | eval alias=src | where  alias=1  XOR  ( b=2 OR b=2 )`
	wantSource := `alias=1  XOR  ( b=2 OR b=2 )`

	for name, parsed := range map[string]*ParseResult{
		"extract":         ExtractConditions(query),
		"extract context": ExtractConditionsContext(context.Background(), query),
	} {
		if len(parsed.Errors)+len(parsed.Warnings) != 0 || parsed.ExpressionIncomplete || parsed.Expression == nil || len(parsed.Conditions) != 1 || parsed.Conditions[0].Field != "index" {
			t.Fatalf("%s: XOR not preserved as opaque predicate: %#v", name, parsed)
		}
		scalars := collectBooleanScalars(parsed.Expression)
		if len(scalars) != 1 || scalars[0].Expression != wantSource || scalars[0].Context != PredicateEval || scalars[0].PipeStage != 2 || scalars[0].Negated {
			t.Errorf("%s: scalar source/scope/stage: %#v", name, parsed.Expression)
		}
	}
	for name, semantic := range map[string]*SemanticQuery{
		"analyze":         AnalyzeQuery(query),
		"analyze context": AnalyzeQueryContext(context.Background(), query),
	} {
		if len(semantic.Errors)+len(semantic.Warnings) != 0 || semantic.ExpressionIncomplete || semantic.Expression == nil || len(semantic.Conditions) != 1 || semantic.Conditions[0].Field != "index" {
			t.Fatalf("%s: XOR not preserved as opaque predicate: %#v", name, semantic)
		}
		scalars := collectSemanticBooleanScalars(semantic.Expression)
		if len(scalars) != 1 || scalars[0].Expression != wantSource || scalars[0].Context != PredicateEval || scalars[0].PipeStage != 2 || scalars[0].Negated {
			t.Errorf("%s: scalar source/scope/stage: %#v", name, semantic.Expression)
		}
	}
}

func TestWhereXORNegationAndBooleanGrouping(t *testing.T) {
	tests := []struct {
		query        string
		wantSource   string
		wantNegated  bool
		wantOperator BooleanOperator
		wantFields   []string
	}{
		{query: `| where NOT (a=1 XOR b=2)`, wantSource: `a=1 XOR b=2`, wantNegated: true, wantOperator: BooleanScalar},
		{query: `| where NOT NOT (a=1 XOR b=2)`, wantSource: `a=1 XOR b=2`, wantOperator: BooleanScalar},
		{query: `| where a=1 XOR NOT (b=2 OR c=3)`, wantSource: `a=1 XOR NOT (b=2 OR c=3)`, wantOperator: BooleanScalar},
		{query: `| where a=1 AND (b=2 XOR c=3) OR d=4`, wantSource: `b=2 XOR c=3`, wantOperator: BooleanOr, wantFields: []string{"a", "d"}},
		{query: `| where a=1 XOR a=1`, wantSource: `a=1 XOR a=1`, wantOperator: BooleanScalar},
	}
	for _, tc := range tests {
		t.Run(tc.query, func(t *testing.T) {
			for name, parsed := range map[string]*ParseResult{
				"extract":         ExtractConditions(tc.query),
				"extract context": ExtractConditionsContext(context.Background(), tc.query),
			} {
				if len(parsed.Errors)+len(parsed.Warnings) != 0 || parsed.ExpressionIncomplete || parsed.Expression == nil {
					t.Fatalf("%s: incomplete XOR expression: %#v", name, parsed)
				}
				assertWhereXORView(t, name, parsed.Expression.Operator, collectBooleanScalars(parsed.Expression), parsed.Conditions, tc)
			}
			for name, semantic := range map[string]*SemanticQuery{
				"analyze":         AnalyzeQuery(tc.query),
				"analyze context": AnalyzeQueryContext(context.Background(), tc.query),
			} {
				if len(semantic.Errors)+len(semantic.Warnings) != 0 || semantic.ExpressionIncomplete || semantic.Expression == nil {
					t.Fatalf("%s: incomplete XOR expression: %#v", name, semantic)
				}
				assertWhereXORView(t, name, semantic.Expression.Operator, collectSemanticBooleanScalars(semantic.Expression), semantic.Conditions, tc)
			}
		})
	}
}

func assertWhereXORView(t *testing.T, name string, root BooleanOperator, scalars []*ScalarPredicate, conditions []Condition, tc struct {
	query        string
	wantSource   string
	wantNegated  bool
	wantOperator BooleanOperator
	wantFields   []string
}) {
	t.Helper()
	if root != tc.wantOperator {
		t.Fatalf("%s: root operator = %q, want %q", name, root, tc.wantOperator)
	}
	if len(scalars) != 1 || scalars[0].Expression != tc.wantSource || scalars[0].Negated != tc.wantNegated {
		t.Fatalf("%s: scalar source/negation = %#v, want %q negated=%t", name, scalars, tc.wantSource, tc.wantNegated)
	}
	if len(conditions) != len(tc.wantFields) {
		t.Fatalf("%s: conditions include opaque XOR children: %#v", name, conditions)
	}
	for i, field := range tc.wantFields {
		if conditions[i].Field != field {
			t.Errorf("%s: condition[%d] field=%q, want %q", name, i, conditions[i].Field, field)
		}
	}
}

func TestWhereXORMalformedAndCancelledInputsFailClosed(t *testing.T) {
	for _, query := range []string{
		`| where a=1 XOR`,
		`| where a=1 XOR (b=2 OR)`,
		`| where NOT (a=1 XOR b=2`,
	} {
		for name, parsed := range map[string]*ParseResult{
			"extract":         ExtractConditions(query),
			"extract context": ExtractConditionsContext(context.Background(), query),
		} {
			if len(parsed.Errors)+len(parsed.Warnings) == 0 || (!parsed.ExpressionIncomplete && len(parsed.Errors) == 0) || parsed.Expression != nil {
				t.Errorf("%s certified malformed XOR %q: %#v", name, query, parsed)
			}
			for _, condition := range parsed.Conditions {
				if condition.Field == "a" || condition.Field == "b" || condition.Field == "c" {
					t.Errorf("%s projected malformed XOR operand as executable condition %q: errors=%v warnings=%v incomplete=%v condition=%#v", name, query, parsed.Errors, parsed.Warnings, parsed.ExpressionIncomplete, condition)
				}
			}
		}
		for name, semantic := range map[string]*SemanticQuery{
			"analyze":         AnalyzeQuery(query),
			"analyze context": AnalyzeQueryContext(context.Background(), query),
		} {
			if len(semantic.Errors)+len(semantic.Warnings) == 0 || (!semantic.ExpressionIncomplete && len(semantic.Errors) == 0) || semantic.Expression != nil {
				t.Errorf("%s certified malformed XOR %q: %#v", name, query, semantic)
			}
			for _, condition := range semantic.Conditions {
				if condition.Field == "a" || condition.Field == "b" || condition.Field == "c" {
					t.Errorf("%s projected malformed XOR operand as executable condition %q: %#v", name, query, condition)
				}
			}
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for name, parsed := range map[string]*ParseResult{"extract": ExtractConditionsContext(ctx, `| where a=1 XOR b=2`)} {
		if len(parsed.Errors) == 0 || parsed.Expression != nil || len(parsed.Conditions) != 0 {
			t.Errorf("%s ignored cancellation: %#v", name, parsed)
		}
	}
	semantic := AnalyzeQueryContext(ctx, `| where a=1 XOR b=2`)
	if len(semantic.Errors) == 0 || semantic.Expression != nil || len(semantic.Conditions) != 0 {
		t.Errorf("analyze context ignored cancellation: %#v", semantic)
	}
}

func TestWhereXORScalarChargesOutputBudget(t *testing.T) {
	query := `| where a=1 XOR b=2`
	baselineBudget, cancel := newParseBudget(context.Background(), defaultParseLimits())
	baseline := extractConditionsInternal(query, baselineBudget)
	cancel()
	if baseline.Expression == nil || baseline.Expression.Operator != BooleanScalar || len(baseline.Errors) != 0 {
		t.Fatalf("baseline parse: %#v", baseline)
	}
	limits := defaultParseLimits()
	limits.maxOutputItems = baselineBudget.output - 1
	limited := extractConditionsContext(context.Background(), query, limits)
	if len(limited.Errors) == 0 || !strings.Contains(strings.Join(limited.Errors, " "), "output items") || limited.Expression != nil || len(limited.Conditions) != 0 {
		t.Fatalf("XOR scalar escaped output budget: %#v", limited)
	}
	semantic := analyzeQueryContext(context.Background(), query, limits)
	if len(semantic.Errors) == 0 || !strings.Contains(strings.Join(semantic.Errors, " "), "output items") || semantic.Expression != nil || len(semantic.Conditions) != 0 {
		t.Fatalf("semantic XOR scalar escaped output budget: %#v", semantic)
	}
}

func collectBooleanScalars(expression *ConditionExpression) []*ScalarPredicate {
	if expression == nil {
		return nil
	}
	var result []*ScalarPredicate
	if expression.Operator == BooleanScalar && expression.Scalar != nil {
		result = append(result, expression.Scalar)
	}
	for _, child := range expression.Children {
		result = append(result, collectBooleanScalars(child)...)
	}
	return result
}

func collectSemanticBooleanScalars(expression *SemanticExpression) []*ScalarPredicate {
	if expression == nil {
		return nil
	}
	var result []*ScalarPredicate
	if expression.Operator == BooleanScalar && expression.Scalar != nil {
		result = append(result, expression.Scalar)
	}
	for _, child := range expression.Children {
		result = append(result, collectSemanticBooleanScalars(child)...)
	}
	return result
}

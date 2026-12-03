package spl

import (
	"reflect"
	"testing"
)

func TestFlatLogicalConnectorsMatchNegatedBooleanExpression(t *testing.T) {
	cases := []struct {
		name       string
		query      string
		fields     []string
		logicalOps []string
		negated    []bool
		expression BooleanOperator
	}{
		{
			name:       "search negated disjunction",
			query:      `search NOT (a=1 OR b=1)`,
			fields:     []string{"a", "b"},
			logicalOps: []string{"AND", "AND"},
			negated:    []bool{true, true},
			expression: BooleanAnd,
		},
		{
			name:       "search negated conjunction",
			query:      `search NOT (a=1 AND b=1)`,
			fields:     []string{"a", "b"},
			logicalOps: []string{"AND", "OR"},
			negated:    []bool{true, true},
			expression: BooleanOr,
		},
		{
			name:       "search negated implicit conjunction",
			query:      `search NOT (a=1 b=1)`,
			fields:     []string{"a", "b"},
			logicalOps: []string{"AND", "OR"},
			negated:    []bool{true, true},
			expression: BooleanOr,
		},
		{
			name:       "where negated disjunction",
			query:      `| where NOT (a=1 OR b=1)`,
			fields:     []string{"a", "b"},
			logicalOps: []string{"AND", "AND"},
			negated:    []bool{true, true},
			expression: BooleanAnd,
		},
		{
			name:       "where negated conjunction",
			query:      `| where NOT (a=1 AND b=1)`,
			fields:     []string{"a", "b"},
			logicalOps: []string{"AND", "OR"},
			negated:    []bool{true, true},
			expression: BooleanOr,
		},
		{
			name:       "double negation restores connectors",
			query:      `search NOT NOT (a=1 OR b=1)`,
			fields:     []string{"a", "b"},
			logicalOps: []string{"AND", "OR"},
			negated:    []bool{false, false},
			expression: BooleanOr,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed := ExtractConditions(tc.query)
			analyzed := AnalyzeQuery(tc.query)
			assertFlatConnectorProjection(t, parsed.Conditions, parsed.ExpressionIncomplete, parsed.Errors, parsed.Expression.Operator, tc.fields, tc.logicalOps, tc.negated, tc.expression)
			assertFlatConnectorProjection(t, analyzed.Conditions, analyzed.ExpressionIncomplete, analyzed.Errors, analyzed.Expression.Operator, tc.fields, tc.logicalOps, tc.negated, tc.expression)
		})
	}
}

func TestFlatLogicalConnectorsPreserveExternalPipelineAndSubsearchScopes(t *testing.T) {
	query := `index=main | join user [ search NOT (a=1 AND b=1) ] | where x=1 AND NOT (c=1 AND d=1) OR y=1`
	parsed := ExtractConditions(query)
	analyzed := AnalyzeQuery(query)

	assertFlatConnectorProjection(t, parsed.Conditions, parsed.ExpressionIncomplete, parsed.Errors,
		parsed.Expression.Operator,
		[]string{"index", "x", "c", "d", "y"},
		[]string{"AND", "AND", "AND", "OR", "OR"},
		[]bool{false, false, true, true, false}, BooleanAnd)
	assertFlatConnectorProjection(t, analyzed.Conditions, analyzed.ExpressionIncomplete, analyzed.Errors,
		analyzed.Expression.Operator,
		[]string{"index", "x", "c", "d", "y"},
		[]string{"AND", "AND", "AND", "OR", "OR"},
		[]bool{false, false, true, true, false}, BooleanAnd)

	if len(parsed.Joins) != 1 || parsed.Joins[0].Subsearch == nil {
		t.Fatalf("expected parsed join subsearch, got %#v", parsed.Joins)
	}
	child := parsed.Joins[0].Subsearch
	assertFlatConnectorProjection(t, child.Conditions, child.ExpressionIncomplete, child.Errors,
		child.Expression.Operator, []string{"a", "b"}, []string{"AND", "OR"}, []bool{true, true}, BooleanOr)

	if len(analyzed.Joins) != 1 || analyzed.Joins[0].Subquery == nil {
		t.Fatalf("expected semantic join subquery, got %#v", analyzed.Joins)
	}
	childSemantic := analyzed.Joins[0].Subquery
	assertFlatConnectorProjection(t, childSemantic.Conditions, childSemantic.ExpressionIncomplete, childSemantic.Errors,
		childSemantic.Expression.Operator, []string{"a", "b"}, []string{"AND", "OR"}, []bool{true, true}, BooleanOr)
}

func TestFlatLogicalConnectorsDoNotMergeNegatedSameFieldPredicates(t *testing.T) {
	query := `| where NOT (status=1 AND status=2)`
	parsed := ExtractConditions(query)
	analyzed := AnalyzeQuery(query)
	for label, conditions := range map[string][]Condition{"ExtractConditions": parsed.Conditions, "AnalyzeQuery": analyzed.Conditions} {
		if len(conditions) != 2 {
			t.Fatalf("%s merged negated same-field OR leaves: %#v", label, conditions)
		}
		for i, condition := range conditions {
			if condition.Field != "status" || !condition.Negated || condition.LogicalOp != []string{"AND", "OR"}[i] || len(condition.Alternatives) != 0 {
				t.Fatalf("%s condition %d = %#v; want separate negated OR leaves", label, i, condition)
			}
		}
	}
}

func TestFlatLogicalConnectorsRetainOpaqueScalarBoundary(t *testing.T) {
	query := `| where NOT (a=1 OR b + c > 2) AND d=1`
	parsed := ExtractConditions(query)
	if parsed.ExpressionIncomplete || len(parsed.Errors) != 0 {
		t.Fatalf("query parse incomplete=%v errors=%v", parsed.ExpressionIncomplete, parsed.Errors)
	}
	// The flat view omits the scalar comparison, so its connectors must not be
	// projected across that missing leaf.
	if len(parsed.Conditions) != 2 || parsed.Conditions[0].Field != "a" || parsed.Conditions[1].Field != "d" ||
		parsed.Conditions[0].LogicalOp != "AND" || parsed.Conditions[1].LogicalOp != "AND" {
		t.Fatalf("opaque scalar boundary was crossed: %#v", parsed.Conditions)
	}
}

func TestFlatLogicalConnectorProjectionFailsClosedOnReorderedLeaves(t *testing.T) {
	conditions := []Condition{{Field: "a", LogicalOp: "AND"}, {Field: "b", LogicalOp: "OR"}}
	expression := &ConditionExpression{Operator: BooleanOr, Children: []*ConditionExpression{
		{Operator: BooleanCondition, ConditionIndex: 1},
		{Operator: BooleanCondition, ConditionIndex: 0},
	}}
	projectFlatLogicalOps(conditions, expression, nil)
	if conditions[0].LogicalOp != "AND" || conditions[1].LogicalOp != "OR" {
		t.Fatalf("reordered leaves mutated flat connectors: %#v", conditions)
	}
}

func assertFlatConnectorProjection(t *testing.T, conditions []Condition, incomplete bool, errors []string, expression BooleanOperator, fields, logicalOps []string, negated []bool, wantExpression BooleanOperator) {
	t.Helper()
	if incomplete || len(errors) != 0 {
		t.Fatalf("query parse incomplete=%v errors=%v", incomplete, errors)
	}
	if expression != wantExpression {
		t.Fatalf("expression operator = %q, want %q", expression, wantExpression)
	}
	if len(conditions) != len(fields) {
		t.Fatalf("condition count = %d, want %d: %#v", len(conditions), len(fields), conditions)
	}
	gotFields := make([]string, len(conditions))
	gotLogicalOps := make([]string, len(conditions))
	gotNegated := make([]bool, len(conditions))
	for i, condition := range conditions {
		gotFields[i] = condition.Field
		gotLogicalOps[i] = condition.LogicalOp
		gotNegated[i] = condition.Negated
	}
	if !reflect.DeepEqual(gotFields, fields) || !reflect.DeepEqual(gotLogicalOps, logicalOps) || !reflect.DeepEqual(gotNegated, negated) {
		t.Fatalf("flat projection fields=%v logical=%v negated=%v; want fields=%v logical=%v negated=%v", gotFields, gotLogicalOps, gotNegated, fields, logicalOps, negated)
	}
}

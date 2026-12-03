package spl

import "testing"

func TestSimpleSearchQuotedFieldName(t *testing.T) {
	for name, conditions := range map[string][]Condition{
		"extract": ExtractConditions(`search "my field"=10`).Conditions,
		"analyze": AnalyzeQuery(`search "my field"=10`).Conditions,
	} {
		if len(conditions) != 1 || conditions[0].Field != "my field" || conditions[0].Operator != "=" || conditions[0].Value != "10" ||
			conditions[0].LHS == nil || conditions[0].LHS.Source != `"my field"` {
			t.Errorf("%s did not extract the quoted field comparison: %+v", name, conditions)
		}
	}
}

func TestSearchQuotedFieldNames(t *testing.T) {
	query := `search NOT ("my field"="some \"value\"" OR "other field" IN ("one", "two") OR "quoted \"field\""=11) AND status>=10`
	extracted, analyzed := ExtractConditions(query), AnalyzeQuery(query)

	for _, result := range []struct {
		name             string
		conditions       []Condition
		errors, warnings []string
		incomplete       bool
		expression       bool
		rootOperator     BooleanOperator
	}{
		{name: "extract", conditions: extracted.Conditions, errors: extracted.Errors, warnings: extracted.Warnings, incomplete: extracted.ExpressionIncomplete, expression: extracted.Expression != nil, rootOperator: conditionExpressionOperator(extracted.Expression)},
		{name: "analyze", conditions: analyzed.Conditions, errors: analyzed.Errors, warnings: analyzed.Warnings, incomplete: analyzed.ExpressionIncomplete, expression: analyzed.Expression != nil, rootOperator: semanticExpressionOperator(analyzed.Expression)},
	} {
		t.Run(result.name, func(t *testing.T) {
			if len(result.errors) != 0 || len(result.warnings) != 0 || result.incomplete {
				t.Fatalf("quoted search fields should parse completely: errors=%v warnings=%v incomplete=%t", result.errors, result.warnings, result.incomplete)
			}
			if len(result.conditions) != 4 {
				t.Fatalf("got %d conditions, want 4: %#v", len(result.conditions), result.conditions)
			}
			if !result.expression || result.rootOperator != BooleanAnd {
				t.Fatalf("quoted predicates were omitted from the boolean expression: expression=%t root=%q", result.expression, result.rootOperator)
			}
			want := map[string]struct {
				operator string
				value    string
			}{
				"my field":       {"=", `some \"value\"`},
				"other field":    {"in", "one"},
				`quoted "field"`: {"=", "11"},
				"status":         {">=", "10"},
			}
			for _, condition := range result.conditions {
				expected, ok := want[condition.Field]
				if !ok || condition.Context != PredicateSearch || condition.Operator != expected.operator || condition.Value != expected.value {
					t.Errorf("unexpected condition: %+v", condition)
				}
				delete(want, condition.Field)
				if condition.Field == "my field" && (condition.LHS == nil || condition.LHS.Source != `"my field"`) {
					t.Errorf("quoted field source was not preserved: %+v", condition.LHS)
				}
				if condition.Field == "my field" && (condition.RHS == nil || condition.RHS.Source != `"some \"value\""` || condition.RHS.Value != `some "value"`) {
					t.Errorf("quoted value and its escapes were not preserved: %+v", condition.RHS)
				}
				if condition.Field == "other field" && (condition.LHS == nil || condition.LHS.Source != `"other field"` || len(condition.Alternatives) != 2 || condition.Alternatives[1] != "two") {
					t.Errorf("quoted IN field or alternatives were not preserved: %+v", condition)
				}
				if condition.Field == `quoted "field"` && (condition.LHS == nil || condition.LHS.Source != `"quoted \"field\""`) {
					t.Errorf("escaped quoted field spelling was not preserved: %+v", condition.LHS)
				}
				wantNegated := condition.Field != "status"
				if condition.Negated != wantNegated {
					t.Errorf("negation was not scoped to the parenthesized group: %+v", condition)
				}
			}
			if len(want) != 0 {
				t.Errorf("missing conditions: %v", want)
			}
		})
	}
}

func conditionExpressionOperator(expression *ConditionExpression) BooleanOperator {
	if expression == nil {
		return ""
	}
	return expression.Operator
}

func semanticExpressionOperator(expression *SemanticExpression) BooleanOperator {
	if expression == nil {
		return ""
	}
	return expression.Operator
}

func TestStandaloneQuotedSearchTextIsNotAFieldName(t *testing.T) {
	for _, result := range []struct {
		name             string
		conditions       []Condition
		errors, warnings []string
	}{
		{name: "extract", conditions: ExtractConditions(`search "my field"`).Conditions, errors: ExtractConditions(`search "my field"`).Errors, warnings: ExtractConditions(`search "my field"`).Warnings},
		{name: "analyze", conditions: AnalyzeQuery(`search "my field"`).Conditions, errors: AnalyzeQuery(`search "my field"`).Errors, warnings: AnalyzeQuery(`search "my field"`).Warnings},
	} {
		t.Run(result.name, func(t *testing.T) {
			if len(result.errors) != 0 || len(result.warnings) != 0 {
				t.Fatalf("standalone quoted search text should remain supported: errors=%v warnings=%v", result.errors, result.warnings)
			}
			for _, condition := range result.conditions {
				if condition.Field == "my field" {
					t.Fatalf("standalone quoted text was reclassified as a field: %+v", condition)
				}
			}
		})
	}
}

func TestSearchSingleQuotedNamesAreNotSPL1Fields(t *testing.T) {
	for _, query := range []string{`search 'my field'=10`, `search 'my field' IN (1, 2)`} {
		for name, conditions := range map[string][]Condition{
			"extract": ExtractConditions(query).Conditions,
			"analyze": AnalyzeQuery(query).Conditions,
		} {
			for _, condition := range conditions {
				if condition.Field == "my field" {
					t.Errorf("%s: %q incorrectly extracted single-quoted SPL1 field: %+v", name, query, condition)
				}
			}
		}
	}
}

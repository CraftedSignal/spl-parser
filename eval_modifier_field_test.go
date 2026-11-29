package spl

import (
	"context"
	"strconv"
	"testing"
)

// where interprets unquoted names as fields, whereas search owns time/server
// modifiers. min/max(_time) aliases earliest/latest also occur in Splunk docs.
// https://help.splunk.com/en/splunk-enterprise/spl-search-reference/10.6/search-commands/where
// https://help.splunk.com/en/splunk-enterprise/manage-knowledge-objects/knowledge-management-manual/10.6/transactions/about-transactions
func TestEvalModifierNamedFieldsKeepConditionsAndBindings(t *testing.T) {
	for _, field := range []string{"earliest", "latest", "splunk_server"} {
		for _, filter := range []string{field + "=2", field + " IN (1,2)", "1<" + field, "'" + field + "'=2"} {
			query := "index=main | stats count AS " + field + " | where " + filter
			for name, r := range map[string]*ParseResult{"extract": ExtractConditions(query), "context": ExtractConditionsContext(context.Background(), query)} {
				if len(r.Errors) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 2 {
					t.Fatalf("%s lost eval field %q: %+v", name, query, r)
				}
				c := r.Conditions[1]
				if c.Field != field || c.Context != PredicateEval || c.PipeStage != 2 || c.FieldBinding == nil || c.FieldBinding.BindingID != r.Aggregations[0].BindingID {
					t.Fatalf("wrong scoped field binding: %+v", c)
				}
			}
			for name, r := range map[string]*SemanticQuery{"analyze": AnalyzeQuery(query), "context": AnalyzeQueryContext(context.Background(), query)} {
				if len(r.Errors) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 2 || r.Expression == nil {
					t.Fatalf("%s semantic loss %q: %+v", name, query, r)
				}
			}
		}
	}
}

func TestEvalModifierNamedFieldsBooleanTruth(t *testing.T) {
	for _, negated := range []bool{false, true} {
		predicate := `earliest=1 OR latest=2`
		if negated {
			predicate = "NOT (" + predicate + ")"
		}
		r := AnalyzeQuery("| where " + predicate)
		if len(r.Errors) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 2 || r.Expression == nil {
			t.Fatalf("predicate missing: %+v", r)
		}
		for _, early := range []int{0, 1} {
			for _, late := range []int{0, 2} {
				want := (early == 1 || late == 2) != negated
				if got := evaluateModifierFieldPredicate(t, r.Expression, map[string]int{"earliest": early, "latest": late}); got != want {
					t.Errorf("%s earliest=%d latest=%d got=%v want=%v", predicate, early, late, got, want)
				}
			}
		}
	}
}

func evaluateModifierFieldPredicate(t *testing.T, e *SemanticExpression, row map[string]int) bool {
	t.Helper()
	switch e.Operator {
	case BooleanCondition:
		if e.Condition == nil || e.Condition.Operator != "=" {
			t.Fatalf("unexpected leaf: %+v", e)
		}
		value, err := strconv.Atoi(e.Condition.Value)
		if err != nil {
			t.Fatal(err)
		}
		actual, ok := row[e.Condition.Field]
		if !ok {
			t.Fatalf("unexpected field %q", e.Condition.Field)
		}
		return (actual == value) != e.Condition.Negated
	case BooleanAnd, BooleanOr:
		value := e.Operator == BooleanAnd
		for _, child := range e.Children {
			next := evaluateModifierFieldPredicate(t, child, row)
			if e.Operator == BooleanAnd {
				value = value && next
			} else {
				value = value || next
			}
		}
		return value
	default:
		t.Fatalf("unsupported expression: %+v", e)
		return false
	}
}

func TestEvalModifierFieldsDoNotChangeSearchOrSubqueryScopes(t *testing.T) {
	query := `index=main earliest=-1h latest=now splunk_server=local | eval earliest=1 | where earliest=2`
	r := AnalyzeQuery(query)
	if len(r.Errors) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 2 || r.Conditions[1].Field != "earliest" || r.Conditions[1].Context != PredicateEval {
		t.Fatalf("mixed search/eval context: %+v", r)
	}
	childQuery := `index=outer | append [index=child earliest=-1h | eval latest=1 | where latest=2] | where splunk_server="local"`
	nested := AnalyzeQuery(childQuery)
	if len(nested.Errors) != 0 || nested.ExpressionIncomplete || len(nested.Joins) != 1 || nested.Joins[0].Subquery == nil {
		t.Fatalf("nested query: %+v", nested)
	}
	child := nested.Joins[0].Subquery
	if len(child.Conditions) != 2 || child.Conditions[1].Field != "latest" || child.Conditions[1].Context != PredicateEval {
		t.Fatalf("nested field lost: %+v", child)
	}
	for _, c := range nested.Conditions {
		if c.Field == "latest" {
			t.Fatalf("nested condition leaked: %+v", c)
		}
	}
	for _, q := range []string{`index=main earliest=-1h latest=now splunk_server=local`, `index=main | search earliest=-1h latest=now splunk_server=local`} {
		control := AnalyzeQuery(q)
		if len(control.Errors) != 0 || control.ExpressionIncomplete || len(control.Conditions) != 1 || control.Conditions[0].Field != "index" {
			t.Fatalf("search modifiers changed: %+v", control)
		}
	}
}

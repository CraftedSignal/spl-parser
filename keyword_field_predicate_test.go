package spl

import (
	"context"
	"testing"
)

// Search compares field-value pairs; command names in field position are fields.
// https://help.splunk.com/en/splunk-cloud-platform/search/search-reference/10.6/search-commands/search
func TestCommandNamedFieldPreservesBooleanSearch(t *testing.T) {
	query := `search head=1 OR marker=2`
	for name, r := range map[string]*ParseResult{"extract": ExtractConditions(query), "context": ExtractConditionsContext(context.Background(), query)} {
		if len(r.Errors) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 2 || r.Conditions[0].Field != "head" || r.Conditions[1].Field != "marker" || r.Expression == nil || r.Expression.Operator != BooleanOr || len(r.Expression.Children) != 2 {
			t.Fatalf("%s dropped OR branch: %+v", name, r)
		}
	}
	for name, r := range map[string]*SemanticQuery{"analyze": AnalyzeQuery(query), "context": AnalyzeQueryContext(context.Background(), query)} {
		if len(r.Errors) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 2 || r.Expression == nil || r.Expression.Operator != BooleanOr || len(r.Expression.Children) != 2 || r.Expression.Children[0].Condition == nil || r.Expression.Children[0].Condition.Field != "head" {
			t.Fatalf("%s dropped OR branch: %+v", name, r)
		}
	}
}

func TestCommandNamedAggregateAliasFilterBinding(t *testing.T) {
	for _, field := range []string{"head", "search", "where", "eval", "stats", "table", "fields", "rename", "sort", "tail", "dedup", "span"} {
		for _, filter := range []string{field + "=1", field + " IN (1,2)"} {
			query := "index=main | stats count AS " + field + " | search " + filter
			r := AnalyzeQuery(query)
			if len(r.Errors) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 2 {
				t.Fatalf("lost alias filter %q: %+v", query, r)
			}
			c := r.Conditions[1]
			if c.Field != field || c.PipeStage != 2 || c.FieldBinding == nil || c.FieldBinding.BindingID != r.Aggregations[0].BindingID {
				t.Fatalf("wrong alias binding %q: %+v", query, c)
			}
		}
	}
}

func TestCommandNamedFieldEvalAndSubsearchScopes(t *testing.T) {
	for _, filter := range []string{`head=1`, `'head'=1`, `head IN (1,2)`, `NOT (head=1 OR marker=2)`} {
		r := AnalyzeQuery(`index=main | eval head=1 | where ` + filter)
		if len(r.Errors) != 0 || r.ExpressionIncomplete || len(r.Conditions) < 2 || r.Conditions[1].Field != "head" || r.Conditions[1].FieldBinding == nil || r.Conditions[1].FieldBinding.Kind != "binding" {
			t.Fatalf("lost eval field filter %q: %+v", filter, r)
		}
	}
	r := AnalyzeQuery(`index=outer | append [index=inner | stats count AS head | search head IN (1,2)] | search head=3`)
	if len(r.Errors) != 0 || r.ExpressionIncomplete || len(r.Joins) != 1 || r.Joins[0].Subquery == nil {
		t.Fatalf("nested query failed: %+v", r)
	}
	child := r.Joins[0].Subquery
	if len(child.Conditions) != 2 || child.Conditions[1].Field != "head" || child.Conditions[1].Value != "1" || child.Conditions[1].FieldBinding == nil || child.Conditions[1].FieldBinding.BindingID == "" {
		t.Fatalf("child filter lost: %+v", child)
	}
	for _, c := range r.Conditions {
		if c.Field == "head" && c.Value != "3" {
			t.Fatalf("child filter leaked: %+v", r)
		}
	}
}

func TestCommandNamedFieldsDoNotPromoteOptionsOrModifiers(t *testing.T) {
	for _, query := range []string{
		`index=main earliest=-1h latest=now splunk_server=local | stats count`,
		`index=main | sort limit=5 head | head 1`,
		`index=main | append maxout=5 [index=child]`,
	} {
		r := ExtractConditions(query)
		if len(r.Errors) != 0 || r.ExpressionIncomplete {
			t.Fatalf("control failed %q: %+v", query, r)
		}
		for _, c := range r.Conditions {
			if c.Field != "index" {
				t.Fatalf("promoted option/modifier %q: %+v", query, c)
			}
		}
	}
}

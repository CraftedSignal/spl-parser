package spl

import (
	"context"
	"testing"
)

// stats emits a count field; search IN is a disjunction of equalities.
// https://help.splunk.com/en/splunk-enterprise/spl-search-reference/10.6/search-commands/stats
// https://help.splunk.com/en/splunk-cloud-platform/search/search-reference/10.6/search-commands/search
func TestStatsColumnINPredicateRetainsFilterAndBinding(t *testing.T) {
	for _, command := range []string{"search", "where"} {
		query := "index=main | stats count | " + command + " count IN (1,2)"
		for name, result := range map[string]*ParseResult{"extract": ExtractConditions(query), "context": ExtractConditionsContext(context.Background(), query)} {
			if len(result.Errors) != 0 || result.ExpressionIncomplete {
				t.Fatalf("%s: %+v", name, result)
			}
			var found *Condition
			for i := range result.Conditions {
				if result.Conditions[i].Field == "count" {
					found = &result.Conditions[i]
				}
			}
			if found == nil || found.Operator != "in" || len(found.Alternatives) != 2 || found.Alternatives[0] != "1" || found.Alternatives[1] != "2" || found.PipeStage != 2 || found.FieldBinding == nil || found.FieldBinding.Kind != "binding" || found.FieldBinding.BindingID == "" {
				t.Fatalf("%s lost aggregate membership filter/binding: %+v", name, result)
			}
		}
		semantic := AnalyzeQuery(query)
		if len(semantic.Errors) != 0 || semantic.ExpressionIncomplete || len(semantic.Conditions) != 2 || semantic.Expression == nil {
			t.Fatalf("semantic filter lost: %+v", semantic)
		}
	}
}

func TestStatsColumnINBooleanAndNestedScopes(t *testing.T) {
	for _, field := range []string{"count", "sum", "avg", "min", "max"} {
		query := "index=main | stats count AS " + field + " BY host | search NOT (" + field + " IN (1,2) OR host=bad)"
		r := AnalyzeQueryContext(context.Background(), query)
		if len(r.Errors) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 3 || r.Expression == nil {
			t.Fatalf("lost IN Boolean branch %q: %+v", field, r)
		}
		c := r.Conditions[1]
		if c.Field != field || c.Operator != "in" || !c.Negated || c.FieldBinding == nil || c.FieldBinding.BindingID != r.Aggregations[0].BindingID {
			t.Fatalf("wrong membership binding/negation: %+v", c)
		}
	}
	r := AnalyzeQuery(`index=outer | append [index=inner | stats count | search count IN (1,2)] | search count IN (3,4)`)
	if len(r.Errors) != 0 || r.ExpressionIncomplete || len(r.Joins) != 1 || r.Joins[0].Subquery == nil {
		t.Fatalf("nested query failed: %+v", r)
	}
	child := r.Joins[0].Subquery
	if len(child.Conditions) != 2 || child.Conditions[1].Field != "count" || child.Conditions[1].Value != "1" || child.Conditions[1].FieldBinding == nil || child.Conditions[1].FieldBinding.BindingID == "" {
		t.Fatalf("nested membership lost: %+v", child)
	}
	for _, c := range r.Conditions {
		if c.Field == "count" && c.Value == "1" {
			t.Fatalf("subsearch filter leaked: %+v", r)
		}
	}
}

package spl

import (
	"context"
	"reflect"
	"testing"
)

// The documented time-modifier grammar uses equality; other operators belong
// to field comparisons: https://help.splunk.com/en/splunk-enterprise/search/spl-search-reference/10.4/search-commands/search
func TestTimeModifierNamesWithFieldOperators(t *testing.T) {
	for _, field := range []string{"earliest", "latest"} {
		for _, suffix := range []string{`!=10`, `<10`, `<=10`, `>10`, `>=10`, ` IN (10,20)`, `!=pre*fix`} {
			query := `search (` + field + suffix + ` OR status=200) host=web`
			t.Run(query, func(t *testing.T) {
				for name, result := range map[string]*ParseResult{"direct": ExtractConditions(query), "context": ExtractConditionsContext(context.Background(), query)} {
					if len(result.Errors) != 0 || result.ExpressionIncomplete || len(result.Conditions) != 3 || result.Conditions[0].Field != field || result.Expression == nil || result.Expression.Operator != BooleanAnd || result.Expression.Children[0].Operator != BooleanOr {
						t.Fatalf("%s lost field predicate: %+v", name, result)
					}
				}
				for name, result := range map[string]*SemanticQuery{"semantic": AnalyzeQuery(query), "semantic-context": AnalyzeQueryContext(context.Background(), query)} {
					if len(result.Errors) != 0 || result.ExpressionIncomplete || len(result.Conditions) != 3 || result.Conditions[0].Field != field || result.Expression == nil || result.Expression.Operator != BooleanAnd || result.Expression.Children[0].Operator != BooleanOr {
						t.Fatalf("%s lost field predicate: %+v", name, result)
					}
				}
			})
		}
	}
}

func TestTimeModifierFieldOperatorsExposeSubsearchFields(t *testing.T) {
	for _, query := range []string{
		`index=main | append [search earliest>10 OR latest IN (10,20)]`,
		`index=main | append [search earliest!=pre*fix OR latest>=10]`,
		`index=main | append [search * | where earliest=10 OR latest=20]`,
	} {
		t.Run(query, func(t *testing.T) {
			result := AnalyzeQuery(query)
			if len(result.Errors) != 0 || len(result.Joins) != 1 || result.Joins[0].Subquery == nil || !reflect.DeepEqual(result.Joins[0].ExposedFields, []string{"earliest", "latest"}) {
				t.Fatalf("missing exposed event fields: %+v", result)
			}
			child := result.Joins[0].Subquery
			if child.ExpressionIncomplete || child.Expression == nil || child.Expression.Operator != BooleanOr || len(child.Conditions) != 2 {
				t.Fatalf("incomplete child predicate: %+v", child)
			}
		})
	}
}

func TestExactTimeModifierEqualityStaysNeutral(t *testing.T) {
	result := AnalyzeQuery(`search earliest=-1h latest=now status=200`)
	if len(result.Errors) != 0 || result.ExpressionIncomplete || len(result.Conditions) != 1 || result.Conditions[0].Field != "status" {
		t.Fatalf("time modifiers became fields: %+v", result)
	}
}

// inputlookup WHERE prefilters lookup rows with field comparisons, not search
// time options: https://help.splunk.com/en/splunk-enterprise/search/spl-search-reference/10.4/search-commands/inputlookup
func TestInputlookupModifierNamedFieldEquality(t *testing.T) {
	for _, query := range []string{
		`| inputlookup records.csv WHERE earliest=10 OR latest=20`,
		`| inputlookup records.csv WHERE splunk_server="local" OR latest=20`,
	} {
		t.Run(query, func(t *testing.T) {
			for name, result := range map[string]*ParseResult{"direct": ExtractConditions(query), "context": ExtractConditionsContext(context.Background(), query)} {
				if len(result.Errors) != 0 || result.ExpressionIncomplete || len(result.Conditions) != 3 || result.Expression == nil || result.Expression.Operator != BooleanOr {
					t.Fatalf("%s lost lookup field filter: %+v", name, result)
				}
			}
			for name, result := range map[string]*SemanticQuery{"semantic": AnalyzeQuery(query), "semantic-context": AnalyzeQueryContext(context.Background(), query)} {
				if len(result.Errors) != 0 || result.ExpressionIncomplete || len(result.Conditions) != 3 || result.Expression == nil || result.Expression.Operator != BooleanOr {
					t.Fatalf("%s lost lookup field filter: %+v", name, result)
				}
			}
		})
	}
	result := AnalyzeQuery(`index=main | append [| inputlookup records.csv WHERE earliest=10 OR latest=20 OR splunk_server="local"]`)
	if len(result.Errors) != 0 || len(result.Joins) != 1 || !modifierHasFields(result.Joins[0].ExposedFields, []string{"earliest", "latest", "splunk_server"}) {
		t.Fatalf("lost lookup exposed fields: %+v", result)
	}
}

func modifierHasFields(got, want []string) bool {
	for _, field := range want {
		found := false
		for _, candidate := range got {
			if candidate == field {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

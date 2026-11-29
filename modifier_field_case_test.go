package spl

import (
	"reflect"
	"testing"
)

// Field names are case-sensitive; only the exact modifier spelling is neutral.
// https://help.splunk.com/?resourceId=Splunk_SearchTutorial_Usefieldstosearch
func TestSearchModifierNamedFieldsPreserveCase(t *testing.T) {
	for _, field := range []string{"EARLIEST", "Earliest", "LATEST", "Latest", "SPLUNK_SERVER", "Splunk_Server"} {
		for _, suffix := range []string{`="alert"`, ` IN ("alert", "critical")`, `=pre*fix`} {
			query := `search (` + field + suffix + ` OR user=alice) host=web`
			t.Run(query, func(t *testing.T) {
				result := ExtractConditions(query)
				if len(result.Errors) != 0 || result.ExpressionIncomplete || len(result.Conditions) != 3 {
					t.Fatalf("lost case-sensitive field: %#v", result)
				}
				if result.Conditions[0].Field != field {
					t.Fatalf("field = %q, want %q", result.Conditions[0].Field, field)
				}
				semantic := AnalyzeQuery(query)
				if semantic.Expression == nil || semantic.ExpressionIncomplete || semantic.Expression.Operator != BooleanAnd || semantic.Expression.Children[0].Operator != BooleanOr {
					t.Fatalf("lost Boolean scope: %#v", semantic)
				}
			})
		}
	}
}

func TestExactSearchModifiersStayNeutral(t *testing.T) {
	result := ExtractConditions(`search earliest=-1h latest=now splunk_server=local user=alice`)
	if len(result.Errors) != 0 || result.ExpressionIncomplete || len(result.Conditions) != 1 || result.Conditions[0].Field != "user" {
		t.Fatalf("modifiers became event predicates: %#v", result)
	}
}

func TestModifierNamedFieldCaseInSubsearch(t *testing.T) {
	result := AnalyzeQuery(`index=main | append [ search EARLIEST="alert" OR LATEST="critical" ]`)
	if len(result.Errors) != 0 || len(result.Joins) != 1 || result.Joins[0].Subquery == nil {
		t.Fatalf("subquery unavailable: %#v", result)
	}
	if !reflect.DeepEqual(result.Joins[0].ExposedFields, []string{"EARLIEST", "LATEST"}) {
		t.Fatalf("lost exposed fields: %v", result.Joins[0].ExposedFields)
	}
	child := result.Joins[0].Subquery
	if len(child.Conditions) != 2 || child.Expression == nil || child.Expression.Operator != BooleanOr || child.ExpressionIncomplete {
		t.Fatalf("lost subsearch predicate: %#v", child)
	}
}

func TestSearchScopeMetadataPreservesFieldCase(t *testing.T) {
	for _, field := range []string{"index", "sourcetype", "source", "earliest", "latest", "splunk_server"} {
		if !IsSearchScopeMetadata(field) {
			t.Errorf("exact metadata field %q not recognized", field)
		}
	}
	for _, field := range []string{"INDEX", "Sourcetype", "Source", "Earliest", "LATEST", "SPLUNK_SERVER"} {
		if IsSearchScopeMetadata(field) {
			t.Errorf("case-sensitive event field %q classified as metadata", field)
		}
	}
}

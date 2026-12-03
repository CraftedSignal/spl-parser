package spl

import (
	"context"
	"strings"
	"testing"
)

func TestEmptyExtractedFieldDoesNotClaimCompletePredicate(t *testing.T) {
	for _, query := range []string{`""=`, `""=x`, `status=ok ""=x`, `""=x status=ok`, `status=ok OR ""=x`, `"" IN (x,y)`, `| where ''="x"`, `status=ok | where ''="x"`, `status=ok | where isnull('')`, `status=ok | search ""=x`, `index=main [search ""=x]`} {
		t.Run(query, func(t *testing.T) {
			for name, result := range map[string]*ParseResult{"extract": ExtractConditions(query), "extract context": ExtractConditionsContext(context.Background(), query)} {
				assertNoEmptyExtractedFields(t, name, result.Conditions)
				if !result.ExpressionIncomplete || result.Expression != nil {
					t.Errorf("%s claims complete expression: incomplete=%t expression=%+v", name, result.ExpressionIncomplete, result.Expression)
				}
				if strings.Contains(query, "status=ok") && !hasCondition(result.Conditions, "status", "=", "ok") {
					t.Errorf("%s lost valid sibling: %+v", name, result.Conditions)
				}
			}
			for name, result := range map[string]*SemanticQuery{"analyze": AnalyzeQuery(query), "analyze context": AnalyzeQueryContext(context.Background(), query)} {
				assertNoEmptyExtractedFields(t, name, result.Conditions)
				if !result.ExpressionIncomplete || result.Expression != nil {
					t.Errorf("%s claims complete expression: incomplete=%t expression=%+v", name, result.ExpressionIncomplete, result.Expression)
				}
			}
		})
	}
}

func assertNoEmptyExtractedFields(t *testing.T, name string, conditions []Condition) {
	t.Helper()
	for _, condition := range conditions {
		if condition.Field == "" {
			t.Errorf("%s exposes empty field: %+v", name, condition)
		}
	}
}

func TestEmptyValuesAndNonemptyQuotedFieldsRemainComplete(t *testing.T) {
	for _, query := range []string{`status=""`, `"my field"=""`, `| where 'my field'=""`, `status=ok | search "my field"=""`, `error`, `""`, `" "=""`} {
		parsed, semantic := ExtractConditions(query), AnalyzeQuery(query)
		if len(parsed.Errors) > 0 || parsed.ExpressionIncomplete || len(parsed.Conditions) == 0 {
			t.Errorf("%q extraction changed: %+v", query, parsed)
		}
		if len(semantic.Errors) > 0 || semantic.ExpressionIncomplete || semantic.Expression == nil || len(semantic.Conditions) == 0 {
			t.Errorf("%q analysis changed: %+v", query, semantic)
		}
	}
}

func TestEmptyExtractedFieldInSubsearch(t *testing.T) {
	query := `status=ok | join host [search host=x ""=bad]`
	parsed, semantic := ExtractConditions(query), AnalyzeQuery(query)
	if len(parsed.Subsearches) != 1 || len(semantic.Subsearches) != 1 {
		t.Fatalf("missing subsearch: parsed=%+v semantic=%+v", parsed.Subsearches, semantic.Subsearches)
	}
	child, semanticChild := parsed.Subsearches[0], semantic.Subsearches[0]
	assertNoEmptyExtractedFields(t, "subsearch", child.Conditions)
	assertNoEmptyExtractedFields(t, "semantic subsearch", semanticChild.Conditions)
	if !child.ExpressionIncomplete || child.Expression != nil || !hasCondition(child.Conditions, "host", "=", "x") {
		t.Errorf("invalid child projection: %+v", child)
	}
	if !semanticChild.ExpressionIncomplete || semanticChild.Expression != nil || !hasCondition(semanticChild.Conditions, "host", "=", "x") {
		t.Errorf("invalid semantic child projection: %+v", semanticChild)
	}
	if !hasCondition(parsed.Conditions, "status", "=", "ok") || !hasCondition(semantic.Conditions, "status", "=", "ok") {
		t.Error("lost parent condition")
	}
}

package spl

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestQualifiedCaseSensitiveSearchModifiersFailClosed(t *testing.T) {
	queries := []struct {
		name  string
		query string
	}{
		{"implicit search", `host=CASE(LOCALHOST)`},
		{"explicit search", `search host=CASE(LOCALHOST)`},
		{"negated", `search NOT host=CASE(LOCALHOST)`},
		{"negated group", `search NOT (host=CASE(LOCALHOST) OR status=200)`},
		{"nested boolean", `search ((host=CASE(LOCALHOST) OR status=200) AND source=foo)`},
		{"later search stage", `index=main | search host=CASE(LOCALHOST) | search status=200`},
		{"wildcard", `search host=CASE(LOCAL*)`},
		{"term qualified, conservatively", `search host=TERM(LOCALHOST)`},
		{"subsearch", `index=main | append [ search host=CASE(LOCALHOST) ]`},
	}
	for _, test := range queries {
		t.Run(test.name, func(t *testing.T) {
			parsed := ExtractConditions(test.query)
			if test.name == "subsearch" {
				if len(parsed.Subsearches) == 0 {
					t.Fatalf("expected parsed subsearch: %#v", parsed)
				}
				assertCaseModifierIncomplete(t, parsed.Subsearches[0].ExpressionIncomplete, parsed.Subsearches[0].Expression != nil, parsed.Subsearches[0].Warnings)
			} else {
				assertCaseModifierIncomplete(t, parsed.ExpressionIncomplete, parsed.Expression != nil, parsed.Warnings)
			}
			assertNoCaseModifierArtifacts(t, parsed)

			semantic := AnalyzeQuery(test.query)
			if test.name == "subsearch" {
				if len(semantic.Subsearches) == 0 {
					t.Fatalf("expected semantic subsearch: %#v", semantic)
				}
				assertCaseModifierIncomplete(t, semantic.Subsearches[0].ExpressionIncomplete, semantic.Subsearches[0].Expression != nil, semantic.Subsearches[0].Warnings)
			} else {
				assertCaseModifierIncomplete(t, semantic.ExpressionIncomplete, semantic.Expression != nil, semantic.Warnings)
			}
			assertNoSemanticCaseModifierArtifacts(t, semantic)

			for name, value := range map[string]any{"parse": parsed, "semantic": semantic} {
				encoded, err := json.Marshal(value)
				if err != nil {
					t.Fatal(err)
				}
				if test.name != "subsearch" && strings.Contains(string(encoded), `"expression":{`) {
					t.Fatalf("%s JSON published a complete expression: %s", name, string(encoded))
				}
			}
		})
	}
}

func TestCaseModifierDoesNotSuppressUnrelatedPredicates(t *testing.T) {
	for _, analyze := range []func(string) ([]Condition, bool, *ConditionExpression, []string){
		func(q string) ([]Condition, bool, *ConditionExpression, []string) {
			r := ExtractConditions(q)
			return r.Conditions, r.ExpressionIncomplete, r.Expression, r.Warnings
		},
		func(q string) ([]Condition, bool, *ConditionExpression, []string) {
			r := AnalyzeQuery(q)
			return r.Conditions, r.ExpressionIncomplete, nil, r.Warnings
		},
	} {
		conditions, incomplete, expression, warnings := analyze(`search host=CASE(LOCALHOST) OR status=200 | search source=api`)
		assertCaseModifierIncomplete(t, incomplete, expression != nil, warnings)
		if !hasSearchCondition(conditions, "status", "200") || !hasSearchCondition(conditions, "source", "api") {
			t.Fatalf("unrelated search predicates were lost: %#v", conditions)
		}
		if hasSearchCondition(conditions, "host", "CASE") || hasSearchCondition(conditions, "_raw", "LOCALHOST") {
			t.Fatalf("case-sensitive syntax became fabricated predicates: %#v", conditions)
		}
	}
}

func TestCaseSensitiveSearchModifierControlsRemainSupported(t *testing.T) {
	controls := []string{
		`search host=CASE`,
		`search host="CASE(LOCALHOST)"`,
		`| eval result=case(status=1, "yes", true(), "no")`,
		`| where case(status=1, true(), false())`,
		`search host=foo | search source=CASE`,
	}
	for _, query := range controls {
		t.Run(query, func(t *testing.T) {
			for name, result := range map[string]struct {
				incomplete bool
				warnings   []string
			}{
				"extract": {ExtractConditions(query).ExpressionIncomplete, ExtractConditions(query).Warnings},
				"analyze": {AnalyzeQuery(query).ExpressionIncomplete, AnalyzeQuery(query).Warnings},
			} {
				if result.incomplete || containsSearchDirectiveWarning(result.warnings) {
					t.Fatalf("%s control was treated as a case-sensitive search modifier: %#v", name, result)
				}
			}
		})
	}
}

func TestCaseSensitiveSearchModifierScannerHonorsCancellationAndWorkBudget(t *testing.T) {
	query := `search host=CASE(LOCALHOST)`
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if result := ExtractConditionsContext(ctx, query); len(result.Errors) == 0 || len(result.Conditions) != 0 {
		t.Fatalf("canceled extraction returned partial output: %#v", result)
	}
	if result := AnalyzeQueryContext(ctx, query); len(result.Errors) == 0 || len(result.Conditions) != 0 {
		t.Fatalf("canceled analysis returned partial output: %#v", result)
	}
	limits := defaultParseLimits()
	limits.maxWork = 100
	if result := extractConditionsContext(context.Background(), query, limits); !containsErrorSubstring(result.Errors, "work budget") || len(result.Conditions) != 0 {
		t.Fatalf("work-limited extraction returned partial output: %#v", result)
	}
	if result := analyzeQueryContext(context.Background(), query, limits); !containsErrorSubstring(result.Errors, "work budget") || len(result.Conditions) != 0 {
		t.Fatalf("work-limited analysis returned partial output: %#v", result)
	}
}

func assertCaseModifierIncomplete(t *testing.T, incomplete, hasExpression bool, warnings []string) {
	t.Helper()
	if !incomplete || hasExpression || !containsSearchDirectiveWarning(warnings) {
		t.Fatalf("expected an incomplete expression with an actionable warning: incomplete=%t expression=%t warnings=%v", incomplete, hasExpression, warnings)
	}
}

func containsSearchDirectiveWarning(warnings []string) bool {
	for _, warning := range warnings {
		if strings.Contains(warning, "CASE()/TERM() search directives cannot be represented") {
			return true
		}
	}
	return false
}

func assertNoCaseModifierArtifacts(t *testing.T, result *ParseResult) {
	t.Helper()
	if result == nil {
		return
	}
	for _, condition := range result.Conditions {
		if isCaseModifierArtifact(condition) {
			t.Fatalf("case-sensitive syntax became a predicate: %#v", condition)
		}
	}
	for _, child := range result.Subsearches {
		assertNoCaseModifierArtifacts(t, child)
	}
	for _, join := range result.Joins {
		assertNoCaseModifierArtifacts(t, join.Subsearch)
	}
}

func assertNoSemanticCaseModifierArtifacts(t *testing.T, result *SemanticQuery) {
	t.Helper()
	if result == nil {
		return
	}
	for _, condition := range result.Conditions {
		if isCaseModifierArtifact(condition) {
			t.Fatalf("case-sensitive syntax became a semantic predicate: %#v", condition)
		}
	}
	for _, child := range result.Subsearches {
		assertNoSemanticCaseModifierArtifacts(t, child)
	}
	for _, join := range result.Joins {
		assertNoSemanticCaseModifierArtifacts(t, join.Subquery)
	}
}

func isCaseModifierArtifact(condition Condition) bool {
	if strings.EqualFold(condition.Field, "host") && strings.EqualFold(condition.Value, "CASE") {
		return true
	}
	return condition.Field == "_raw" && condition.RHS != nil &&
		(strings.EqualFold(condition.RHS.Value, "LOCALHOST") || strings.EqualFold(condition.RHS.Value, "LOCAL*"))
}

func containsErrorSubstring(errors []string, substring string) bool {
	for _, err := range errors {
		if strings.Contains(err, substring) {
			return true
		}
	}
	return false
}

func hasSearchCondition(conditions []Condition, field, value string) bool {
	for _, condition := range conditions {
		if condition.Field == field && condition.Value == value && condition.Context == PredicateSearch {
			return true
		}
	}
	return false
}

package spl

import (
	"context"
	"testing"
)

// SPL search quotes expand \| to a literal pipe, preserving command boundaries.
// https://help.splunk.com/en/splunk-enterprise/search/spl-search-reference/9.3/search-commands/search
func TestQuotedEscapedPipeOperands(t *testing.T) {
	for _, tc := range []struct {
		query, field, source, want string
		list                       bool
	}{
		{`search message="a\|b" | where status=200`, "message", `"a\|b"`, `a|b`, false},
		{`search "a\|b" | where status=200`, "_raw", `"a\|b"`, `a|b`, false},
		{`search message IN ("a\|b", "other") | where status=200`, "message", `"a\|b"`, `a|b`, true},
		{`search message="a|b" | where status=200`, "message", `"a|b"`, `a|b`, false},
		{`search message="a\\|b" | where status=200`, "message", `"a\\|b"`, `a\|b`, false},
		{`search message="a\sb" | where status=200`, "message", `"a\sb"`, `a\sb`, false},
		{`search "a\\|b" | where status=200`, "_raw", `"a\\|b"`, `a\|b`, false},
		{`search "a\sb" | where status=200`, "_raw", `"a\sb"`, `a\sb`, false},
	} {
		t.Run(tc.query, func(t *testing.T) {
			for name, r := range map[string]*ParseResult{"direct": ExtractConditions(tc.query), "context": ExtractConditionsContext(context.Background(), tc.query)} {
				checkEscapedPipeCondition(t, name, r.Conditions, r.Errors, r.ExpressionIncomplete, tc.field, tc.source, tc.want, tc.list)
			}
			for name, r := range map[string]*SemanticQuery{"semantic": AnalyzeQuery(tc.query), "semantic-context": AnalyzeQueryContext(context.Background(), tc.query)} {
				checkEscapedPipeCondition(t, name, r.Conditions, r.Errors, r.ExpressionIncomplete, tc.field, tc.source, tc.want, tc.list)
			}
		})
	}
}

func checkEscapedPipeCondition(t *testing.T, api string, conditions []Condition, errors []string, incomplete bool, field, source, want string, list bool) {
	t.Helper()
	if len(errors) != 0 || incomplete || len(conditions) != 2 || conditions[0].Field != field || conditions[1].Field != "status" || conditions[1].PipeStage != 1 {
		t.Fatalf("%s boundary/conditions: errors=%v incomplete=%v conditions=%+v", api, errors, incomplete, conditions)
	}
	rhs := conditions[0].RHS
	if rhs == nil {
		t.Fatalf("%s missing RHS", api)
	}
	if list {
		if len(rhs.Items) != 2 {
			t.Fatalf("%s list=%+v", api, rhs)
		}
		rhs = &rhs.Items[0]
	}
	if rhs.Source != source || rhs.Value != want {
		t.Errorf("%s RHS=%+v want source=%q value=%q", api, rhs, source, want)
	}
}

func TestQuotedEscapedPipeSubsearch(t *testing.T) {
	for name, result := range map[string]*SemanticQuery{"direct": AnalyzeQuery(`index=main | append [search message="a\|b" | where status=200]`), "context": AnalyzeQueryContext(context.Background(), `index=main | append [search message="a\|b" | where status=200]`)} {
		if len(result.Errors) != 0 || len(result.Joins) != 1 || result.Joins[0].Subquery == nil {
			t.Fatalf("%s missing subquery: %+v", name, result)
		}
		child := result.Joins[0].Subquery
		checkEscapedPipeCondition(t, name, child.Conditions, child.Errors, child.ExpressionIncomplete, "message", `"a\|b"`, "a|b", false)
	}
}

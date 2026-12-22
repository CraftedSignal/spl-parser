package spl

import (
	"context"
	"fmt"
	"testing"
)

// Frozen before production. Missing guard support, partial decoding, joined
// trivia, count bypass, invented wildcard aliases/bindings, lost authored/child
// ownership and partial resource output are independent failure modes. The SPL1
// documented stage establishes syntax; projection opacity is our bounded model.
// https://help.splunk.com/en/splunk-enterprise/search/spl-search-reference/10.6/search-commands/rename
func TestRenameHyphenWildcardAuthored(t *testing.T) {
	for _, tc := range []struct{ stage, source, destination string }{
		{"rename price-a*price-b AS price-a*Newprice-b", "price-a*price-b", "price-a*Newprice-b"},
		// Root-promoted historical unsupported-only control, not vendor execution.
		{"rename pre-mid*mid*post AS out*tail*end", "pre-mid*mid*post", "out*tail*end"},
		{"rename _pre1-mid2*_post3-part4 AS _out1-part2*_end3-part4", "_pre1-mid2*_post3-part4", "_out1-part2*_end3-part4"},
		{"rename price-aa-bb*price-cc-dd AS outpart-aa-bb*lastpart-cc-dd", "price-aa-bb*price-cc-dd", "outpart-aa-bb*lastpart-cc-dd"},
		{"rename pre*mid*post AS outpart-aa*tailpart-bb*endpart-cc", "pre*mid*post", "outpart-aa*tailpart-bb*endpart-cc"},
		{"ReNaMe price-a*price-b\tas\tprice-a*Newprice-b", "price-a*price-b", "price-a*Newprice-b"},
	} {
		t.Run(tc.stage, func(t *testing.T) {
			// This shared helper collects native, classifiers and all public JSON
			// views before its native structural checks can terminate the subtest.
			checkRenameMiddleWildcardAuthored(t, tc.stage, tc.source, tc.destination)
			checkRenameHyphenWildcardAliases(t, "index=x | "+tc.stage)
		})
	}
}

func checkRenameHyphenWildcardAliases(t *testing.T, query string) {
	t.Helper()
	for api, aliases := range map[string]map[string]string{
		"extract":         ExtractConditions(query).FieldAliases,
		"extract context": ExtractConditionsContext(context.Background(), query).FieldAliases,
		"analyze":         AnalyzeQuery(query).FieldAliases,
		"analyze context": AnalyzeQueryContext(context.Background(), query).FieldAliases,
	} {
		if len(aliases) != 0 {
			t.Errorf("%s fabricated wildcard aliases: %v", api, aliases)
		}
	}
}

func TestRenameHyphenWildcardCountFinite(t *testing.T) {
	// Independent literal fixture indices state authored counts, never decoder output.
	sources := []string{"prepart-aa", "prepart-aa*midpart-bb", "prepart-aa*midpart-bb*postpart-cc", "prepart-aa*midpart-bb*postpart-cc*lastpart-dd"}
	destinations := []string{"outpart-aa", "outpart-aa*tailpart-bb", "outpart-aa*tailpart-bb*endpart-cc", "outpart-aa*tailpart-bb*endpart-cc*finalpart-dd"}
	for i, source := range sources {
		for j, destination := range destinations {
			stage := "rename " + source + " AS " + destination
			t.Run(fmt.Sprintf("%d_%d", i, j), func(t *testing.T) {
				checkRenameWildcardQuery(t, "index=x | "+stage, stage, i != j, i != 0 || j != 0)
			})
		}
	}
}

func TestRenameHyphenWildcardCountAndPairs(t *testing.T) {
	for _, tc := range []struct {
		stage   string
		invalid bool
	}{
		{"rename price-a*price-b AS renamed", true},
		{"rename price-a*price-b AS price-a*Newprice-b foo*bar AS baz*qux", false},
		{"rename price-a*price-b AS price-a*Newprice-b, foo AS bar", false},
		{"rename price-a*price-b AS renamed, A AS B A AS C", true},
		{"rename price-a*price-b AS price-a*Newprice-b foo-aa*bar-bb*baz-cc AS qux-aa*end-bb", true},
	} {
		t.Run(tc.stage, func(t *testing.T) {
			checkRenameWildcardQuery(t, "index=x | "+tc.stage, tc.stage, tc.invalid, true)
		})
	}
}

func TestRenameHyphenWildcardExcludedAndGaps(t *testing.T) {
	// Conservative unsupported-arm controls, not vendor-invalidity statements.
	for _, operand := range []string{
		"price -a*price-b", "price- a*price-b", "price-a *price-b", "price-a* price-b",
		"price-```comment```a*price-b", "price-\na*price-b", "price-\\\na*price-b", "price-\u00a0a*price-b",
		"price--a*price-b", "-price-a*price-b", "price-a-*price-b", "price-2*price-b",
		"price-é*price-b", "price.a*price-b", "price::a*price-b", "price\\a*price-b",
	} {
		t.Run(operand, func(t *testing.T) {
			query := "index=x | rename " + operand + " AS outpart-aa*tailpart-bb"
			if errors := transactionNativeErrors(query); len(errors) == 0 {
				t.Error("unsupported operand accepted natively")
			}
			assertClassifierSyntaxFailure(t, query)
			for api, v := range statsAliasViews(t, query) {
				if !v.ExpressionIncomplete || len(v.Expression) != 0 || v.Dataflow != nil {
					t.Errorf("%s unsupported operand became authoritative: %+v", api, v)
				}
			}
		})
	}
}

func TestRenameHyphenWildcardOwnedChildren(t *testing.T) {
	for _, tc := range []struct {
		stage   string
		invalid bool
	}{
		{"rename price-a*price-b AS price-a*Newprice-b", false},
		{"rename price-a*price-b AS renamed", true},
	} {
		checkRenameMiddleWildcardOwnedChildren(t, tc.stage, tc.invalid)
	}
}

func TestRenameHyphenWildcardResources(t *testing.T) {
	// Early cancellation/work rejection does not establish guard-phase execution.
	checkRenameMiddleWildcardResources(t, "index=x | rename price-a*price-b AS price-a*Newprice-b")
}

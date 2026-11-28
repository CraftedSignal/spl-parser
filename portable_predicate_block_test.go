package spl

import (
	"strings"
	"testing"
)

func TestSPLParenthesizedPredicateBlocksIgnoreNonPredicates(t *testing.T) {
	conditions := extractParenthesizedPredicateBlockConditions(`metadata type=hosts (not a predicate) (user="alice" OR status=404)`, 6, nil)

	requireSPLCondition(t, conditions, "user", "=", "alice", false)
	status := requireSPLCondition(t, conditions, "status", "=", "404", false)
	if status.LogicalOp != "OR" {
		t.Fatalf("status logical op = %q, want OR", status.LogicalOp)
	}
}

func TestSPLEmbeddedPredicateBareFallback(t *testing.T) {
	conditions := extractEmbeddedPredicateConditions(`user="alice" OR status=404`, 7, nil)

	requireSPLCondition(t, conditions, "user", "=", "alice", false)
	status := requireSPLCondition(t, conditions, "status", "=", "404", false)
	if status.PipeStage != 7 {
		t.Fatalf("fallback predicate stage = %d, want 7", status.PipeStage)
	}
}

func TestSPLPortablePredicatesStripSubsearchesButKeepQuotedBrackets(t *testing.T) {
	conditions := extractPortablePredicatesFromText(`message="[ user=\"not-subsearch\" ]" [ search user="sub" ] user="main"`, 8, nil)

	requireSPLCondition(t, conditions, "message", "=", `[ user="not-subsearch" ]`, false)
	requireSPLCondition(t, conditions, "user", "=", "main", false)
	for _, condition := range conditions {
		if condition.Field == "user" && condition.Value == "sub" {
			t.Fatalf("subsearch predicate leaked into outer predicates: %#v", conditions)
		}
	}
}

func TestSPLPortablePredicatesKeepOuterConditionsAfterQuotedSubsearchBracket(t *testing.T) {
	query := "main=1 [ search note=\"]\" `opaque ] macro` | where secret=1 ] user=\"real\""
	conditions := extractPortablePredicatesFromText(query, 0, nil)

	requireSPLCondition(t, conditions, "main", "=", "1", false)
	requireSPLCondition(t, conditions, "user", "=", "real", false)
	for _, condition := range conditions {
		if condition.Field == "secret" {
			t.Fatalf("subsearch predicate leaked into outer predicates: %#v", conditions)
		}
	}
	result := ExtractConditions(query)
	requireSPLCondition(t, result.Conditions, "user", "=", "real", false)
}

func TestSPLPortableComparisonExtendsBalancedParenthesizedValue(t *testing.T) {
	text := `image=("cmd.exe", if(process=="pwsh","powershell.exe","pwsh.exe")) user="alice"`
	match := portableComparisonPattern.FindStringSubmatchIndex(text)
	if match == nil {
		t.Fatalf("portable comparison did not match %q", text)
	}

	got := portableComparisonMatch(text, match, 9)
	wantEnd := strings.Index(text, ` user=`)
	if got.end != wantEnd {
		t.Fatalf("portableComparisonMatch end = %d, want %d for %#v", got.end, wantEnd, got)
	}
	if got.cond.Field != "image" || got.cond.Operator != "=" || got.cond.Value != "cmd.exe" || got.cond.PipeStage != 9 {
		t.Fatalf("portableComparisonMatch condition = %#v", got.cond)
	}
	if len(got.cond.Alternatives) != 2 || !strings.Contains(got.cond.Alternatives[1], "powershell.exe") {
		t.Fatalf("balanced alternatives not preserved: %#v", got.cond.Alternatives)
	}
}

func TestSPLPortableNegationNestedGroupAndBounds(t *testing.T) {
	text := `NOT (foo="x" AND (bar="y") baz="z")`
	if !portableNegatedAt(text, strings.Index(text, "baz"), false) {
		t.Fatalf("nested NOT group did not apply to baz")
	}
	if !portableNegatedAt("x", 99, true) {
		t.Fatalf("explicit negation should invert false context even when start is out of range")
	}
	if hasWordAt("NO", 0, "NOT") || hasWordAt("NOT", -1, "NOT") {
		t.Fatalf("hasWordAt accepted out-of-range word")
	}
}

func TestSPLPortableNegationDoesNotTreatUnicodeWordSuffixAsNOT(t *testing.T) {
	for _, text := range []string{
		`caféNOT (foo="x")`,
		"cafe\u0301NOT (foo=\"x\")",
	} {
		if portableNegatedAt(text, strings.Index(text, "foo"), false) {
			t.Errorf("NOT suffix inside Unicode word unexpectedly negated the group in %q", text)
		}
	}
	if hasWordAt("NOTé", 0, "NOT") || hasWordAt("NOT\u0301", 0, "NOT") {
		t.Fatal("NOT followed by a Unicode word character was treated as a keyword")
	}
}

func TestSPLUnicodeSearchTermDoesNotNegateFollowingGroup(t *testing.T) {
	text := `caféNOT (foo="x")`
	result := ExtractConditions(text)
	if len(result.Errors) != 0 || len(result.Conditions) != 1 {
		t.Fatalf("conditions=%+v errors=%q", result.Conditions, result.Errors)
	}
	if result.Conditions[0].Field != "foo" || result.Conditions[0].Negated {
		t.Fatalf("condition = %+v, want non-negated foo condition", result.Conditions[0])
	}
}

func TestDatasetPowerQueryFunctionValueIgnoresTripleBacktickComment(t *testing.T) {
	query := "| dataset account=xdr method=powerquery search=\"| where user=if(size>5 ``` comment ) inside ```, \\\"big\\\", \\\"small\\\")\""
	result := ExtractConditions(query)
	if len(result.Errors) != 0 {
		t.Fatalf("unexpected parse errors: %v", result.Errors)
	}
	var userConditions []Condition
	for _, condition := range result.Conditions {
		if condition.Field == "user" {
			userConditions = append(userConditions, condition)
		}
	}
	if len(userConditions) != 1 {
		t.Fatalf("expected one user condition, got %+v", userConditions)
	}
	if value := userConditions[0].Value; !strings.HasPrefix(value, "if(") || !strings.Contains(value, `"small"`) || !strings.HasSuffix(value, ")") || strings.Contains(value, "comment") {
		t.Fatalf("function value was truncated or retained comment text: %q", value)
	}
}

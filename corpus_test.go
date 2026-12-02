package spl

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
	"testing"
)

// QueryEntry represents a single query from the corpus
type QueryEntry struct {
	Source string `json:"source"`
	Name   string `json:"name"`
	Query  string `json:"query"`
}

// TestCorpus tests the SPL parser against the corpus of real-world queries.
// Distinguishes between:
// - success: conditions extracted with no errors
// - partial: conditions extracted but with errors
// - no_conditions: parsed cleanly but no filterable conditions (e.g., generating commands)
// - failed: parse errors and no conditions (real parser failure)
// - panic: parser crash
func TestCorpus(t *testing.T) {
	corpusPath := "testdata/corpus.json"

	// Check if corpus exists
	if _, err := os.Stat(corpusPath); os.IsNotExist(err) {
		t.Skip("Corpus not available at testdata/corpus.json")
	}

	// Load corpus
	data, err := os.ReadFile(corpusPath)
	if err != nil {
		t.Fatalf("Failed to read corpus: %v", err)
	}

	var queries []QueryEntry
	if err := json.Unmarshal(data, &queries); err != nil {
		t.Fatalf("Failed to parse corpus: %v", err)
	}

	t.Logf("Loaded %d queries from corpus", len(queries))

	var success, partial, noConditions, failed, panics int

	for _, q := range queries {
		func() {
			defer func() {
				if r := recover(); r != nil {
					panics++
					t.Logf("PANIC on %s: %v", q.Name, r)
				}
			}()

			result := ExtractConditions(q.Query)

			if len(result.Conditions) > 0 && len(result.Errors) == 0 {
				success++
			} else if len(result.Conditions) > 0 {
				partial++
			} else if len(result.Errors) > 0 {
				failed++
				t.Logf("FAILED: %s — %v", q.Name, result.Errors)
			} else {
				// Parsed cleanly but no conditions — not a parser failure
				noConditions++
			}
		}()
	}

	total := len(queries)
	testable := success + partial + failed + panics // excludes no-condition queries
	t.Logf("Results: success=%d, partial=%d, no_conditions=%d, failed=%d, panics=%d (total=%d)",
		success, partial, noConditions, failed, panics, total)
	if testable > 0 {
		parseRate := float64(success+partial) * 100 / float64(testable)
		t.Logf("Parse rate (of testable queries): %.1f%%", parseRate)
	}

	if panics > 0 {
		t.Errorf("Parser panicked on %d queries!", panics)
	}

	if failed > 0 {
		t.Errorf("Parser failed on %d queries with errors", failed)
	}
}

// BenchmarkCorpus benchmarks parsing speed on the corpus
func BenchmarkCorpus(b *testing.B) {
	corpusPath := "testdata/corpus.json"

	if _, err := os.Stat(corpusPath); os.IsNotExist(err) {
		b.Skip("Corpus not available")
	}

	data, err := os.ReadFile(corpusPath)
	if err != nil {
		b.Fatalf("Failed to read corpus: %v", err)
	}

	var queries []QueryEntry
	if err := json.Unmarshal(data, &queries); err != nil {
		b.Fatalf("Failed to parse corpus: %v", err)
	}

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		for _, q := range queries {
			_ = ExtractConditions(q.Query)
		}
	}
}

type corpusPredicateExpectation struct {
	field        string
	operator     string
	value        string
	negated      bool
	logicalOp    string
	context      PredicateContext
	alternatives []string
}

// TestRealWorldCorpusPredicateSemantics pins a small set of predicates from
// representative checked-in detections. These expectations are written from
// the SPL source, not generated from the parser's output.
func TestRealWorldCorpusPredicateSemantics(t *testing.T) {
	cases := []struct {
		name string
		want []corpusPredicateExpectation
	}{
		{
			name: "successful_logons",
			want: []corpusPredicateExpectation{
				{field: "index", operator: "=", value: "windows", logicalOp: "AND", context: PredicateSearch},
				{field: "source", operator: "=", value: "WinEventLog:security", logicalOp: "AND", context: PredicateSearch},
				{field: "EventCode", operator: "=", value: "4624", logicalOp: "AND", context: PredicateSearch},
				{field: "Logon_Type", operator: "in", value: "2", logicalOp: "AND", context: PredicateSearch, alternatives: []string{"2", "7", "10", "11"}},
				{field: "user", operator: "in", value: "DWM-*", negated: true, logicalOp: "AND", context: PredicateSearch, alternatives: []string{"DWM-*", "UMFD-*"}},
			},
		},
		{
			name: "pass_the_hash",
			want: []corpusPredicateExpectation{
				{field: "index", operator: "=", value: "windows", logicalOp: "AND", context: PredicateSearch},
				{field: "EventCode", operator: "=", value: "4624", logicalOp: "AND", context: PredicateSearch},
				{field: "Logon_Type", operator: "=", value: "3", logicalOp: "AND", context: PredicateSearch},
				{field: "EventCode", operator: "=", value: "4625", logicalOp: "OR", context: PredicateSearch},
				{field: "Logon_Type", operator: "=", value: "3", logicalOp: "AND", context: PredicateSearch},
				{field: "Authentication_Package", operator: "=", value: "NTLM", logicalOp: "AND", context: PredicateSearch},
				{field: "Account_Domain", operator: "=", value: "YOURDOMAIN", negated: true, logicalOp: "AND", context: PredicateSearch},
				{field: "Account_Name", operator: "=", value: "ANONYMOUS LOGON", negated: true, logicalOp: "AND", context: PredicateSearch},
			},
		},
		{
			name: "dns_tunneling",
			want: []corpusPredicateExpectation{
				{field: "index", operator: "=", value: "dns", logicalOp: "AND", context: PredicateSearch},
				{field: "sourcetype", operator: "=", value: "stream:dns", logicalOp: "AND", context: PredicateSearch},
				{field: "query_len", operator: ">", value: "50", logicalOp: "AND", context: PredicateEval},
				{field: "count", operator: ">", value: "100", logicalOp: "AND", context: PredicateEval},
				{field: "avg_len", operator: ">", value: "40", logicalOp: "AND", context: PredicateEval},
			},
		},
		{
			name: "passwords_as_usernames",
			want: []corpusPredicateExpectation{
				{field: "index", operator: "=", value: "windows", logicalOp: "AND", context: PredicateSearch},
				{field: "source", operator: "=", value: "WinEventLog:Security", logicalOp: "AND", context: PredicateSearch},
				{field: "TaskCategory", operator: "=", value: "Logon", logicalOp: "AND", context: PredicateSearch},
				{field: "Keywords", operator: "=", value: "Audit Failure", logicalOp: "AND", context: PredicateSearch},
				{field: "password", operator: "=", value: "Yes", logicalOp: "AND", context: PredicateSearch},
			},
		},
	}

	corpus := loadCorpusForSemanticTest(t)
	byName := make(map[string]QueryEntry, len(corpus))
	for _, entry := range corpus {
		if _, duplicate := byName[entry.Name]; duplicate {
			t.Fatalf("corpus contains duplicate query name %q", entry.Name)
		}
		byName[entry.Name] = entry
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entry, ok := byName[tc.name]
			if !ok {
				t.Fatalf("corpus query %q is missing", tc.name)
			}
			result := ExtractConditions(entry.Query)
			if len(result.Errors) != 0 {
				t.Fatalf("corpus query %q returned errors: %v", tc.name, result.Errors)
			}
			if !corpusPredicatesMatch(result.Conditions, tc.want) {
				t.Fatalf("%s predicates differ from source expectations\n got: %s\nwant: %s", tc.name, describeCorpusPredicates(result.Conditions), describeCorpusExpectations(tc.want))
			}
			if tc.name == "pass_the_hash" {
				assertPassTheHashExpressionTree(t, result.Expression, result.Conditions)
			}
		})
	}
}

func TestCorpusPredicateComparatorRejectsMixedConnectorReordering(t *testing.T) {
	want := []corpusPredicateExpectation{
		{field: "EventCode", operator: "=", value: "4624", logicalOp: "AND", context: PredicateSearch},
		{field: "Logon_Type", operator: "=", value: "3", logicalOp: "AND", context: PredicateSearch},
		{field: "EventCode", operator: "=", value: "4625", logicalOp: "OR", context: PredicateSearch},
		{field: "Logon_Type", operator: "=", value: "3", logicalOp: "AND", context: PredicateSearch},
	}
	got := []Condition{
		{Field: "EventCode", Operator: "=", Value: "4624", LogicalOp: "AND", Context: PredicateSearch},
		{Field: "Logon_Type", Operator: "=", Value: "3", LogicalOp: "AND", Context: PredicateSearch},
		{Field: "EventCode", Operator: "=", Value: "4625", LogicalOp: "OR", Context: PredicateSearch},
		{Field: "Logon_Type", Operator: "=", Value: "3", LogicalOp: "AND", Context: PredicateSearch},
	}
	if !corpusPredicatesMatch(got, want) {
		t.Fatal("comparator rejected matching mixed AND/OR stream")
	}
	// This moves the OR-linked predicate before the second conjunct. The same
	// predicates remain, but the ordered Boolean stream now has different
	// semantics and must not compare equal.
	reordered := []Condition{got[0], got[2], got[1], got[3]}
	if corpusPredicatesMatch(reordered, want) {
		t.Fatal("comparator accepted a mixed AND/OR reordering")
	}
}

func assertPassTheHashExpressionTree(t *testing.T, expression *ConditionExpression, conditions []Condition) {
	t.Helper()
	if expression == nil || expression.Operator != BooleanAnd || len(expression.Children) != 5 {
		t.Fatalf("pass_the_hash expression root = %+v, want AND with five children", expression)
	}
	orGroup := expression.Children[1]
	if orGroup.Operator != BooleanOr || len(orGroup.Children) != 2 {
		t.Fatalf("pass_the_hash event-code group = %+v, want OR with two branches", orGroup)
	}
	wantBranches := [][]struct{ field, value string }{
		{{field: "EventCode", value: "4624"}, {field: "Logon_Type", value: "3"}},
		{{field: "EventCode", value: "4625"}, {field: "Logon_Type", value: "3"}},
	}
	for branchIndex, branch := range orGroup.Children {
		if branch.Operator != BooleanAnd || len(branch.Children) != 2 {
			t.Fatalf("pass_the_hash OR branch %d = %+v, want AND with two predicates", branchIndex, branch)
		}
		for predicateIndex, leaf := range branch.Children {
			if leaf.Operator != BooleanCondition || leaf.ConditionIndex < 0 || leaf.ConditionIndex >= len(conditions) {
				t.Fatalf("pass_the_hash branch %d predicate %d is not a valid condition leaf: %+v", branchIndex, predicateIndex, leaf)
			}
			condition := conditions[leaf.ConditionIndex]
			want := wantBranches[branchIndex][predicateIndex]
			if condition.Field != want.field || condition.Value != want.value {
				t.Errorf("pass_the_hash branch %d predicate %d = %s=%s, want %s=%s", branchIndex, predicateIndex, condition.Field, condition.Value, want.field, want.value)
			}
		}
	}
}

func TestCorpusPredicateComparatorRejectsMissingAndChangedPredicates(t *testing.T) {
	want := []corpusPredicateExpectation{
		{field: "EventCode", operator: "=", value: "4624", logicalOp: "AND", context: PredicateSearch},
		{field: "Account_Name", operator: "=", value: "ANONYMOUS LOGON", negated: true, logicalOp: "AND", context: PredicateSearch},
	}
	got := []Condition{
		{Field: "EventCode", Operator: "=", Value: "4624", LogicalOp: "AND", Context: PredicateSearch},
		{Field: "Account_Name", Operator: "=", Value: "ANONYMOUS LOGON", Negated: true, LogicalOp: "AND", Context: PredicateSearch},
	}
	if !corpusPredicatesMatch(got, want) {
		t.Fatal("comparator rejected matching predicates")
	}
	if corpusPredicatesMatch(got[:1], want) {
		t.Fatal("comparator accepted a missing predicate")
	}
	changed := append([]Condition(nil), got...)
	changed[1].Negated = false
	if corpusPredicatesMatch(changed, want) {
		t.Fatal("comparator accepted a changed negation")
	}
}

func loadCorpusForSemanticTest(t *testing.T) []QueryEntry {
	t.Helper()
	data, err := os.ReadFile("testdata/corpus.json")
	if err != nil {
		t.Fatalf("read corpus: %v", err)
	}
	var entries []QueryEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		t.Fatalf("decode corpus: %v", err)
	}
	return entries
}

func corpusPredicatesMatch(got []Condition, want []corpusPredicateExpectation) bool {
	if len(got) != len(want) {
		return false
	}
	actual := make([]string, 0, len(got))
	for _, condition := range got {
		alternatives := append([]string(nil), condition.Alternatives...)
		actual = append(actual, corpusPredicateKey(condition.Field, condition.Operator, condition.Value, condition.Negated, condition.LogicalOp, condition.Context, alternatives))
	}
	expected := make([]string, 0, len(want))
	for _, condition := range want {
		expected = append(expected, corpusPredicateKey(condition.field, condition.operator, condition.value, condition.negated, condition.logicalOp, condition.context, condition.alternatives))
	}
	for i := range actual {
		if actual[i] != expected[i] {
			return false
		}
	}
	return true
}

func corpusPredicateKey(field, operator, value string, negated bool, logicalOp string, context PredicateContext, alternatives []string) string {
	values := append([]string(nil), alternatives...)
	sort.Strings(values)
	return strings.Join([]string{field, operator, value, strings.TrimSpace(strings.ToLower(logicalOp)), string(context), strings.Join(values, "\x1f"), string(rune(boolDigit(negated)))}, "\x00")
}

func boolDigit(value bool) int {
	if value {
		return 1
	}
	return 0
}

func describeCorpusPredicates(conditions []Condition) string {
	parts := make([]string, 0, len(conditions))
	for _, condition := range conditions {
		parts = append(parts, corpusPredicateKey(condition.Field, condition.Operator, condition.Value, condition.Negated, condition.LogicalOp, condition.Context, condition.Alternatives))
	}
	sort.Strings(parts)
	return strings.Join(parts, "\n")
}

func describeCorpusExpectations(conditions []corpusPredicateExpectation) string {
	parts := make([]string, 0, len(conditions))
	for _, condition := range conditions {
		parts = append(parts, corpusPredicateKey(condition.field, condition.operator, condition.value, condition.negated, condition.logicalOp, condition.context, condition.alternatives))
	}
	sort.Strings(parts)
	return strings.Join(parts, "\n")
}

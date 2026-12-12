package spl

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// This finite oracle does not parse the authored expressions or ask the
// production renderer for expected truth. Bit n is the expected result for
// assignment n, where a=1, b=2, c=4. All fields are present scalar strings.
// A grouping/negation bug, dropped predicate, mistyped literal, or a switch to
// case-insensitive/wildcard equality must fail this detector.
type splBooleanTemplate struct {
	name       string
	expression string
	fields     int
	negated    uint8 // independently authored leaf-negation bits
	truth      uint8 // independently hand-authored truth table
}

var splBooleanTemplates = []splBooleanTemplate{
	{"and", "({a} AND {b})", 2, 0, 0x88},
	{"or", "({a} OR {b})", 2, 0, 0xEE},
	{"and_or", "({a} AND ({b} OR {c}))", 3, 0, 0xA8},
	{"or_and", "(({a} AND {b}) OR {c})", 3, 0, 0xF8},
	{"not_or", "(NOT ({a} OR {b}))", 2, 3, 0x11},
	{"not_and", "(NOT ({a} AND {b}))", 2, 3, 0x77},
	{"leaf_not", "((NOT {a}) AND {b})", 2, 1, 0x44},
	{"double_not", "(NOT (NOT ({a} AND {b})))", 2, 0, 0x88},
	{"nested_not", "(NOT ({a} AND ((NOT {b}) OR {c})))", 3, 5, 0x5D},
	{"not_not_or", "(NOT ((NOT {a}) OR {b}))", 2, 2, 0x22},
}

// Syntax is limited to fixed safe names and double-quoted literals. These
// strings contain neither quotes nor backslashes; no arbitrary fuzz input is
// interpolated into SPL. The false witnesses are intentionally case-only or
// wildcard-looking near matches, rather than a generic unrelated value.
var splBooleanFieldSets = [][3]string{
	{"a", "b", "c"},
	{"field_a", "field_b", "field_c"},
	{"event.a", "event-b", "event c"},
}

var splBooleanLiteralPairs = [][2]string{
	{"Alpha", "alpha"},
	{"a*b?", "axxbq"},
	{"", "nonempty"},
	{"two words", "two  words"},
}

type splBooleanFixture struct {
	query              string
	template           splBooleanTemplate
	fields             [3]string
	values             [2]string // exact true and false event values
	searchHostOperator string    // nonempty selects the fixed SEARCH missing-field domain
}

func makeSPLBooleanFixture(template, fields, literal, format int) splBooleanFixture {
	fixture := splBooleanFixture{
		template: splBooleanTemplates[template],
		fields:   splBooleanFieldSets[fields],
		values:   splBooleanLiteralPairs[literal],
	}
	replacements := make([]string, 0, 6)
	for i, name := range fixture.fields {
		// Single quotes denote fields in eval/where, including punctuation.
		atom := "('" + name + "'=\"" + fixture.values[0] + "\")"
		replacements = append(replacements, "{"+string(rune('a'+i))+"}", atom)
	}
	expression := strings.NewReplacer(replacements...).Replace(fixture.template.expression)
	switch format {
	case 1:
		expression = strings.NewReplacer(" AND ", "\n AND\t", " OR ", "\tOR\n", "=", " = ").Replace(expression)
	case 2:
		expression = "((" + expression + "))"
	}
	fixture.query = "| where " + expression
	return fixture
}

// Validate the full authored predicate set before evaluating any expression.
// The field names are unique in this catalog, avoiding OR deduplication rules.
func checkSPLBooleanConditions(conditions []Condition, fixture splBooleanFixture) error {
	if len(conditions) != fixture.template.fields {
		return fmt.Errorf("predicate count = %d, want %d", len(conditions), fixture.template.fields)
	}
	seen := make(map[string]bool, len(conditions))
	for _, condition := range conditions {
		index := -1
		for i := 0; i < fixture.template.fields; i++ {
			if condition.Field == fixture.fields[i] {
				index = i
			}
		}
		if index < 0 || seen[condition.Field] {
			return fmt.Errorf("unexpected or duplicate predicate %q", condition.Field)
		}
		seen[condition.Field] = true
		operator, predicateContext := "=", PredicateEval
		if fixture.searchHostOperator != "" {
			predicateContext = PredicateSearch
			if index == 1 {
				operator = fixture.searchHostOperator
			}
		}
		if condition.Operator != operator || condition.Value != fixture.values[0] || condition.ValueReference != "" ||
			condition.Context != predicateContext || len(condition.Alternatives) != 0 || condition.IsComputed ||
			condition.Negated != (fixture.template.negated&(1<<index) != 0) {
			return fmt.Errorf("unexpected predicate: %+v", condition)
		}
		if condition.LHS == nil || condition.LHS.Kind != OperandField || condition.LHS.Value != condition.Field || len(condition.LHS.Items) != 0 ||
			condition.RHS == nil || condition.RHS.Kind != OperandString || condition.RHS.Value != fixture.values[0] || len(condition.RHS.Items) != 0 {
			return fmt.Errorf("unexpected typed operands: lhs=%+v rhs=%+v", condition.LHS, condition.RHS)
		}
	}
	return nil
}

func splBooleanLeafTruth(condition Condition, fixture splBooleanFixture) (uint8, error) {
	if fixture.searchHostOperator != "" {
		return splSearchMissingLeafTruth(condition)
	}
	field := -1
	for i := 0; i < fixture.template.fields; i++ {
		if fixture.fields[i] == condition.Field {
			field = i
		}
	}
	if field < 0 || condition.Operator != "=" {
		return 0, fmt.Errorf("unsupported predicate: %+v", condition)
	}
	var truth uint8
	for assignment := 0; assignment < 8; assignment++ {
		value := fixture.values[1]
		if assignment&(1<<field) != 0 {
			value = fixture.values[0]
		}
		matches := value == condition.Value // exact case-sensitive scalar equality
		if condition.Negated {
			matches = !matches
		}
		if matches {
			truth |= 1 << assignment
		}
	}
	return truth, nil
}

func splBooleanGroupTruth(operator BooleanOperator, children []uint8) (uint8, error) {
	if (operator != BooleanAnd && operator != BooleanOr) || len(children) < 2 {
		return 0, fmt.Errorf("unsupported operator/arity: %s/%d", operator, len(children))
	}
	truth := children[0]
	for _, child := range children[1:] {
		if operator == BooleanAnd {
			truth &= child
		} else {
			truth |= child
		}
	}
	return truth, nil
}

func checkSPLBooleanRaw(expression *ConditionExpression, conditions []Condition, fixture splBooleanFixture) error {
	if err := checkSPLBooleanConditions(conditions, fixture); err != nil {
		return err
	}
	seen := make([]int, len(conditions))
	nodes := 0
	var visit func(*ConditionExpression) (uint8, error)
	visit = func(node *ConditionExpression) (uint8, error) {
		nodes++
		if node == nil || nodes > 32 {
			return 0, fmt.Errorf("nil, cyclic, or oversized raw expression")
		}
		if node.Scalar != nil {
			return 0, fmt.Errorf("opaque raw scalar")
		}
		if node.Operator == BooleanCondition {
			if len(node.Children) != 0 || node.ConditionIndex < 0 || node.ConditionIndex >= len(conditions) {
				return 0, fmt.Errorf("invalid raw condition leaf")
			}
			seen[node.ConditionIndex]++
			return splBooleanLeafTruth(conditions[node.ConditionIndex], fixture)
		}
		children := make([]uint8, 0, len(node.Children))
		for _, child := range node.Children {
			truth, err := visit(child) // validate every child; never short-circuit
			if err != nil {
				return 0, err
			}
			children = append(children, truth)
		}
		return splBooleanGroupTruth(node.Operator, children)
	}
	truth, err := visit(expression)
	return checkSPLBooleanTruth(truth, err, seen, fixture.template.truth)
}

func checkSPLBooleanSemantic(expression *SemanticExpression, conditions []Condition, fixture splBooleanFixture) error {
	if err := checkSPLBooleanConditions(conditions, fixture); err != nil {
		return err
	}
	seen := make([]int, len(conditions))
	nodes := 0
	var visit func(*SemanticExpression) (uint8, error)
	visit = func(node *SemanticExpression) (uint8, error) {
		nodes++
		if node == nil || nodes > 32 {
			return 0, fmt.Errorf("nil, cyclic, or oversized semantic expression")
		}
		if node.Scalar != nil {
			return 0, fmt.Errorf("opaque semantic scalar")
		}
		if node.Operator == BooleanCondition {
			if node.Condition == nil || len(node.Children) != 0 {
				return 0, fmt.Errorf("invalid semantic condition leaf")
			}
			for i := range conditions {
				if reflect.DeepEqual(*node.Condition, conditions[i]) {
					seen[i]++
					return splBooleanLeafTruth(*node.Condition, fixture)
				}
			}
			return 0, fmt.Errorf("semantic leaf does not match any flat predicate")
		}
		if node.Condition != nil {
			return 0, fmt.Errorf("semantic group carries a predicate")
		}
		children := make([]uint8, 0, len(node.Children))
		for _, child := range node.Children {
			truth, err := visit(child)
			if err != nil {
				return 0, err
			}
			children = append(children, truth)
		}
		return splBooleanGroupTruth(node.Operator, children)
	}
	truth, err := visit(expression)
	return checkSPLBooleanTruth(truth, err, seen, fixture.template.truth)
}

func checkSPLBooleanTruth(truth uint8, err error, seen []int, want uint8) error {
	if err != nil {
		return err
	}
	for i, count := range seen {
		if count != 1 {
			return fmt.Errorf("predicate %d referenced %d times, want exactly once", i, count)
		}
	}
	if truth != want {
		return fmt.Errorf("truth = 0x%02X, want 0x%02X", truth, want)
	}
	return nil
}

func assertSPLBooleanFixture(t *testing.T, fixture splBooleanFixture, contexts bool) {
	t.Helper()
	if len(fixture.query) > 4096 {
		t.Fatalf("query exceeds bounded domain: %d bytes", len(fixture.query))
	}
	checkRaw := func(name string, result *ParseResult) {
		t.Helper()
		if result == nil {
			t.Fatalf("%s returned nil", name)
		}
		assertSPLCompletePredicate(t, name, result.Errors, result.Expression != nil, result.ExpressionIncomplete, result.Warnings)
		if err := checkSPLBooleanRaw(result.Expression, result.Conditions, fixture); err != nil {
			t.Fatalf("%s %q: %v", name, fixture.query, err)
		}
	}
	checkSemantic := func(name string, result *SemanticQuery) {
		t.Helper()
		if result == nil {
			t.Fatalf("%s returned nil", name)
		}
		assertSPLCompletePredicate(t, name, result.Errors, result.Expression != nil, result.ExpressionIncomplete, result.Warnings)
		if err := checkSPLBooleanSemantic(result.Expression, result.Conditions, fixture); err != nil {
			t.Fatalf("%s %q: %v", name, fixture.query, err)
		}
	}
	checkRaw("ExtractConditions", ExtractConditions(fixture.query))
	checkSemantic("AnalyzeQuery", AnalyzeQuery(fixture.query))
	if contexts {
		checkRaw("ExtractConditionsContext", ExtractConditionsContext(context.Background(), fixture.query))
		checkSemantic("AnalyzeQueryContext", AnalyzeQueryContext(context.Background(), fixture.query))
	}
}

func TestSPLBooleanConformance(t *testing.T) {
	for template := range splBooleanTemplates {
		for fields := range splBooleanFieldSets {
			for literal := range splBooleanLiteralPairs {
				for format := 0; format < 3; format++ {
					t.Run(fmt.Sprintf("%s/fields%d/literal%d/format%d", splBooleanTemplates[template].name, fields, literal, format), func(t *testing.T) {
						assertSPLBooleanFixture(t, makeSPLBooleanFixture(template, fields, literal, format), true)
					})
				}
			}
		}
	}
}

// Test the detector itself using real public results, including bad children
// after otherwise decisive leaves. A malformed branch must never be treated
// as false or hidden by Boolean short-circuiting.
func TestSPLBooleanOracleRejectsDamage(t *testing.T) {
	fixture := makeSPLBooleanFixture(2, 0, 0, 0)
	for name, damage := range map[string]func(*ParseResult){
		"nil_tree":        func(r *ParseResult) { r.Expression = nil },
		"nil_child":       func(r *ParseResult) { r.Expression.Children[1] = nil },
		"empty_group":     func(r *ParseResult) { r.Expression.Children = nil },
		"unary_group":     func(r *ParseResult) { r.Expression.Children = r.Expression.Children[:1] },
		"unknown_op":      func(r *ParseResult) { r.Expression.Operator = "xor" },
		"scalar_operator": func(r *ParseResult) { r.Expression.Children[1].Operator = BooleanScalar },
		"hidden_scalar":   func(r *ParseResult) { r.Expression.Children[1].Scalar = &ScalarPredicate{} },
		"negative_index":  func(r *ParseResult) { r.Expression.Children[0].ConditionIndex = -1 },
		"past_end_index":  func(r *ParseResult) { r.Expression.Children[0].ConditionIndex = len(r.Conditions) },
		"leaf_children": func(r *ParseResult) {
			r.Expression.Children[0].Children = []*ConditionExpression{r.Expression.Children[1]}
		},
		"cycle": func(r *ParseResult) { r.Expression.Children[1] = r.Expression },
		"orphan_and_duplicate": func(r *ParseResult) {
			r.Expression.Children[1].Children[1] = r.Expression.Children[1].Children[0]
		},
		"dropped_flat_predicate": func(r *ParseResult) { r.Conditions = r.Conditions[:2] },
		"extra_flat_predicate":   func(r *ParseResult) { r.Conditions = append(r.Conditions, r.Conditions[0]) },
		"literal_type":           func(r *ParseResult) { r.Conditions[0].RHS.Kind = OperandField },
		"literal_value":          func(r *ParseResult) { r.Conditions[0].Value = "alpha" },
		"leaf_negation":          func(r *ParseResult) { r.Conditions[0].Negated = true },
	} {
		t.Run("raw/"+name, func(t *testing.T) {
			result := ExtractConditions(fixture.query)
			if err := checkSPLBooleanRaw(result.Expression, result.Conditions, fixture); err != nil {
				t.Fatalf("undamaged result: %v", err)
			}
			damage(result)
			if err := checkSPLBooleanRaw(result.Expression, result.Conditions, fixture); err == nil {
				t.Fatal("detector accepted damaged raw result")
			}
		})
	}
	for name, damage := range map[string]func(*SemanticQuery){
		"nil_tree":        func(r *SemanticQuery) { r.Expression = nil },
		"nil_child":       func(r *SemanticQuery) { r.Expression.Children[1] = nil },
		"empty_group":     func(r *SemanticQuery) { r.Expression.Children = nil },
		"unary_group":     func(r *SemanticQuery) { r.Expression.Children = r.Expression.Children[:1] },
		"unknown_op":      func(r *SemanticQuery) { r.Expression.Operator = "xor" },
		"scalar_operator": func(r *SemanticQuery) { r.Expression.Children[1].Operator = BooleanScalar },
		"hidden_scalar":   func(r *SemanticQuery) { r.Expression.Children[1].Scalar = &ScalarPredicate{} },
		"nil_condition":   func(r *SemanticQuery) { r.Expression.Children[0].Condition = nil },
		"group_condition": func(r *SemanticQuery) { r.Expression.Condition = &r.Conditions[0] },
		"leaf_children": func(r *SemanticQuery) {
			r.Expression.Children[0].Children = []*SemanticExpression{r.Expression.Children[1]}
		},
		"cycle": func(r *SemanticQuery) { r.Expression.Children[1] = r.Expression },
		"orphan_and_duplicate": func(r *SemanticQuery) {
			r.Expression.Children[1].Children[1] = r.Expression.Children[1].Children[0]
		},
		"dropped_flat_predicate": func(r *SemanticQuery) { r.Conditions = r.Conditions[:2] },
		"extra_flat_predicate":   func(r *SemanticQuery) { r.Conditions = append(r.Conditions, r.Conditions[0]) },
		"literal_type":           func(r *SemanticQuery) { r.Expression.Children[0].Condition.RHS.Kind = OperandField },
		"literal_value":          func(r *SemanticQuery) { r.Expression.Children[0].Condition.Value = "alpha" },
		"leaf_negation":          func(r *SemanticQuery) { r.Expression.Children[0].Condition.Negated = true },
	} {
		t.Run("semantic/"+name, func(t *testing.T) {
			result := AnalyzeQuery(fixture.query)
			if err := checkSPLBooleanSemantic(result.Expression, result.Conditions, fixture); err != nil {
				t.Fatalf("undamaged result: %v", err)
			}
			damage(result)
			if err := checkSPLBooleanSemantic(result.Expression, result.Conditions, fixture); err == nil {
				t.Fatal("detector accepted damaged semantic result")
			}
		})
	}
}

func TestSPLBooleanOracleRejectsWrongMasks(t *testing.T) {
	for template := range splBooleanTemplates {
		fixture := makeSPLBooleanFixture(template, 0, 0, 0)
		t.Run(fixture.template.name, func(t *testing.T) {
			raw := ExtractConditions(fixture.query)
			semantic := AnalyzeQuery(fixture.query)
			fixture.template.truth ^= 1 // change exactly one assignment
			if err := checkSPLBooleanRaw(raw.Expression, raw.Conditions, fixture); err == nil || !strings.Contains(err.Error(), "truth =") {
				t.Fatalf("raw detector should reject the wrong truth mask: %v", err)
			}
			if err := checkSPLBooleanSemantic(semantic.Expression, semantic.Conditions, fixture); err == nil || !strings.Contains(err.Error(), "truth =") {
				t.Fatalf("semantic detector should reject the wrong truth mask: %v", err)
			}
		})
	}
	// These controls change only grouping/negation, retaining the same leaves.
	for _, pair := range [][2]int{{2, 3}, {4, 5}} {
		fixture := makeSPLBooleanFixture(pair[0], 0, 0, 0)
		fixture.template.truth = splBooleanTemplates[pair[1]].truth
		raw := ExtractConditions(fixture.query)
		semantic := AnalyzeQuery(fixture.query)
		if checkSPLBooleanRaw(raw.Expression, raw.Conditions, fixture) == nil ||
			checkSPLBooleanSemantic(semantic.Expression, semantic.Conditions, fixture) == nil {
			t.Fatalf("detector accepted grouping countercontrol %v", pair)
		}
	}
}

// Classic SPL SEARCH: NOT equality includes missing fields, whereas !=
// requires presence. This domain contains only exact scalar strings and map
// absence, not null, multivalue, numeric or computed values. Reference:
// https://help.splunk.com/en/splunk-cloud-platform/search/search-reference/10.6/search-commands/search
// (Using the NOT or != comparisons).
var splSearchMissingCases = []struct {
	name, predicate, operator string
	negated, truth            uint8
}{
	{"not_equal", `NOT host="alpha"`, "=", 2, 0x22},
	{"unequal", `host!="alpha"`, "!=", 0, 0x20},
}

// Bit n uses event n below. Each host state is paired with gate false/true;
// the missing state is map absence, never an empty string. The masks above
// are authored independently from the evaluator: only events 1 and 5 match
// guarded NOT equality, and only event 5 matches guarded inequality.
var splSearchMissingEvents = []map[string]string{
	{"gate": "beta"},
	{"gate": "alpha"},
	{"gate": "beta", "host": "alpha"},
	{"gate": "alpha", "host": "alpha"},
	{"gate": "beta", "host": "beta"},
	{"gate": "alpha", "host": "beta"},
}

func makeSPLSearchMissingFixture(test, placement int) splBooleanFixture {
	entry := splSearchMissingCases[test]
	return splBooleanFixture{
		query:              []string{"", "search ", "| search "}[placement] + `gate="alpha" ` + entry.predicate,
		template:           splBooleanTemplate{fields: 2, negated: entry.negated, truth: entry.truth},
		fields:             [3]string{"gate", "host"},
		values:             [2]string{"alpha", "beta"},
		searchHostOperator: entry.operator,
	}
}

func splSearchMissingLeafTruth(condition Condition) (uint8, error) {
	if (condition.Field != "gate" && condition.Field != "host") ||
		(condition.Operator != "=" && condition.Operator != "!=") ||
		condition.Value != "alpha" || condition.Context != PredicateSearch {
		return 0, fmt.Errorf("unsupported SEARCH predicate: %+v", condition)
	}
	var truth uint8
	for assignment, event := range splSearchMissingEvents {
		value, present := event[condition.Field]
		matches := present && value == condition.Value
		if condition.Operator == "!=" {
			matches = present && value != condition.Value
		}
		if condition.Negated {
			matches = !matches
		}
		if matches {
			truth |= 1 << assignment
		}
	}
	return truth, nil
}

// Collapsing != into NOT equality, losing search context or changing Boolean
// grouping must fail across extraction/analysis and both context APIs.
func TestSPLSearchMissingFieldConformance(t *testing.T) {
	for test, entry := range splSearchMissingCases {
		for placement := 0; placement < 3; placement++ {
			t.Run(fmt.Sprintf("%s/placement%d", entry.name, placement), func(t *testing.T) {
				assertSPLBooleanFixture(t, makeSPLSearchMissingFixture(test, placement), true)
			})
		}
	}
}

func TestSPLSearchMissingFieldOracleRejectsWrongMasks(t *testing.T) {
	for test, entry := range splSearchMissingCases {
		fixture := makeSPLSearchMissingFixture(test, 0)
		raw, semantic := ExtractConditions(fixture.query), AnalyzeQuery(fixture.query)
		fixture.template.truth = splSearchMissingCases[1-test].truth
		if err := checkSPLBooleanRaw(raw.Expression, raw.Conditions, fixture); err == nil || !strings.Contains(err.Error(), "truth =") {
			t.Fatalf("%s raw accepted swapped missing-field mask: %v", entry.name, err)
		}
		if err := checkSPLBooleanSemantic(semantic.Expression, semantic.Conditions, fixture); err == nil || !strings.Contains(err.Error(), "truth =") {
			t.Fatalf("%s semantic accepted swapped missing-field mask: %v", entry.name, err)
		}
	}
	// Allow the collapsed leaf's representation so rejection must come from
	// the independently authored truth mask, not the shape checks.
	fixture := makeSPLSearchMissingFixture(1, 0)
	fixture.searchHostOperator, fixture.template.negated = "=", 2
	collapsed := makeSPLSearchMissingFixture(0, 0)
	raw, semantic := ExtractConditions(collapsed.query), AnalyzeQuery(collapsed.query)
	if err := checkSPLBooleanRaw(raw.Expression, raw.Conditions, fixture); err == nil || !strings.Contains(err.Error(), "truth =") {
		t.Fatalf("raw accepted != collapsed into NOT equality: %v", err)
	}
	if err := checkSPLBooleanSemantic(semantic.Expression, semantic.Conditions, fixture); err == nil || !strings.Contains(err.Error(), "truth =") {
		t.Fatalf("semantic accepted != collapsed into NOT equality: %v", err)
	}
}

func TestSPLSearchMissingFieldOracleRejectsDamage(t *testing.T) {
	fixture := makeSPLSearchMissingFixture(1, 0)
	for name, damage := range map[string]func(*Condition){
		"operator":             func(c *Condition) { c.Operator = "=" },
		"unsupported_operator": func(c *Condition) { c.Operator = ">" },
		"negation":             func(c *Condition) { c.Negated = true },
		"context":              func(c *Condition) { c.Context = PredicateEval },
		"field":                func(c *Condition) { c.Field = "other" },
		"literal_type":         func(c *Condition) { c.RHS.Kind = OperandField },
		"literal_value":        func(c *Condition) { c.RHS.Value = "beta" },
	} {
		t.Run(name, func(t *testing.T) {
			raw, semantic := ExtractConditions(fixture.query), AnalyzeQuery(fixture.query)
			if err := checkSPLBooleanRaw(raw.Expression, raw.Conditions, fixture); err != nil {
				t.Fatalf("undamaged raw: %v", err)
			}
			if err := checkSPLBooleanSemantic(semantic.Expression, semantic.Conditions, fixture); err != nil {
				t.Fatalf("undamaged semantic: %v", err)
			}
			for i := range raw.Conditions {
				if raw.Conditions[i].Field == "host" {
					damage(&raw.Conditions[i])
				}
			}
			for _, child := range semantic.Expression.Children {
				if child.Condition != nil && child.Condition.Field == "host" {
					damage(child.Condition)
				}
			}
			if checkSPLBooleanRaw(raw.Expression, raw.Conditions, fixture) == nil ||
				checkSPLBooleanSemantic(semantic.Expression, semantic.Conditions, fixture) == nil {
				t.Fatal("detector accepted damaged SEARCH result")
			}
		})
	}
}

package spl

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
)

type signedSearchView struct {
	Conditions       []Condition
	Expression       *SemanticExpression
	Dataflow         *QueryDataflow
	Incomplete       bool
	Errors, Warnings []string
}

func signedSearchParseExpression(t *testing.T, e *ConditionExpression, conditions []Condition) *SemanticExpression {
	t.Helper()
	if e == nil {
		return nil
	}
	out := &SemanticExpression{Operator: e.Operator, Scalar: e.Scalar}
	if e.Operator == BooleanCondition {
		if e.ConditionIndex < 0 || e.ConditionIndex >= len(conditions) {
			t.Fatal("invalid public condition reference")
		}
		c := conditions[e.ConditionIndex]
		out.Condition = &c
	}
	for _, child := range e.Children {
		out.Children = append(out.Children, signedSearchParseExpression(t, child, conditions))
	}
	return out
}
func signedSearchViews(t *testing.T, query string) map[string]signedSearchView {
	t.Helper()
	out := map[string]signedSearchView{}
	for name, parse := range map[string]func() *ParseResult{"extract": func() *ParseResult { return ExtractConditions(query) }, "extract-context": func() *ParseResult { return ExtractConditionsContext(context.Background(), query) }} {
		r := parse()
		raw, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		var decoded ParseResult
		if err = json.Unmarshal(raw, &decoded); err != nil {
			t.Fatal(err)
		}
		out[name] = signedSearchView{decoded.Conditions, signedSearchParseExpression(t, decoded.Expression, decoded.Conditions), decoded.Dataflow, decoded.ExpressionIncomplete, decoded.Errors, decoded.Warnings}
	}
	for name, parse := range map[string]func() *SemanticQuery{"analyze": func() *SemanticQuery { return AnalyzeQuery(query) }, "analyze-context": func() *SemanticQuery { return AnalyzeQueryContext(context.Background(), query) }} {
		r := parse()
		raw, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		var decoded SemanticQuery
		if err = json.Unmarshal(raw, &decoded); err != nil {
			t.Fatal(err)
		}
		out[name] = signedSearchView{decoded.Conditions, decoded.Expression, decoded.Dataflow, decoded.ExpressionIncomplete, decoded.Errors, decoded.Warnings}
	}
	return out
}
func signedSearchRequireComplete(t *testing.T, v signedSearchView) {
	t.Helper()
	// The raw ParseResult API omits a redundant one-condition Boolean tree.
	// That API still has to own the typed condition and complete dataflow.
	if len(v.Errors) != 0 || v.Incomplete || (v.Expression == nil && len(v.Conditions) != 1) || v.Dataflow == nil || !v.Dataflow.Complete {
		t.Fatalf("signed native query lacks complete original authority: errors=%v warnings=%v incomplete=%v expression=%+v dataflow=%+v", v.Errors, v.Warnings, v.Incomplete, v.Expression, v.Dataflow)
	}
}
func signedSearchViewLeaves(t *testing.T, v signedSearchView) []Condition {
	t.Helper()
	if v.Expression == nil && !v.Incomplete && len(v.Conditions) == 1 {
		return v.Conditions
	}
	return signedSearchLeaves(t, v.Expression)
}
func signedSearchLeaves(t *testing.T, e *SemanticExpression) []Condition {
	t.Helper()
	if e == nil {
		t.Fatal("missing Boolean expression")
	}
	if e.Operator == BooleanCondition {
		if e.Condition == nil {
			t.Fatal("missing condition")
		}
		return []Condition{*e.Condition}
	}
	if e.Operator != BooleanAnd && e.Operator != BooleanOr {
		t.Fatalf("unmodeled Boolean operator %q", e.Operator)
	}
	var out []Condition
	for _, c := range e.Children {
		out = append(out, signedSearchLeaves(t, c)...)
	}
	return out
}

// The static masks come from independent authored pilot plans, never from this
// parser. The finite profile uses canonical integer cell/literal spellings;
// it does not assert arbitrary SEARCH numeric/text coercion or backend execution.
func TestSignedSearchOriginal96AuthorityAndRows(t *testing.T) {
	var fixtures []struct {
		ID, Query            string
		XBoundary, YBoundary int
		WantIDs              []int
	}
	raw, err := os.ReadFile("testdata/signed-search-originals.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &fixtures); err != nil {
		t.Fatal(err)
	}
	if len(fixtures) != 96 {
		t.Fatalf("original denominator=%d, want96", len(fixtures))
	}
	for _, fixture := range fixtures {
		t.Run(fixture.ID, func(t *testing.T) {
			rows := signedSearchRows(fixture.XBoundary, fixture.YBoundary)
			for api, v := range signedSearchViews(t, fixture.Query) {
				t.Run(api, func(t *testing.T) {
					signedSearchRequireComplete(t, v)
					if v.Expression == nil {
						t.Fatal("original Boolean query lacks its authoritative tree")
					}
					leaves := signedSearchLeaves(t, v.Expression)
					if len(leaves) != 6 {
						t.Fatalf("comparison occurrences=%d, want6 (legacy dedup must not erase a Boolean occurrence)", len(leaves))
					}
					if len(v.Dataflow.Stages) != 2 || v.Dataflow.Stages[0].Command != "search" || v.Dataflow.Stages[1].Command != "table" {
						t.Fatalf("ordered original stages lost: %+v", v.Dataflow.Stages)
					}
					search, table := v.Dataflow.Stages[0], v.Dataflow.Stages[1]
					parts := strings.Split(fixture.Query, "|")
					if search.Source != parts[0] || table.Source != parts[1] {
						t.Fatalf("authored stages changed: %+v", v.Dataflow.Stages)
					}
					if len(search.Inputs) != 1 {
						t.Fatalf("initial scope=%+v", search.Inputs)
					}
					signed := 0
					for _, c := range leaves {
						if c.Context != PredicateSearch || c.StageID != search.ID || c.InputScopeID != search.Inputs[0].ScopeID || c.FieldBinding == nil || c.LHS == nil || c.LHS.FieldBinding == nil || c.LHS.FieldBinding.ScopeID != c.InputScopeID || c.RHS == nil {
							t.Fatalf("unowned original comparison: %+v", c)
						}
						if c.Field == "x" || c.Field == "y" {
							if c.RHS.Kind != OperandNumber || c.RHS.Source != c.RHS.Value || c.Value != c.RHS.Value {
								t.Fatalf("signed RHS spelling/type lost: %+v", c)
							}
							if strings.HasPrefix(c.RHS.Source, "-") {
								signed++
							}
						}
					}
					if signed == 0 {
						t.Fatal("original signed operands absent")
					}
					var fields []string
					for _, id := range table.BindingIDs {
						found := false
						for _, binding := range v.Dataflow.Bindings {
							if binding.ID == id {
								found = true
								if binding.StageID != table.ID || binding.InputScopeID != search.OutputScopeID {
									t.Fatalf("unowned projection: %+v", binding)
								}
								fields = append(fields, binding.Field)
							}
						}
						if !found {
							t.Fatalf("missing binding %s", id)
						}
					}
					if !reflect.DeepEqual(fields, []string{"index", "id", "x", "y"}) {
						t.Fatalf("projected fields=%v", fields)
					}
					got := []int{}
					for _, row := range rows {
						if signedSearchMatches(t, v.Expression, row) {
							got = append(got, row["id"].(int))
						}
					}
					sort.Ints(got)
					if !reflect.DeepEqual(got, fixture.WantIDs) {
						t.Fatalf("source bag=%v, independently authored=%v", got, fixture.WantIDs)
					}
				})
			}
		})
	}
}
func signedSearchRows(a, b int) []map[string]any {
	rows := []map[string]any{}
	for _, index := range []string{"alpha", "beta", "gamma", "other"} {
		for _, x := range []map[string]any{{}, {"x": nil}, {"x": a - 1}, {"x": a}, {"x": a + 1}} {
			for _, y := range []map[string]any{{}, {"y": nil}, {"y": b - 1}, {"y": b}, {"y": b + 1}} {
				row := map[string]any{"id": len(rows) + 1, "index": index}
				for k, v := range x {
					row[k] = v
				}
				for k, v := range y {
					row[k] = v
				}
				rows = append(rows, row)
			}
		}
	}
	return append(rows, rows...)
}
func signedSearchMatches(t *testing.T, e *SemanticExpression, row map[string]any) bool {
	t.Helper()
	if e.Operator == BooleanAnd {
		for _, c := range e.Children {
			if !signedSearchMatches(t, c, row) {
				return false
			}
		}
		return true
	}
	if e.Operator == BooleanOr {
		for _, c := range e.Children {
			if signedSearchMatches(t, c, row) {
				return true
			}
		}
		return false
	}
	if e.Operator != BooleanCondition || e.Condition == nil {
		t.Fatal("unmodeled finite condition")
	}
	c := e.Condition
	if c.Context != PredicateSearch || c.RHS == nil || len(c.Alternatives) != 0 {
		t.Fatalf("unmodeled source leaf %+v", c)
	}
	value, present := row[c.Field]
	present = present && value != nil
	match := false
	if present {
		left, right := fmt.Sprint(value), c.RHS.Value
		switch c.Operator {
		case "=", "==":
			match = strings.EqualFold(left, right)
		case "!=":
			match = !strings.EqualFold(left, right)
		case "<", "<=", ">", ">=":
			a, err := strconv.Atoi(left)
			if err != nil {
				t.Fatal(err)
			}
			b, err := strconv.Atoi(right)
			if err != nil {
				t.Fatal(err)
			}
			switch c.Operator {
			case "<":
				match = a < b
			case "<=":
				match = a <= b
			case ">":
				match = a > b
			case ">=":
				match = a >= b
			}
		default:
			t.Fatalf("unmodeled finite operator %s", c.Operator)
		}
	}
	if c.Negated {
		return !match
	}
	return match
}

func TestSignedSearchComparisonsKeepTypedSource(t *testing.T) {
	for _, op := range []string{"=", "==", "!=", "<", "<=", ">", ">="} {
		for _, value := range []string{"-6", "+6", "-0", "-006", "-6.50", "+.5"} {
			for _, prefix := range []string{"", "search ", "index=alpha | search "} {
				query := prefix + "x " + op + " " + value
				t.Run(query, func(t *testing.T) {
					for api, v := range signedSearchViews(t, query) {
						t.Run(api, func(t *testing.T) {
							signedSearchRequireComplete(t, v)
							found := 0
							for _, c := range signedSearchViewLeaves(t, v) {
								if c.Field == "x" {
									found++
									if c.Operator != op || c.Context != PredicateSearch || c.RHS == nil || c.RHS.Kind != OperandNumber || c.RHS.Value != value || c.RHS.Source != value || c.LHS == nil || c.LHS.Source != "x" || c.StageID == "" || c.InputScopeID == "" {
										t.Fatalf("authored signed comparison changed: %+v", c)
									}
								}
							}
							if found != 1 {
								t.Fatalf("x comparison occurrences=%d", found)
							}
						})
					}
				})
			}
		}
	}
}
func TestSignedSearchPrecedenceStaysSeparateFromWhere(t *testing.T) {
	for _, tc := range []struct{ query, want string }{{`a=-1 AND b=-2 OR c=-3`, "and(a,or(b,c))"}, {`a=-1 OR b=-2 AND c=-3`, "and(or(a,b),c)"}, {`NOT (a=-1 OR b=-2) AND c=-3`, "and(!a,!b,c)"}, {`| where a=-1 AND b=-2 OR c=-3`, "or(and(a,b),c)"}} {
		t.Run(tc.query, func(t *testing.T) {
			for api, v := range signedSearchViews(t, tc.query) {
				t.Run(api, func(t *testing.T) {
					signedSearchRequireComplete(t, v)
					if got := precedenceSemanticShape(v.Expression); got != tc.want {
						t.Fatalf("native precedence=%s want%s", got, tc.want)
					}
				})
			}
		})
	}
}
func TestSignedSearchDoesNotPromoteUnknownSyntax(t *testing.T) {
	for _, query := range []string{`index=alpha x=- | table x`, `index=alpha x=--6 | table x`, `index=alpha x=+-6 | table x`, `index=alpha x=-6e1 | table x`, `index=alpha x=-6foo | table x`, `index=alpha x=-6ANDy=1 | table x`, `index=alpha x=-6+7 | table x`, `index=alpha x=- 6 | table x`, `index=alpha x=-6 | unknown_command`, `index=alpha x=-6 _index_earliest=-1h`} {
		t.Run(query, func(t *testing.T) {
			for api, v := range signedSearchViews(t, query) {
				t.Run(api, func(t *testing.T) {
					if len(v.Errors) == 0 && !v.Incomplete {
						t.Fatalf("unproved syntax promoted to complete: %+v", v)
					}
				})
			}
		})
	}
}
func TestSignedSearchCanonicalOperandEnds(t *testing.T) {
	for _, query := range []string{`index=alpha x=-6`, `(index=alpha x=-6)`, `index=alpha x=-6|table x`, "index=alpha x=-6\n| table x", `index=alpha x=-6 y=7`} {
		t.Run(query, func(t *testing.T) {
			for api, v := range signedSearchViews(t, query) {
				t.Run(api, func(t *testing.T) {
					signedSearchRequireComplete(t, v)
					found := 0
					for _, c := range signedSearchViewLeaves(t, v) {
						if c.Field == "x" {
							found++
							if c.RHS == nil || c.RHS.Kind != OperandNumber || c.RHS.Source != "-6" || c.RHS.Value != "-6" {
								t.Fatalf("numeric operand consumed beyond its boundary: %+v", c)
							}
						}
					}
					if found != 1 {
						t.Fatalf("signed occurrence count=%d", found)
					}
				})
			}
		})
	}
}
func TestSignedSearchCancellationAndSharedBudgets(t *testing.T) {
	query := `((index=alpha x=-6)) OR (index=beta x=-6) | table x`
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, r := range []*ParseResult{ExtractConditionsContext(ctx, query)} {
		if len(r.Errors) == 0 || len(r.Conditions) != 0 || r.Expression != nil || r.Dataflow != nil {
			t.Fatalf("cancellation leaked authority: %+v", r)
		}
	}
	for _, configure := range []func(*parseLimits){func(l *parseLimits) { l.maxInputBytes = 4 }, func(l *parseLimits) { l.maxTokens = 2 }, func(l *parseLimits) { l.maxWork = 1 }, func(l *parseLimits) { l.maxOutputItems = 1 }, func(l *parseLimits) { l.maxNestingDepth = 1 }} {
		limits := defaultParseLimits()
		configure(&limits)
		r := extractConditionsContext(context.Background(), query, limits)
		if len(r.Errors) == 0 || len(r.Conditions) != 0 || r.Expression != nil || r.Dataflow != nil {
			t.Fatalf("shared budget leaked partial authority: %+v", r)
		}
	}
}

func TestSignedSearchKeepsQuotedAndWhereRoles(t *testing.T) {
	for _, tc := range []struct {
		query, source string
		kind          OperandKind
		context       PredicateContext
	}{{`x="-6"`, `"-6"`, OperandString, PredicateSearch}, {`x="+6"`, `"+6"`, OperandString, PredicateSearch}, {`x=-6h`, `-6h`, OperandBare, PredicateSearch}, {`| where x=-6`, `-6`, OperandNumber, PredicateEval}} {
		t.Run(tc.query, func(t *testing.T) {
			for api, v := range signedSearchViews(t, tc.query) {
				t.Run(api, func(t *testing.T) {
					signedSearchRequireComplete(t, v)
					leaves := signedSearchViewLeaves(t, v)
					if len(leaves) != 1 || leaves[0].Context != tc.context || leaves[0].RHS == nil || leaves[0].RHS.Kind != tc.kind || leaves[0].RHS.Source != tc.source {
						t.Fatalf("existing syntax role changed: %+v", leaves)
					}
				})
			}
		})
	}
}
func TestSignedSearchHistoryAndDeadStageStayOwned(t *testing.T) {
	for _, query := range []string{`index=alpha | eval x=7 | search x=-6 | table x`, `index=alpha | head 0 | search x=-6 | table x`} {
		t.Run(query, func(t *testing.T) {
			for api, v := range signedSearchViews(t, query) {
				t.Run(api, func(t *testing.T) {
					signedSearchRequireComplete(t, v)
					if len(v.Dataflow.Stages) != 4 || v.Dataflow.Stages[2].Source != " search x=-6 " {
						t.Fatalf("signed stage missing/reordered: %+v", v.Dataflow)
					}
					owner := v.Dataflow.Stages[2]
					found := false
					for _, c := range signedSearchLeaves(t, v.Expression) {
						if c.Field == "x" && c.RHS != nil && c.RHS.Value == "-6" {
							found = true
							if c.StageID != owner.ID || len(owner.Inputs) != 1 || c.InputScopeID != owner.Inputs[0].ScopeID || c.FieldBinding == nil || c.LHS == nil || c.LHS.FieldBinding == nil {
								t.Fatalf("signed occurrence lost historical scope: %+v", c)
							}
							if strings.Contains(query, "eval") {
								if c.FieldBinding.Kind != "binding" || c.FieldBinding.BindingID == "" {
									t.Fatalf("assigned x origin lost: %+v", c.FieldBinding)
								}
								bound := false
								for _, binding := range v.Dataflow.Bindings {
									if binding.ID == c.FieldBinding.BindingID && binding.StageID == v.Dataflow.Stages[1].ID && binding.Field == "x" && binding.Expression == "7" {
										bound = true
									}
								}
								if !bound {
									t.Fatal("x does not refer to its original EVAL declaration")
								}
							}
						}
					}
					if !found {
						t.Fatal("signed predicate silently omitted")
					}
				})
			}
		})
	}
}
func TestSignedSearchChildrenRetainIndependentAuthority(t *testing.T) {
	for _, query := range []string{`index=alpha | union [search index=beta x=-6 | table key x] | table x`, `index=alpha | join key [search index=beta x=-6 | table key x] | table x`} {
		t.Run(query, func(t *testing.T) {
			for _, withContext := range []bool{false, true} {
				var q *SemanticQuery
				if withContext {
					q = AnalyzeQueryContext(context.Background(), query)
				} else {
					q = AnalyzeQuery(query)
				}
				var child *SemanticQuery
				if strings.Contains(query, "union") {
					if len(q.Subsearches) != 1 {
						t.Fatalf("missing UNION child: %+v", q)
					}
					child = q.Subsearches[0]
				} else {
					if len(q.Joins) != 1 {
						t.Fatalf("missing JOIN child: %+v", q)
					}
					child = q.Joins[0].Subquery
				}
				if child == nil {
					t.Fatal("nil child")
				}
				v := signedSearchView{child.Conditions, child.Expression, child.Dataflow, child.ExpressionIncomplete, child.Errors, child.Warnings}
				signedSearchRequireComplete(t, v)
				if len(child.Dataflow.Stages) != 2 || child.Dataflow.Stages[0].Source != "search index=beta x=-6 " || child.Dataflow.Stages[1].Source != " table key x" {
					t.Fatalf("child source/stages lost: %+v", child.Dataflow)
				}
				for _, c := range signedSearchLeaves(t, child.Expression) {
					if c.StageID != child.Dataflow.Stages[0].ID || c.InputScopeID == "" || c.RHS == nil {
						t.Fatalf("child condition unowned: %+v", c)
					}
				}
			}
		})
	}
}

package spl

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// The SPL1 search reference explicitly documents IN (40*,500) and IN (4*,5*):
// https://help.splunk.com/en/splunk-enterprise/spl-search-reference/10.6/search-commands/search#FilterusingtheINoperator
func TestSearchNumericWildcardListPublicAPIs(t *testing.T) {
	for list, values := range map[string][]string{
		`40*,500`: {"40*", "500"}, `4*,5*`: {"4*", "5*"}, `*40,*50*`: {"*40", "*50*"},
		`0.5*,*1.5*`: {"0.5*", "*1.5*"}, `"40*",500`: {"40*", "500"}, `foo*,*bar*`: {"foo*", "*bar*"},
		`40*,"a,b","AbC","abc",1,"1"`: {"40*", "a,b", "AbC", "abc", "1", "1"},
	} {
		q := `search code IN (` + list + `) AND tag=ok`
		p, s := ExtractConditions(q), AnalyzeQuery(q)
		if len(p.Errors)+len(p.Warnings)+len(s.Errors)+len(s.Warnings) != 0 || p.ExpressionIncomplete || s.ExpressionIncomplete || len(p.Conditions) != 2 || len(s.Conditions) != 2 || p.Expression == nil || s.Expression == nil {
			t.Fatalf("search list unsupported: %s %+v / %+v", list, p, s)
		}
		for _, c := range []Condition{p.Conditions[0], s.Conditions[0]} {
			if c.Field != "code" || c.Context != PredicateSearch || c.Operator != "in" || c.Negated || c.RHS == nil || c.RHS.Kind != OperandList || c.RHS.Source != list || c.StageID == "" || c.InputScopeID == "" || c.FieldBinding == nil {
				t.Fatalf("membership roles/source: %+v", c)
			}
			if len(c.RHS.Items) != len(values) {
				t.Fatalf("item count: %+v", c.RHS)
			}
			for i, item := range c.RHS.Items {
				if item.Source == "" || item.Value != values[i] {
					t.Fatalf("lost item %d: %+v", i, item)
				}
			}
		}
		wire, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		var decoded ParseResult
		if err = json.Unmarshal(wire, &decoded); err != nil {
			t.Fatal(err)
		}
		if decoded.Expression == nil || !reflect.DeepEqual(decoded.Conditions[0].RHS, p.Conditions[0].RHS) {
			t.Fatalf("extraction JSON: %+v", decoded)
		}
		wire, err = json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		var semantic SemanticQuery
		if err = json.Unmarshal(wire, &semantic); err != nil {
			t.Fatal(err)
		}
		if semantic.Expression == nil || !reflect.DeepEqual(semantic.Conditions[0].RHS, s.Conditions[0].RHS) {
			t.Fatalf("semantic JSON: %+v", semantic)
		}
	}
	r := AnalyzeQuery(`search code IN (40*,"40*",1,"1","AbC","abc")`)
	want := []OperandKind{OperandBare, OperandString, OperandNumber, OperandString, OperandString, OperandString}
	if len(r.Conditions) != 1 || r.Conditions[0].RHS == nil || len(r.Conditions[0].RHS.Items) != len(want) {
		t.Fatalf("missing typed list: %+v", r)
	}
	for i, k := range want {
		if r.Conditions[0].RHS.Items[i].Kind != k {
			t.Fatalf("item %d type: %+v", i, r.Conditions[0].RHS.Items[i])
		}
	}
	if r.Conditions[0].RHS.Items[4].Value != "AbC" || r.Conditions[0].RHS.Items[5].Value != "abc" {
		t.Fatal("case spelling lost")
	}
}

func TestSearchNumericWildcardListNestingAndNegation(t *testing.T) {
	for _, q := range []string{`search NOT code IN (40*,500) OR (host=web AND tag=ok)`, `index=main | search NOT (code IN (40*,500) OR host=web) AND tag=ok`, `search host=webserver* status IN(4*,5*)`} {
		p, s := ExtractConditionsContext(context.Background(), q), AnalyzeQueryContext(context.Background(), q)
		if len(p.Errors)+len(p.Warnings)+len(s.Errors)+len(s.Warnings) != 0 || p.ExpressionIncomplete || s.ExpressionIncomplete || p.Expression == nil || s.Expression == nil {
			t.Fatalf("nested list incomplete: %s %+v / %+v", q, p, s)
		}
		found := false
		for _, c := range s.Conditions {
			if c.Operator == "in" {
				found = true
				if c.Context != PredicateSearch || c.Negated != strings.Contains(q, "NOT") {
					t.Fatalf("negation/context: %+v", c)
				}
			}
		}
		if !found {
			t.Fatal("missing membership")
		}
	}
	q := `index=main | append [search index=other code IN (40*,500)] | where y=1`
	p, s := ExtractConditions(q), AnalyzeQuery(q)
	if len(p.Errors)+len(s.Errors) != 0 || len(p.Joins) != 1 || len(s.Joins) != 1 || p.Joins[0].Subsearch.ExpressionIncomplete || s.Joins[0].Subquery.ExpressionIncomplete || p.Joins[0].Subsearch.Conditions[1].Context != PredicateSearch || s.Joins[0].Subquery.Conditions[1].Context != PredicateSearch {
		t.Fatalf("child ownership: %+v / %+v", p, s)
	}
}

func TestSearchNumericWildcardListPreservesEvalAndBoundaries(t *testing.T) {
	for _, q := range []string{`| where code IN (4*2,5)`, `| where code NOT IN (4*2,5)`, `| where code=4*2`, `| where in(code,4*2,5)`} {
		p, s := ExtractConditions(q), AnalyzeQuery(q)
		if len(p.Errors)+len(p.Warnings)+len(s.Errors)+len(s.Warnings) != 0 || p.ExpressionIncomplete || s.ExpressionIncomplete || p.Expression == nil || p.Expression.Scalar == nil || s.Expression == nil || s.Expression.Scalar == nil {
			t.Fatalf("eval multiplication changed: %s %+v / %+v", q, p, s)
		}
	}
	for _, q := range []string{`search code IN (40* 50)`, `search code IN (* 40,500)`, `search code IN (40 *,500)`, `search code IN (40*,)`, `search code IN (40*,500) OR`, `search code IN (40*,500`} {
		p, s := ExtractConditions(q), AnalyzeQuery(q)
		if len(p.Errors) == 0 && !p.ExpressionIncomplete || len(s.Errors) == 0 && !s.ExpressionIncomplete {
			t.Fatalf("malformed/spaced pattern certified: %s %+v / %+v", q, p, s)
		}
	}
	for _, q := range []string{`| where code IN ("40*",500)`, `| where code NOT IN ("40*",500)`} {
		r := AnalyzeQuery(q)
		if len(r.Errors)+len(r.Warnings) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 1 || r.Conditions[0].Context != PredicateEval || r.Conditions[0].RHS.Items[0].Kind != OperandString || r.Conditions[0].RHS.Items[0].Value != "40*" {
			t.Fatalf("eval string pattern changed: %+v", r)
		}
	}
}

func TestSearchNumericWildcardListLimits(t *testing.T) {
	allowRaceParseTime(t)
	q := `search NOT code IN (40*,*50*,500) AND host=web`
	longPattern := strings.Repeat("x*", 400) + "x"
	longQuery := `search code IN (` + longPattern + `,500)`
	p, s := ExtractConditions(longQuery), AnalyzeQuery(longQuery)
	pc, sc := ExtractConditionsContext(context.Background(), longQuery), AnalyzeQueryContext(context.Background(), longQuery)
	for _, result := range []struct {
		name       string
		errors     []string
		warnings   []string
		incomplete bool
		conditions []Condition
	}{
		{name: "extract", errors: p.Errors, warnings: p.Warnings, incomplete: p.ExpressionIncomplete, conditions: p.Conditions},
		{name: "analyze", errors: s.Errors, warnings: s.Warnings, incomplete: s.ExpressionIncomplete, conditions: s.Conditions},
		{name: "extract context", errors: pc.Errors, warnings: pc.Warnings, incomplete: pc.ExpressionIncomplete, conditions: pc.Conditions},
		{name: "analyze context", errors: sc.Errors, warnings: sc.Warnings, incomplete: sc.ExpressionIncomplete, conditions: sc.Conditions},
	} {
		if len(result.errors)+len(result.warnings) != 0 || result.incomplete || len(result.conditions) != 1 || len(result.conditions[0].RHS.Items) != 2 || result.conditions[0].RHS.Items[0].Source != longPattern {
			t.Fatalf("long contiguous pattern failed (%s): %+v", result.name, result)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if r := ExtractConditionsContext(ctx, longQuery); len(r.Errors) != 1 || r.Dataflow != nil || len(r.Conditions) != 0 {
		t.Fatalf("canceled extraction: %+v", r)
	}
	if r := AnalyzeQueryContext(ctx, longQuery); len(r.Errors) != 1 || r.Dataflow != nil || len(r.Conditions) != 0 {
		t.Fatalf("canceled analysis: %+v", r)
	}
	for _, kind := range []string{"token", "work", "output"} {
		l := defaultParseLimits()
		switch kind {
		case "token":
			l.maxTokens = 3
		case "work":
			l.maxWork = 1
		case "output":
			l.maxOutputItems = 1
		}
		p, s := extractConditionsContext(context.Background(), q, l), analyzeQueryContext(context.Background(), q, l)
		if len(p.Errors) != 1 || !strings.Contains(p.Errors[0], kind) || p.Dataflow != nil || len(p.Conditions) != 0 || len(s.Errors) != 1 || !strings.Contains(s.Errors[0], kind) || s.Dataflow != nil || len(s.Conditions) != 0 {
			t.Fatalf("%s budget: %+v / %+v", kind, p, s)
		}
	}
}

func TestSearchNumericWildcardListScopesAndSource(t *testing.T) {
	q := "index=main | eval code=original | search (NOT code IN (40*,500) OR host=\"münchen\") AND tag=ok"
	p, s := ExtractConditions(q), AnalyzeQuery(q)
	if len(p.Errors)+len(p.Warnings)+len(s.Errors)+len(s.Warnings) != 0 || p.ExpressionIncomplete || s.ExpressionIncomplete || p.Expression == nil || s.Expression == nil || len(s.Conditions) != 4 {
		t.Fatalf("computed search: %+v / %+v", p, s)
	}
	c := s.Conditions[1]
	if !c.IsComputed || c.SourceField != "original" || c.FieldBinding == nil || c.FieldBinding.Kind != "binding" || c.RHS.Source != "40*,500" || c.RHS.Items[0].Source != "40*" || c.PipeStage != 2 || c.Context != PredicateSearch || !c.Negated {
		t.Fatalf("computed/source membership: %+v", c)
	}
	if s.Expression.Operator != BooleanAnd || len(s.Expression.Children) != 3 || s.Expression.Children[1].Operator != BooleanOr || p.Expression.Operator != BooleanAnd || p.Expression.Children[1].Operator != BooleanOr {
		t.Fatalf("Boolean group lost: %+v / %+v", p.Expression, s.Expression)
	}
	opaque := AnalyzeQuery(`index=main | rex "(?<code>.)" | search code IN (40*,500)`)
	if len(opaque.Errors) != 0 || opaque.ExpressionIncomplete || opaque.Dataflow == nil || opaque.Dataflow.Complete || len(opaque.Conditions) != 2 || opaque.Conditions[1].FieldBinding == nil || opaque.Conditions[1].FieldBinding.Kind != "unknown" {
		t.Fatalf("opaque source promoted: %+v", opaque)
	}
}

func TestSearchINListScansContiguousValues(t *testing.T) {
	for _, tc := range []struct {
		query  string
		source string
		value  string
		kind   OperandKind
	}{
		{`search status IN (4*5,500)`, `4*5,500`, `4*5`, OperandBare},
		{`search status IN (7z*,500)`, `7z*,500`, `7z*`, OperandBare},
		{`search status IN (1h*,500)`, `1h*,500`, `1h*`, OperandBare},
		{`search status IN (*1h*,500)`, `*1h*,500`, `*1h*`, OperandBare},
		{`search status IN (search*,500)`, `search*,500`, `search*`, OperandBare},
		{`search status IN (-1,500)`, `-1,500`, `-1`, OperandNumber},
		{`search status IN (-1h*,500)`, `-1h*,500`, `-1h*`, OperandBare},
		{`search x IN (4*5 , 7z* )`, `4*5 , 7z*`, `4*5`, OperandBare},
		{`search x IN (4*5, 1.2.3.4/24, 7z*, "a,b", 500)`, `4*5, 1.2.3.4/24, 7z*, "a,b", 500`, `4*5`, OperandBare},
		{"search tag=\"münchen\" x IN (4*5, ```note``` 500)", "4*5, ```note``` 500", `4*5`, OperandBare},
	} {
		check := func(errors, warnings []string, incomplete bool, conditions []Condition) {
			if len(errors)+len(warnings) != 0 || incomplete {
				t.Fatalf("search IN value was incomplete for %q: errors=%v warnings=%v incomplete=%v conditions=%+v", tc.query, errors, warnings, incomplete, conditions)
			}
			var condition *Condition
			for i := range conditions {
				if conditions[i].Operator == "in" {
					if condition != nil {
						t.Fatalf("multiple IN conditions for %q: %+v", tc.query, conditions)
					}
					condition = &conditions[i]
				}
			}
			if condition == nil {
				t.Fatalf("missing IN condition for %q: %+v", tc.query, conditions)
			}
			if condition.RHS == nil || condition.RHS.Kind != OperandList || condition.RHS.Source != tc.source || len(condition.RHS.Items) < 2 || condition.RHS.Items[0].Source != tc.value || condition.RHS.Items[0].Value != tc.value || condition.RHS.Items[0].Kind != tc.kind {
				t.Fatalf("search IN value lost authored text or type for %q: condition=%+v rhs=%+v", tc.query, condition, condition.RHS)
			}
			for i, item := range condition.RHS.Items {
				if item.Source == "" || item.Value == "" {
					t.Fatalf("search IN item %d lost source or value for %q: %+v", i, tc.query, item)
				}
			}
		}
		p, s := ExtractConditions(tc.query), AnalyzeQuery(tc.query)
		check(p.Errors, p.Warnings, p.ExpressionIncomplete, p.Conditions)
		check(s.Errors, s.Warnings, s.ExpressionIncomplete, s.Conditions)
		pc, sc := ExtractConditionsContext(context.Background(), tc.query), AnalyzeQueryContext(context.Background(), tc.query)
		check(pc.Errors, pc.Warnings, pc.ExpressionIncomplete, pc.Conditions)
		check(sc.Errors, sc.Warnings, sc.ExpressionIncomplete, sc.Conditions)
	}
	result := AnalyzeQuery(`search x IN (4*5, 1.2.3.4/24, 7z*, "a,b", 500)`)
	wantKinds := []OperandKind{OperandBare, OperandBare, OperandBare, OperandString, OperandNumber}
	wantSources := []string{`4*5`, `1.2.3.4/24`, `7z*`, `"a,b"`, `500`}
	wantValues := []string{`4*5`, `1.2.3.4/24`, `7z*`, `a,b`, `500`}
	if len(result.Errors)+len(result.Warnings) != 0 || result.ExpressionIncomplete || len(result.Conditions) != 1 || result.Conditions[0].RHS.Source != `4*5, 1.2.3.4/24, 7z*, "a,b", 500` || len(result.Conditions[0].RHS.Items) != len(wantKinds) {
		t.Fatalf("mixed typed search IN list failed: %+v", result)
	}
	for i, item := range result.Conditions[0].RHS.Items {
		if item.Kind != wantKinds[i] || item.Source != wantSources[i] || item.Value != wantValues[i] {
			t.Fatalf("mixed list item %d lost typed/source semantics: %+v", i, item)
		}
	}
}

func TestSearchINListPatternRejectsSplitAndBooleanValues(t *testing.T) {
	for _, query := range []string{
		`search status IN (4* 5,500)`,
		"search status IN (4*```gap```5,500)",
		`search status IN (4*5 OR 500)`,
		`search status IN (4*5 AND 500)`,
		`search status IN (4*5 | stats count)`,
		`search status IN (4*5 500)`,
		`search status IN (4*5 foo)`,
		`search status IN (4* 5)`,
		`search status IN (4 *5)`,
		`search status IN (4*5 - 500)`,
		"search status IN (4*5,`macro`)",
	} {
		p, s := ExtractConditions(query), AnalyzeQuery(query)
		pc, sc := ExtractConditionsContext(context.Background(), query), AnalyzeQueryContext(context.Background(), query)
		for _, result := range []struct {
			name       string
			errors     []string
			incomplete bool
		}{
			{"extract", p.Errors, p.ExpressionIncomplete},
			{"semantic", s.Errors, s.ExpressionIncomplete},
			{"extract context", pc.Errors, pc.ExpressionIncomplete},
			{"semantic context", sc.Errors, sc.ExpressionIncomplete},
		} {
			if len(result.errors) == 0 && !result.incomplete {
				t.Fatalf("malformed/split list became complete (%s): %q", result.name, query)
			}
		}
	}
}

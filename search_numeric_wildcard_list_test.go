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
	q := `search NOT code IN (40*,*50*,500) AND host=web`
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if r := ExtractConditionsContext(ctx, q); len(r.Errors) != 1 || r.Dataflow != nil || len(r.Conditions) != 0 {
		t.Fatalf("canceled extraction: %+v", r)
	}
	if r := AnalyzeQueryContext(ctx, q); len(r.Errors) != 1 || r.Dataflow != nil || len(r.Conditions) != 0 {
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

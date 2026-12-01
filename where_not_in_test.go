package spl

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// SPL1 documents field-expression NOT IN (expression-list):
// https://help.splunk.com/en/splunk-enterprise/search/search-manual/10.6/expressions-and-predicates/predicate-expressions#INoperator
func TestWherePostfixNotInPublicAPIs(t *testing.T) {
	for _, atom := range []string{`'User Name' NOT IN ("AbC","abc",1,"1","a,b","a\\b","a*",other)`, "'User Name' nOt\n iN (\"AbC\",\"abc\",1,\"1\",\"a,b\",\"a\\\\b\",\"a*\",other)"} {
		q := `index=main | where ` + atom
		check := func(conditions []Condition) {
			t.Helper()
			if len(conditions) != 2 {
				t.Fatalf("split membership: %+v", conditions)
			}
			c := conditions[1]
			if c.Field != "User Name" || c.Operator != "in" || !c.Negated || c.Context != PredicateEval || c.RHS == nil || c.RHS.Kind != OperandList || len(c.RHS.Items) != 8 || c.LHS == nil || c.LHS.Source != `'User Name'` || c.StageID == "" || c.InputScopeID == "" || c.FieldBinding == nil {
				t.Fatalf("membership roles: %+v", c)
			}
			for i, want := range []string{"AbC", "abc", "1", "1", "a,b", `a\b`, "a*", "other"} {
				if c.RHS.Items[i].Value != want {
					t.Fatalf("item %d: %+v", i, c.RHS.Items[i])
				}
			}
			if c.RHS.Items[2].Kind != OperandNumber || c.RHS.Items[3].Kind != OperandString || c.RHS.Items[7].Kind != OperandField || c.RHS.Items[7].FieldBinding == nil {
				t.Fatalf("literal identity: %+v", c.RHS)
			}
		}
		for _, r := range []*ParseResult{ExtractConditions(q), ExtractConditionsContext(context.Background(), q)} {
			if len(r.Errors)+len(r.Warnings) != 0 || r.ExpressionIncomplete || r.Expression == nil || r.Dataflow == nil || !r.Dataflow.Complete || strings.TrimSpace(r.Dataflow.Stages[1].Source) != "where "+atom {
				t.Fatalf("extraction: %+v", r)
			}
			check(r.Conditions)
			wire, err := json.Marshal(r)
			if err != nil {
				t.Fatal(err)
			}
			var decoded ParseResult
			if err = json.Unmarshal(wire, &decoded); err != nil {
				t.Fatal(err)
			}
			check(decoded.Conditions)
			if decoded.Expression == nil || decoded.Expression.Operator != BooleanAnd || len(decoded.Expression.Children) != 2 {
				t.Fatalf("JSON expression lost membership: %+v", decoded.Expression)
			}
		}
		for _, r := range []*SemanticQuery{AnalyzeQuery(q), AnalyzeQueryContext(context.Background(), q)} {
			if len(r.Errors)+len(r.Warnings) != 0 || r.ExpressionIncomplete || r.Expression == nil || r.Dataflow == nil || !r.Dataflow.Complete {
				t.Fatalf("analysis: %+v", r)
			}
			check(r.Conditions)
			wire, err := json.Marshal(r)
			if err != nil {
				t.Fatal(err)
			}
			var decoded SemanticQuery
			if err = json.Unmarshal(wire, &decoded); err != nil {
				t.Fatal(err)
			}
			check(decoded.Conditions)
			if decoded.Expression == nil || decoded.Expression.Operator != BooleanAnd || len(decoded.Expression.Children) != 2 {
				t.Fatalf("JSON expression lost membership: %+v", decoded.Expression)
			}
		}
	}
}

func TestWherePostfixNotInBooleanComposition(t *testing.T) {
	for _, atom := range []string{`x NOT IN ("a","b")`, `NOT (x IN ("a","b"))`, `NOT in(x,"a","b")`} {
		r := AnalyzeQuery(`| where (` + atom + ` OR y=1) AND NOT (z NOT IN ("c","d"))`)
		if len(r.Errors)+len(r.Warnings) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 3 || r.Expression == nil || r.Expression.Operator != BooleanAnd || len(r.Expression.Children) != 2 || r.Expression.Children[0].Operator != BooleanOr || !r.Conditions[0].Negated || r.Conditions[1].Negated || r.Conditions[2].Negated {
			t.Fatalf("Boolean membership: %s %+v", atom, r)
		}
		p := ExtractConditions(`| where (` + atom + ` OR y=1) AND NOT (z NOT IN ("c","d"))`)
		if p.ExpressionIncomplete || p.Expression == nil || p.Expression.Operator != BooleanAnd || p.Expression.Children[0].Operator != BooleanOr || len(p.Conditions) != 3 || !p.Conditions[0].Negated || p.Conditions[2].Negated {
			t.Fatalf("extraction Boolean membership: %+v", p)
		}
	}
}

func TestWherePostfixNotInWholeScalar(t *testing.T) {
	for _, atom := range []string{`lower(x) NOT IN ("a","b")`, `x NOT IN (lower(y),"b")`, `x NOT IN (-1,2)`, `"a" NOT IN (x,y)`, `x.y NOT IN ("a","b")`, `x NOT IN (null(),"b")`, `(x+1) NOT IN (1,2)`} {
		q := `| where NOT (` + atom + `)`
		p, r := ExtractConditions(q), AnalyzeQuery(q)
		if len(p.Errors)+len(p.Warnings)+len(r.Errors)+len(r.Warnings) != 0 || p.ExpressionIncomplete || r.ExpressionIncomplete || len(p.Conditions)+len(r.Conditions) != 0 || p.Expression == nil || p.Expression.Scalar == nil || r.Expression == nil || r.Expression.Scalar == nil {
			t.Fatalf("scalar split: %s %+v / %+v", atom, p, r)
		}
		for _, scalar := range []*ScalarPredicate{p.Expression.Scalar, r.Expression.Scalar} {
			if scalar.Expression != atom || !scalar.Negated || scalar.Context != PredicateEval || scalar.StageID == "" || scalar.InputScopeID == "" {
				t.Fatalf("scalar source/negation: %+v", scalar)
			}
		}
	}
}

func TestWherePostfixNotInNestedOwnershipAndSearchControl(t *testing.T) {
	r := ExtractConditions(`index=main | append [search index=other | where x NOT IN ("a","b")] | where y=1`)
	if len(r.Errors) != 0 || len(r.Joins) != 1 || r.Joins[0].Subsearch == nil {
		t.Fatalf("child missing: %+v", r)
	}
	child := r.Joins[0].Subsearch
	if child.ExpressionIncomplete || len(child.Conditions) != 2 || !child.Conditions[1].Negated || child.Conditions[1].Field != "x" || child.Conditions[1].Operator != "in" {
		t.Fatalf("child membership: %+v", child)
	}
	for _, c := range r.Conditions {
		if c.Field == "x" {
			t.Fatalf("child escaped scope: %+v", r)
		}
	}
	for _, q := range []string{`search x NOT IN ("a","b")`, `index=main | search x NOT IN ("a","b")`} {
		p, s := ExtractConditions(q), AnalyzeQuery(q)
		if !p.ExpressionIncomplete || !s.ExpressionIncomplete || p.Expression != nil || s.Expression != nil {
			t.Fatalf("search acquired eval membership: %+v / %+v", p, s)
		}
	}
}

func TestWherePostfixNotInLimits(t *testing.T) {
	q := `| where x NOT IN ("a","b") OR y=1`
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if r := ExtractConditionsContext(ctx, q); len(r.Errors) != 1 || len(r.Conditions) != 0 || r.Expression != nil || r.Dataflow != nil {
		t.Fatalf("canceled extraction: %+v", r)
	}
	if r := AnalyzeQueryContext(ctx, q); len(r.Errors) != 1 || len(r.Conditions) != 0 || r.Expression != nil || r.Dataflow != nil {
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
		if len(p.Errors) != 1 || !strings.Contains(p.Errors[0], kind) || len(p.Conditions) != 0 || p.Expression != nil || p.Dataflow != nil || len(s.Errors) != 1 || !strings.Contains(s.Errors[0], kind) || len(s.Conditions) != 0 || s.Expression != nil || s.Dataflow != nil {
			t.Fatalf("%s budget: %+v / %+v", kind, p, s)
		}
	}
}

func TestWherePostfixNotInDecoysAndMalformed(t *testing.T) {
	for _, q := range []string{`| where 'not'="NOT IN" OR 'in'="NOT IN"`, `search note="NOT IN"`, `| where note="NOT IN"`} {
		p, s := ExtractConditions(q), AnalyzeQuery(q)
		if len(p.Errors)+len(p.Warnings)+len(s.Errors)+len(s.Warnings) != 0 || p.ExpressionIncomplete || s.ExpressionIncomplete {
			t.Fatalf("literal decoy: %s %+v / %+v", q, p, s)
		}
		for _, c := range p.Conditions {
			if c.Operator == "in" || c.Negated {
				t.Fatalf("literal gained membership: %+v", c)
			}
		}
	}
	for _, q := range []string{`| where x NOT IN`, `| where x NOT IN ()`, `| where x NOT IN ("a",)`, `| where x NOT IN ("a","b") OR`, `| where x NOT IN ("a","b"`} {
		p, s := ExtractConditions(q), AnalyzeQuery(q)
		if len(p.Errors) == 0 && !p.ExpressionIncomplete || len(s.Errors) == 0 && !s.ExpressionIncomplete {
			t.Fatalf("malformed membership certified: %s %+v / %+v", q, p, s)
		}
	}
}

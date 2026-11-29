package spl

import (
	"context"
	"encoding/json"
	"testing"
)

// Both forms are documented at Splunk's comparison-and-conditional-functions#in.
func TestWhereInFunctionPublicAPIs(t *testing.T) {
	for _, atom := range []string{`in(status, "404", "500")`, `In(status,"404","500")`, `status in("404","500")`, `in((status),"404","500")`, `(status) IN ("404","500")`} {
		q := `index=main | where ` + atom
		for _, r := range []*ParseResult{ExtractConditions(q), ExtractConditionsContext(context.Background(), q)} {
			if len(r.Errors)+len(r.Warnings) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 2 {
				t.Fatalf("%s: %#v", q, r)
			}
			assertWhereInFunction(t, r.Conditions[1])
			if r.Dataflow == nil || !r.Dataflow.Complete || r.Dataflow.Stages[1].Command != "where" {
				t.Fatalf("bad stage: %#v", r.Dataflow)
			}
			data, _ := json.Marshal(r)
			var decoded ParseResult
			if err := json.Unmarshal(data, &decoded); err != nil {
				t.Fatal(err)
			}
			assertWhereInFunction(t, decoded.Conditions[1])
		}
		for _, r := range []*SemanticQuery{AnalyzeQuery(q), AnalyzeQueryContext(context.Background(), q)} {
			if len(r.Errors)+len(r.Warnings) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 2 || r.Expression == nil {
				t.Fatalf("%s: %#v", q, r)
			}
			assertWhereInFunction(t, r.Conditions[1])
		}
	}
}
func assertWhereInFunction(t *testing.T, c Condition) {
	t.Helper()
	if c.Field != "status" || c.Context != PredicateEval || c.Operator != "in" || c.LHS == nil || c.LHS.Kind != OperandField || c.RHS == nil || c.RHS.Kind != OperandList || len(c.RHS.Items) != 2 || c.RHS.Items[0].Kind != OperandString || c.RHS.Items[0].Value != "404" || c.RHS.Items[1].Value != "500" || c.StageID == "" || c.InputScopeID == "" || c.FieldBinding == nil {
		t.Fatalf("membership roles: %#v", c)
	}
}

func TestWhereInFunctionWholeScalars(t *testing.T) {
	for _, atom := range []string{`"203.0.113.255" in(ipaddress,clientip)`, `in("203.0.113.255",ipaddress,clientip)`, `in(lower(user),"a","b")`, `in(x,y,"b")`, `x in(lower(y),"b")`, `in(x,null(),"b")`, `(x+1) in(1,2)`, `x*2 in(1,2)`, `x.y in("a","b")`, `in(x,-1,2)`, `in(x.y,"ab")`, `in(x.1,"ab")`, `x.y IN ("ab")`, `1.2 IN (1.2,2.3)`} {
		q := `| where NOT (` + atom + `)`
		for _, parsed := range []*ParseResult{ExtractConditions(q), ExtractConditionsContext(context.Background(), q)} {
			if len(parsed.Errors)+len(parsed.Warnings) != 0 || parsed.ExpressionIncomplete || parsed.Expression == nil || parsed.Expression.Scalar == nil || parsed.Expression.Scalar.Expression != atom || parsed.Expression.Scalar.InputScopeID == "" {
				t.Fatalf("scalar extraction: %s %#v", q, parsed)
			}
			data, _ := json.Marshal(parsed)
			var decoded ParseResult
			if err := json.Unmarshal(data, &decoded); err != nil {
				t.Fatal(err)
			}
			if decoded.Expression.Scalar.Expression != atom || !decoded.Expression.Scalar.Negated {
				t.Fatalf("scalar JSON: %#v", decoded)
			}
		}
		for _, r := range []*SemanticQuery{AnalyzeQuery(q), AnalyzeQueryContext(context.Background(), q)} {
			if len(r.Errors)+len(r.Warnings) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 0 || r.Expression == nil || r.Expression.Operator != BooleanScalar || r.Expression.Scalar == nil || r.Expression.Scalar.Expression != atom || !r.Expression.Scalar.Negated || r.Expression.Scalar.StageID == "" || r.Expression.Scalar.Context != PredicateEval {
				t.Fatalf("%s: %#v", q, r)
			}
		}
	}
}

func TestWhereInFunctionGroupingAndLiteralSemantics(t *testing.T) {
	r := AnalyzeQuery(`| where in(User,"a*","b?",42) OR (isnull(User) AND NOT in(user,"c","d"))`)
	if len(r.Errors)+len(r.Warnings) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 3 || r.Expression == nil || r.Expression.Operator != BooleanOr || len(r.Expression.Children) != 2 || r.Expression.Children[1].Operator != BooleanAnd {
		t.Fatalf("grouping: %#v", r)
	}
	if r.Conditions[0].Field != "User" || r.Conditions[2].Field != "user" || !r.Conditions[2].Negated || r.Conditions[0].RHS.Items[0].Value != "a*" || r.Conditions[0].RHS.Items[1].Value != "b?" || r.Conditions[0].RHS.Items[2].Kind != OperandNumber {
		t.Fatalf("literal/case semantics: %#v", r.Conditions)
	}
}

func TestWhereInFunctionProvenanceAndNestedEval(t *testing.T) {
	r := AnalyzeQuery(`index=main | eval alias=original | where in(alias,"a","b")`)
	if len(r.Errors)+len(r.Warnings) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 2 {
		t.Fatalf("eval binding: %#v", r)
	}
	c := r.Conditions[1]
	if c.FieldBinding == nil || c.FieldBinding.Kind != "binding" || !c.IsComputed || c.SourceField != "original" || c.StageID != "t2" {
		t.Fatalf("binding: %#v", c)
	}
	r = AnalyzeQuery(`index=main | eval error=if(in(status,"404","500"),"true","false") | where error="true"`)
	if len(r.Errors)+len(r.Warnings) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 2 || r.Dataflow == nil || len(r.Dataflow.Bindings) != 1 || r.Dataflow.Bindings[0].Expression != `if(in(status,"404","500"),"true","false")` {
		t.Fatalf("nested eval: %#v", r)
	}
	r = AnalyzeQuery(`index=main | append [ search index=child | where in(status,"404","500") ]`)
	if len(r.Errors) != 0 || len(r.Joins) != 1 || r.Joins[0].Subquery == nil {
		t.Fatalf("child: %#v", r)
	}
	child := r.Joins[0].Subquery
	if child.ExpressionIncomplete || len(child.Errors)+len(child.Warnings) != 0 || len(child.Conditions) != 2 {
		t.Fatalf("child scope: %#v", child)
	}
	assertWhereInFunction(t, child.Conditions[1])
}

func TestWhereInFunctionSearchBoundaryAndEscaping(t *testing.T) {
	for _, q := range []string{`search status IN ("a*","b?")`, `search where IN ("404","500")`} {
		r := AnalyzeQuery(q)
		if len(r.Errors)+len(r.Warnings) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 1 || r.Conditions[0].Context != PredicateSearch {
			t.Fatalf("search changed: %s %#v", q, r)
		}
	}
	r := AnalyzeQuery(`| where in('user-id',"a,b","a\\b\"c|d")`)
	if len(r.Errors)+len(r.Warnings) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 1 || r.Conditions[0].Field != "user-id" || r.Conditions[0].RHS.Items[0].Value != "a,b" || r.Conditions[0].RHS.Items[1].Source != `"a\\b\"c|d"` {
		t.Fatalf("escaping: %#v", r)
	}
}

func TestWhereInFunctionMalformedAndCancellation(t *testing.T) {
	for _, q := range []string{`| where in()`, `| where in(x)`, `| where in(x,)`, `| where in(x,"a"`, `| where "a" in()`, `| where in(x,"a") OR`, `| where x.1 IN ("ab")`} {
		for _, r := range []*ParseResult{ExtractConditions(q), ExtractConditionsContext(context.Background(), q)} {
			if len(r.Errors)+len(r.Warnings) == 0 || r.Expression != nil {
				t.Errorf("malformed extraction certified: %s %#v", q, r)
			}
		}
		for _, r := range []*SemanticQuery{AnalyzeQuery(q), AnalyzeQueryContext(context.Background(), q)} {
			if len(r.Errors)+len(r.Warnings) == 0 || r.Expression != nil {
				t.Errorf("malformed certified: %s %#v", q, r)
			}
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if len(ExtractConditionsContext(ctx, `| where in(x,"a","b")`).Errors) == 0 || len(AnalyzeQueryContext(ctx, `| where "a" in(x,y)`).Errors) == 0 {
		t.Fatal("cancellation ignored")
	}
	limits := defaultParseLimits()
	limits.maxWork = 4
	if len(analyzeQueryContext(context.Background(), `| where in(x,"a","b")`, limits).Errors) == 0 {
		t.Fatal("budget ignored")
	}
}

func TestWhereInFunctionDottedFieldsAndDecimalBoundaries(t *testing.T) {
	for _, q := range []string{`| where in('x.y',"ab")`, `| where 'x.y' IN ("ab")`, `| where NOT (in('x.y',"ab"))`} {
		r := AnalyzeQuery(q)
		if len(r.Errors)+len(r.Warnings) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 1 || r.Conditions[0].Field != "x.y" || r.Conditions[0].LHS.Kind != OperandField {
			t.Fatalf("quoted dot: %s %#v", q, r)
		}
	}
	r := AnalyzeQuery(`| where in(x,1.25,2.5)`)
	if len(r.Errors)+len(r.Warnings) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 1 || r.Conditions[0].RHS.Items[0].Kind != OperandNumber || r.Conditions[0].RHS.Items[0].Value != "1.25" {
		t.Fatalf("decimal: %#v", r)
	}
	r = AnalyzeQuery(`search x.y IN ("a*","b*")`)
	if len(r.Errors)+len(r.Warnings) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 1 || r.Conditions[0].Field != "x.y" || r.Conditions[0].Context != PredicateSearch {
		t.Fatalf("search dot: %#v", r)
	}
	r = AnalyzeQuery(`| where NOT in(x,"a") AND in(y,"b")`)
	if len(r.Errors)+len(r.Warnings) != 0 || len(r.Conditions) != 2 || !r.Conditions[0].Negated || r.Conditions[1].Negated || r.Expression.Operator != BooleanAnd {
		t.Fatalf("negation: %#v", r)
	}
	r = AnalyzeQuery(`| where in(x,"a")==true()`)
	if len(r.Errors)+len(r.Warnings) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 0 || r.Expression == nil || r.Expression.Scalar == nil || r.Expression.Scalar.Expression != `in(x,"a")==true()` {
		t.Fatalf("nested leakage: %#v", r)
	}
}

func TestWhereInFunctionScalarReadScope(t *testing.T) {
	r := AnalyzeQuery(`index=main | eval alias=original | where in(lower(alias),"a","b") | eval alias=other`)
	if len(r.Errors)+len(r.Warnings) != 0 || r.ExpressionIncomplete || r.Dataflow == nil || len(r.Dataflow.Stages) != 4 || r.Expression == nil || r.Expression.Operator != BooleanAnd || len(r.Expression.Children) != 2 {
		t.Fatalf("scalar scope: %#v", r)
	}
	scalar := r.Expression.Children[1].Scalar
	if scalar == nil || scalar.Expression != `in(lower(alias),"a","b")` || scalar.StageID != r.Dataflow.Stages[2].ID || scalar.InputScopeID != r.Dataflow.Stages[2].Inputs[0].ScopeID || scalar.InputScopeID == r.Dataflow.OutputScopeID {
		t.Fatalf("scalar read moved after overwrite: %#v", scalar)
	}
	data, _ := json.Marshal(r)
	var restored SemanticQuery
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	if restored.Expression.Children[1].Scalar.InputScopeID != scalar.InputScopeID || restored.Expression.Children[1].Scalar.Expression != scalar.Expression {
		t.Fatalf("semantic JSON scope: %#v", restored)
	}
}

func TestWhereInFunctionInfixListFieldBindings(t *testing.T) {
	r := AnalyzeQuery(`index=main | eval y=src | where x in(y,"b")`)
	if len(r.Errors)+len(r.Warnings) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 2 {
		t.Fatalf("field list: %#v", r)
	}
	rhs := r.Conditions[1].RHS
	if rhs == nil || len(rhs.Items) != 2 || rhs.Items[0].Kind != OperandField || rhs.Items[0].FieldBinding == nil || rhs.Items[0].FieldBinding.Kind != "binding" || len(r.Dataflow.Bindings) != 1 || rhs.Items[0].FieldBinding.BindingID != r.Dataflow.Bindings[0].ID || r.Dataflow.Bindings[0].Expression != "src" {
		t.Fatalf("list field binding: %#v", rhs)
	}
}

func TestWhereInFunctionKeywordFieldsAndLegacyEscapes(t *testing.T) {
	for _, field := range []string{"head", "where", "search", "eval", "stats", "table", "fields", "rename", "sort", "tail", "dedup", "span"} {
		r := AnalyzeQuery(`index=main | eval ` + field + `=1 | where in(` + field + `,1,2)`)
		if len(r.Errors)+len(r.Warnings) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 2 || r.Conditions[1].Field != field || r.Conditions[1].FieldBinding == nil || r.Conditions[1].FieldBinding.Kind != "binding" {
			t.Fatalf("keyword field: %s %#v", field, r)
		}
	}
	for _, atom := range []string{`in(x,"C:\\windows\temp","a\\\"b")`, `x IN ("C:\\windows\temp","a\\\"b")`} {
		r := AnalyzeQuery(`| where ` + atom)
		if len(r.Errors)+len(r.Warnings) != 0 || len(r.Conditions) != 1 || r.Conditions[0].RHS.Items[0].Value != "C:\\windows\temp" || r.Conditions[0].Alternatives[0] != `C:\\windows\temp` {
			t.Fatalf("legacy versus typed escapes: %s %#v", atom, r)
		}
	}
}

func TestWhereInFunctionParenthesizedListLegacyValues(t *testing.T) {
	r := AnalyzeQuery(`index=main | eval y=src | where x in(("a"),(y))`)
	if len(r.Errors)+len(r.Warnings) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 2 {
		t.Fatalf("parenthesized membership: %#v", r)
	}
	c := r.Conditions[1]
	if c.Value != "a" || len(c.Alternatives) != 2 || c.Alternatives[0] != "a" || c.Alternatives[1] != "y" || c.RHS.Items[0].Source != `("a")` || c.RHS.Items[1].Source != `(y)` || c.RHS.Items[1].FieldBinding == nil || c.RHS.Items[1].FieldBinding.Kind != "binding" {
		t.Fatalf("parenthesized value/source roles: %#v", c)
	}
}

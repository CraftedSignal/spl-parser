package spl

import (
	"context"
	"encoding/json"
	"testing"
)

// A complete scalar retains the predicate but is not statically validated by
// this package. len is documented for where in the SPL1 text-functions guide.
func TestComplexWherePreservedScalarPredicates(t *testing.T) {
	cases := []struct {
		query string
		want  bool
	}{
		{`index=x | where len(user)>2`, true},
		{`| where len(user)>2`, true},
		{`| where NOT user="alice"`, true},
		{`index=x | where user="alice" OR len(user)>2`, true},
		{`index=x | where NOT (len(user)>2 AND user="alice")`, true},
		{`index=x | where 5<10`, true},
		{`index=x | where user="alice" OR user="bob"`, false},
		{`index=x | where user="alice" | search NOT status=ok`, false},
		{`index=x | eval n=len(user) | where user="alice"`, false},
		{`index=x | eval n=len(user)`, false},
		{`| inputlookup users WHERE like(user,"a%")`, false},
		{`| inputlookup users WHERE like(user,"a%") | where user="alice"`, false},
		{`index=x | where match(user,"^a")`, true},
		{`index=x | where like(user,"a%")`, true},
		{`index=x | where cidrmatch("10.0.0.0/8",src)`, true},
		{`index=x | where NOT user="alice"`, true},
		{`index=x | where user="alice" | join user [search index=y | where len(user)>2]`, false},
	}
	for _, tc := range cases {
		t.Run(tc.query, func(t *testing.T) {
			for name, p := range map[string]*ParseResult{"extract": ExtractConditions(tc.query), "context": ExtractConditionsContext(context.Background(), tc.query)} {
				if len(p.Errors) > 0 || p.ExpressionIncomplete {
					t.Fatalf("%s: not complete: %v", name, p.Errors)
				}
				if got := HasComplexWhereConditions(p); got != tc.want {
					t.Errorf("%s: got %v want %v", name, got, tc.want)
				}
				data, err := json.Marshal(p)
				if err != nil {
					t.Fatal(err)
				}
				var restored ParseResult
				if err = json.Unmarshal(data, &restored); err != nil {
					t.Fatal(err)
				}
				if got := HasComplexWhereConditions(&restored); got != tc.want {
					t.Errorf("JSON: got %v want %v", got, tc.want)
				}
			}
		})
	}
	child := ExtractConditions(`index=x | join user [search index=y | where len(user)>2]`)
	if len(child.Joins) != 1 || child.Joins[0].Subsearch == nil {
		t.Fatal("missing child query")
	}
	if !HasComplexWhereConditions(child.Joins[0].Subsearch) {
		t.Fatal("child scalar where missed")
	}
}

func TestComplexWhereConservativeReconstructedTrees(t *testing.T) {
	scalar := func() *ConditionExpression {
		return &ConditionExpression{Operator: BooleanScalar, ConditionIndex: -1, Scalar: &ScalarPredicate{Expression: `len(user)>2`, Context: PredicateEval, PipeStage: 1, StageID: "missing"}}
	}
	for _, raw := range []string{
		`{"commands":["where"],"expression":{"operator":"scalar","scalar":{"expression":"len(user)>2","context":"eval","pipe_stage":1}}}`,
		`{"commands":["where"],"expression":{"operator":"scalar"}}`,
		`{"commands":["where"],"expression":{"operator":"and","children":[null]}}`,
		`{"commands":["where"],"expression":{"operator":"condition","condition_index":9}}`,
		`{"commands":["where"],"expression":{"operator":"future"}}`,
		`{"commands":["where"],"conditions":[{"field":"user","operator":"=","negated":true}]}`,
		`{"commands":["where"],"errors":["invalid predicate"]}`,
	} {
		var p ParseResult
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			t.Fatal(err)
		}
		if !HasComplexWhereConditions(&p) {
			t.Errorf("unsafe false for %s", raw)
		}
	}
	for _, p := range []*ParseResult{
		{Commands: []string{"where"}, Expression: scalar()},
		{Commands: []string{"where"}, ExpressionIncomplete: true},
		{Commands: []string{"where"}, Conditions: []Condition{{Field: "user", Operator: "=", Negated: true}}},
		{Commands: []string{"where"}, Errors: []string{"invalid predicate"}},
		{Commands: []string{"where"}, Expression: scalar(), Dataflow: &QueryDataflow{Stages: []DataflowStage{{ID: "missing", Command: "where"}, {ID: "missing", Command: "search"}}}},
	} {
		if !HasComplexWhereConditions(p) {
			t.Error("unresolved where should be conservative")
		}
	}
	// A known non-where scalar stays local to its stage. Removing its ID
	// loses that proof and must be conservative, even if other stages survive.
	known := scalar()
	known.Scalar.StageID = "input"
	p := &ParseResult{Commands: []string{"where"}, Expression: known, Dataflow: &QueryDataflow{Stages: []DataflowStage{{ID: "input", Command: "inputlookup"}, {ID: "filter", Command: "where"}}}}
	if HasComplexWhereConditions(p) {
		t.Fatal("inputlookup scalar borrowed where stage")
	}
	known.Scalar.StageID = ""
	if !HasComplexWhereConditions(p) {
		t.Fatal("missing scalar stage should be conservative")
	}
	leaf := &ConditionExpression{Operator: BooleanCondition}
	shared := &ParseResult{Commands: []string{"where"}, Conditions: []Condition{{Field: "user", Operator: "=", Value: "alice"}}, Expression: &ConditionExpression{Operator: BooleanOr, Children: []*ConditionExpression{leaf, leaf}}}
	if HasComplexWhereConditions(shared) {
		t.Fatal("shared equality subtree is not a cycle")
	}
	cycle := &ConditionExpression{Operator: BooleanAnd}
	cycle.Children = []*ConditionExpression{cycle}
	if !HasComplexWhereConditions(&ParseResult{Commands: []string{"where"}, Expression: cycle}) {
		t.Fatal("cycle should be conservative")
	}
	if HasComplexWhereConditions(&ParseResult{Expression: cycle}) {
		t.Fatal("no where must stay false")
	}
	// An iterative walk must handle manually reconstructed depth without recursion.
	deep := &ConditionExpression{Operator: BooleanCondition}
	for i := 0; i < 70000; i++ {
		deep = &ConditionExpression{Operator: BooleanAnd, Children: []*ConditionExpression{deep}}
	}
	if !HasComplexWhereConditions(&ParseResult{Commands: []string{"where"}, Conditions: []Condition{{Field: "user", Operator: "=", Value: "alice"}}, Expression: deep}) {
		t.Fatal("exhausted helper work should be conservative")
	}
}

func TestEventTypeRespectsFieldIdentity(t *testing.T) {
	cases := []struct{ query, want string }{
		{`EventCode=4688`, "windows_4688"}, {`EventID=4624`, "windows_4624"},
		{`eventcode=4688`, ""}, {`EVENTCODE=4688`, ""}, {`Eventcode=4688`, ""},
		{`eventid=4624`, ""}, {`EVENTID=4624`, ""}, {`EventId=4624`, ""},
		{`sourcetype=*SYSMON* EventCode=1`, "sysmon_1"},
		{`Sourcetype=*sysmon* EventCode=1`, ""}, {`SOURCETYPE=*sysmon* EventCode=3`, ""},
		{`eventcode=4688 EventCode=4624`, "windows_4624"},
		{`EventCode IN (4624,4625)`, "windows_4624"},
		{`NOT EventCode=4688 EventID=4625`, "windows_4625"},
	}
	for _, tc := range cases {
		p := ExtractConditions(tc.query)
		if len(p.Errors) > 0 || p.ExpressionIncomplete {
			t.Fatalf("not complete %s: %v", tc.query, p.Errors)
		}
		if got := GetEventTypeFromConditions(p); got != tc.want {
			t.Errorf("%s: got %q want %q", tc.query, got, tc.want)
		}
	}
}

func TestComplexWhereMalformedQueryAndNoWhereControl(t *testing.T) {
	p := ExtractConditions(`index=x | where user="alice" )`)
	if !p.ExpressionIncomplete {
		t.Fatal("expected malformed query diagnostic")
	}
	if !HasComplexWhereConditions(p) {
		t.Fatal("malformed where must stay conservative")
	}
	if HasComplexWhereConditions(&ParseResult{Errors: []string{"invalid query"}}) {
		t.Fatal("errors alone do not establish a where stage")
	}
}

package spl

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func assertLookupScope(t *testing.T, flow *QueryDataflow, stageID, scopeID string) {
	t.Helper()
	var stage DataflowStage
	var scope FieldScope
	var index int = -1
	for i, s := range flow.Stages {
		if s.ID == stageID {
			stage = s
			index = i
		}
	}
	for _, s := range flow.Scopes {
		if s.ID == scopeID {
			scope = s
		}
	}
	if index < 0 || stage.Command != "inputlookup" || len(stage.Inputs) != 1 || scopeID == "" || scope.ID != scopeID || scope.Mode != "opaque" || scope.ParentID != "" || len(scope.BindingIDs) != 0 || scopeID == stage.Inputs[0].ScopeID || scopeID == stage.OutputScopeID {
		t.Fatalf("invalid lookup predicate scope: stage=%#v scope=%#v", stage, scope)
	}
	if index > 0 && stage.Inputs[0].ScopeID != flow.Stages[index-1].OutputScopeID {
		t.Fatalf("lookup lost prior input: %#v", stage)
	}
}

func TestInputlookupPredicateOwnership(t *testing.T) {
	for _, option := range []string{"", "append=false ", "append=true "} {
		for _, prefix := range []string{"", `eval host="constant" | `, `eval host=origin | `} {
			query := prefix + `inputlookup ` + option + `users.csv where host="lookup" AND status=2`
			t.Run(query, func(t *testing.T) {
				values := []any{ExtractConditions(query), ExtractConditionsContext(context.Background(), query), AnalyzeQuery(query), AnalyzeQueryContext(context.Background(), query)}
				for _, value := range values {
					data, err := json.Marshal(value)
					if err != nil {
						t.Fatal(err)
					}
					var got struct {
						Conditions           []Condition     `json:"conditions"`
						Dataflow             *QueryDataflow  `json:"dataflow"`
						Errors               []string        `json:"errors"`
						Expression           json.RawMessage `json:"expression"`
						ExpressionIncomplete bool            `json:"expression_incomplete"`
					}
					if err := json.Unmarshal(data, &got); err != nil {
						t.Fatal(err)
					}
					if len(got.Errors) != 0 || got.Dataflow == nil || got.Dataflow.Complete || got.ExpressionIncomplete {
						t.Fatalf("%T: %s", value, data)
					}
					var expr struct {
						Operator BooleanOperator `json:"operator"`
						Children []struct {
							Operator       BooleanOperator `json:"operator"`
							ConditionIndex int             `json:"condition_index"`
							Condition      *Condition      `json:"condition"`
						} `json:"children"`
					}
					if err := json.Unmarshal(got.Expression, &expr); err != nil || expr.Operator != BooleanAnd || len(expr.Children) != 2 || expr.Children[0].Operator != BooleanCondition {
						t.Fatalf("%T: expression %s: %v", value, got.Expression, err)
					}
					if _, raw := value.(*ParseResult); raw {
						if expr.Children[0].ConditionIndex != 0 {
							t.Fatalf("host index: %s", got.Expression)
						}
					} else if expr.Children[0].Condition == nil || expr.Children[0].Condition.Field != "host" {
						t.Fatalf("semantic host leaf: %s", got.Expression)
					}
					var found int
					for _, c := range got.Conditions {
						if c.Field == "host" {
							found++
							assertLookupScope(t, got.Dataflow, c.StageID, c.InputScopeID)
							if c.Context != PredicateSearch || c.Operator != "=" || c.Value != "lookup" || c.FieldBinding == nil || c.FieldBinding.Kind != "unknown" || c.FieldBinding.BindingID != "" || c.IsComputed || c.SourceField != "" || c.LHS == nil || c.LHS.FieldBinding == nil || c.LHS.FieldBinding.Kind != "unknown" || c.StageID == "" || c.FieldBinding.ScopeID != c.InputScopeID || c.LHS.FieldBinding.ScopeID != c.InputScopeID || c.LHS.FieldBinding.BindingID != "" || c.RHS == nil || c.RHS.Kind != OperandString || c.RHS.FieldBinding != nil {
								t.Errorf("%T: unexpected condition: %+v", value, c)
							}
						}
					}
					if found != 1 {
						t.Errorf("%T: found %d host conditions: %s", value, found, data)
					}
				}
			})
		}
	}
}

func TestInputlookupTopologyAndCompatibility(t *testing.T) {
	for _, option := range []string{"", "append=false ", "append=true "} {
		for _, local := range []string{"", ` where host="local"`} {
			query := `eval host=origin | inputlookup ` + option + `users.csv` + local + ` | where host="later"`
			r := ExtractConditions(query)
			if len(r.Errors) != 0 || r.Dataflow == nil || len(r.Dataflow.Stages) != 3 {
				t.Fatalf("%s: %#v", query, r)
			}
			stage := r.Dataflow.Stages[1]
			if stage.Command != "inputlookup" || strings.TrimSpace(stage.Source) != `inputlookup `+option+`users.csv`+local || len(stage.Inputs) != 1 {
				t.Fatalf("stage: %#v", stage)
			}
			var out FieldScope
			for _, s := range r.Dataflow.Scopes {
				if s.ID == stage.OutputScopeID {
					out = s
				}
			}
			if out.Mode != "opaque" || out.ParentID != stage.Inputs[0].ScopeID {
				t.Fatalf("output: %#v", out)
			}
			var resource, later, localCount int
			for _, c := range r.Conditions {
				switch c.Field {
				case "_spl.inputlookup":
					resource++
					if c.Value != "users.csv" || c.Context != PredicateResource {
						t.Fatalf("resource: %#v", c)
					}
				case "host":
					if c.Value == "later" {
						later++
						if c.FieldBinding == nil || c.FieldBinding.Kind != "unknown" || c.InputScopeID != stage.OutputScopeID || !c.IsComputed || c.SourceField != "origin" {
							t.Fatalf("later: %#v", c)
						}
					}
					if c.Value == "local" {
						localCount++
						if c.InputScopeID == stage.OutputScopeID || c.InputScopeID == stage.Inputs[0].ScopeID {
							t.Fatalf("local scope: %#v", c)
						}
						var scope FieldScope
						for _, s := range r.Dataflow.Scopes {
							if s.ID == c.InputScopeID {
								scope = s
							}
						}
						if scope.Mode != "opaque" || scope.ParentID != "" {
							t.Fatalf("predicate scope: %#v", scope)
						}
					}
				}
			}
			expected := 0
			if local != "" {
				expected = 1
			}
			if resource != 1 || later != 1 || localCount != expected {
				t.Fatalf("conditions: %#v", r.Conditions)
			}
			if len(stage.BindingIDs) != 0 {
				t.Fatalf("lookup invented bindings: %#v", stage)
			}
			if r.Dataflow.Complete || r.ExpressionIncomplete {
				t.Fatalf("completeness: %#v", r)
			}
			localDiagnostics, downstreamDiagnostics, unsupported := 0, 0, 0
			for _, d := range r.Dataflow.Diagnostics {
				if d.Code == "unsupported_stage_dataflow" && d.StageID == stage.ID {
					unsupported++
				}
				if d.Code == "unresolved_field_binding" && d.StageID == stage.ID {
					localDiagnostics++
				}
				if d.Code == "unresolved_field_binding" && d.StageID == r.Dataflow.Stages[2].ID {
					downstreamDiagnostics++
				}
			}
			if unsupported != 1 || localDiagnostics != expected || downstreamDiagnostics != 1 {
				t.Fatalf("diagnostics: %#v", r.Dataflow.Diagnostics)
			}
			classified, err := ClassifyPipelineStagesContext(context.Background(), query)
			if err != nil || len(classified) != 3 || classified[0].CommandType != "eval" || classified[1].CommandType != "inputlookup" || classified[2].CommandType != "where" {
				t.Fatalf("classification: %#v %v", classified, err)
			}
		}
	}
	for _, tc := range []struct{ query, kind string }{{`eval host=origin | where host="x"`, "binding"}, {`eval host=origin | mysterycmd foo | where host="x"`, "unknown"}} {
		r := ExtractConditions(tc.query)
		var c Condition
		for _, v := range r.Conditions {
			if v.Field == "host" {
				c = v
			}
		}
		if c.FieldBinding == nil || c.FieldBinding.Kind != tc.kind || !c.IsComputed || c.SourceField != "origin" {
			t.Fatalf("compatibility %s: %#v", tc.query, c)
		}
	}
}

func TestInputlookupChildPredicateOwnership(t *testing.T) {
	for _, query := range []string{`eval host=origin | append [ inputlookup users.csv where host="lookup" ]`, `eval host=origin | join id [ inputlookup users.csv where host="lookup" ]`, `eval host=origin | append [ inputlookup users.csv where host="lookup" | append [ inputlookup users.csv where host="lookup" ] ]`} {
		r := ExtractConditions(query)
		if len(r.Errors) != 0 || len(r.Joins) != 1 || r.Joins[0].Subsearch == nil {
			t.Fatalf("%s: %#v", query, r)
		}
		child := r.Joins[0].Subsearch
		for child != nil {
			var found int
			for _, c := range child.Conditions {
				if c.Field == "host" {
					found++
					assertLookupScope(t, child.Dataflow, c.StageID, c.InputScopeID)
					if c.FieldBinding == nil || c.FieldBinding.Kind != "unknown" || c.FieldBinding.ScopeID != c.InputScopeID || c.IsComputed || c.SourceField != "" {
						t.Fatalf("child: %#v", c)
					}
				}
			}
			if found != 1 {
				t.Fatalf("child conditions: %#v", child.Conditions)
			}
			if len(child.Joins) == 0 {
				break
			}
			child = child.Joins[0].Subsearch
		}
	}
}

func TestInputlookupScalarAndCancellation(t *testing.T) {
	r := ExtractConditions(`eval host=origin | inputlookup users where host="a" XOR host="b"`)
	scalars := collectBooleanScalars(r.Expression)
	if len(r.Errors) != 0 || len(scalars) != 1 || scalars[0].Expression != `host="a" XOR host="b"` || scalars[0].StageID != r.Dataflow.Stages[1].ID || scalars[0].Context != PredicateSearch {
		t.Fatalf("scalar: %#v %#v", r, scalars)
	}
	assertLookupScope(t, r.Dataflow, scalars[0].StageID, scalars[0].InputScopeID)
	// This computation currently enters recovery; it is not evidence of scalar support.
	computed := ExtractConditions(`eval host=origin | inputlookup users where host=lower(origin)`)
	if len(computed.Errors) != 0 || !computed.ExpressionIncomplete || computed.Expression != nil {
		t.Fatalf("computation recovery changed: %#v", computed)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := ExtractConditionsContext(ctx, `inputlookup users where host="x"`); len(got.Errors) == 0 || got.Dataflow != nil || len(got.Conditions) != 0 {
		t.Fatalf("cancel: %#v", got)
	}
	if stages, err := ClassifyPipelineStagesContext(ctx, `inputlookup users where host="x"`); err == nil || stages != nil {
		t.Fatalf("classify cancellation: %#v %v", stages, err)
	}
}

// These parser-accepted expressions are structural controls, not execution claims.
func TestInputlookupPredicateShapes(t *testing.T) {
	r := ExtractConditions(`eval host=origin | inputlookup users where (host="a" OR status=2) AND NOT kind=bad`)
	if len(r.Errors) != 0 || r.ExpressionIncomplete || r.Expression == nil || r.Expression.Operator != BooleanAnd || len(r.Conditions) != 4 {
		t.Fatalf("group: %#v", r)
	}
	for _, c := range r.Conditions {
		if c.Context == PredicateSearch && (c.FieldBinding == nil || c.FieldBinding.Kind != "unknown" || c.IsComputed || c.SourceField != "") {
			t.Fatalf("group condition: %#v", c)
		}
	}
	if r.Conditions[0].RHS.Kind != OperandString || r.Conditions[1].RHS.Kind != OperandNumber || !r.Conditions[2].Negated || r.Conditions[2].RHS.Kind != OperandBare {
		t.Fatalf("typed predicates: %#v", r.Conditions)
	}
}

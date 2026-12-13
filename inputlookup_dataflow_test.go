package spl

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestInputlookupPredicateOwnership(t *testing.T) {
	for _, option := range []string{"", "append=false ", "append=true "} {
		for _, prefix := range []string{"", `eval host="constant" | `, `eval host=origin | `} {
			query := prefix + `inputlookup ` + option + `users.csv where host="lookup"`
			t.Run(query, func(t *testing.T) {
				values := []any{ExtractConditions(query), ExtractConditionsContext(context.Background(), query), AnalyzeQuery(query), AnalyzeQueryContext(context.Background(), query)}
				for _, value := range values {
					data, err := json.Marshal(value)
					if err != nil {
						t.Fatal(err)
					}
					var got struct {
						Conditions []Condition    `json:"conditions"`
						Dataflow   *QueryDataflow `json:"dataflow"`
						Errors     []string       `json:"errors"`
					}
					if err := json.Unmarshal(data, &got); err != nil {
						t.Fatal(err)
					}
					if len(got.Errors) != 0 || got.Dataflow == nil {
						t.Fatalf("%T: %s", value, data)
					}
					var found int
					for _, c := range got.Conditions {
						if c.Field == "host" {
							found++
							if c.Context != PredicateSearch || c.Operator != "=" || c.Value != "lookup" || c.FieldBinding == nil || c.FieldBinding.Kind != "unknown" || c.FieldBinding.BindingID != "" || c.IsComputed || c.SourceField != "" || c.LHS == nil || c.LHS.FieldBinding == nil || c.LHS.FieldBinding.Kind != "unknown" {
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
			codes := map[string]bool{}
			for _, d := range r.Dataflow.Diagnostics {
				codes[d.Code] = true
			}
			if !codes["unsupported_stage_dataflow"] || !codes["unresolved_field_binding"] {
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
					if c.FieldBinding == nil || c.FieldBinding.Kind != "unknown" || c.IsComputed || c.SourceField != "" {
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
	if len(r.Errors) != 0 || len(scalars) != 1 || scalars[0].Expression != `host="a" XOR host="b"` || scalars[0].InputScopeID == "" || scalars[0].InputScopeID == r.Dataflow.Stages[1].Inputs[0].ScopeID {
		t.Fatalf("scalar: %#v %#v", r, scalars)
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

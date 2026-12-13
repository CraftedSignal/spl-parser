package spl

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

// Authored independently against official documentation before observing this
// implementation. Names are sets; inline namespaces are explicitly unverified.
func TestMakeresultsIndependentFiniteExpectations(t *testing.T) {
	data, err := os.ReadFile("testdata/makeresults-static-expectations.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []struct {
			ID, Query, Context string
			OuterQuery         string `json:"outer_query"`
			Expected           struct {
				Kind, Mode             string
				Complete               *bool
				GeneratedFields        []string            `json:"generated_fields"`
				UnknownFields          []string            `json:"unknown_fields"`
				AbsentFields           []string            `json:"absent_fields"`
				FinalKnownFields       []string            `json:"final_known_fields"`
				FinalAbsentFields      []string            `json:"final_absent_fields"`
				FinalProducers         map[string]string   `json:"final_producers"`
				ReferenceProducerPaths map[string][]string `json:"reference_producer_paths"`
				ReferenceOwnership     map[string]string   `json:"reference_ownership"`
				HistoricalProducers    []string            `json:"historical_producers"`
			}
		}
	}
	if err = json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 58 {
		t.Fatalf("authored fixture inventory changed: %d", len(fixture.Cases))
	}
	for _, tc := range fixture.Cases {
		t.Run(tc.ID, func(t *testing.T) {
			query := tc.Query
			if tc.Context == "child" {
				query = tc.OuterQuery
				if query == "" {
					query = "index=parent [" + tc.Query + "]"
				}
			}
			nativeErrors := &errorListener{}
			parser := NewSPLParser(antlr.NewCommonTokenStream(NewSPLLexer(antlr.NewInputStream(query)), antlr.TokenDefaultChannel))
			parser.RemoveErrorListeners()
			parser.AddErrorListener(nativeErrors)
			parser.Root()
			rejected := len(nativeErrors.errors) > 0
			if tc.Expected.Kind == "invalid" && !rejected {
				t.Fatal("native parser lost invalid source diagnostic")
			}
			if rejected {
				assertClassifierSyntaxFailure(t, query)
			} else if len(ClassifyPipelineStages(query)) == 0 {
				t.Fatal("valid native parse lost classification")
			}
			for api, view := range statsAliasViews(t, query) {
				t.Run(api, func(t *testing.T) {
					if tc.Expected.Kind == "invalid" || rejected {
						// Valid JSON outside the documented payload shape and unknown formats
						// may be rejected. Such rejection must be explicit and authoritative.
						if len(view.Errors) == 0 || view.Dataflow != nil || !view.ExpressionIncomplete || len(view.Expression) != 0 {
							t.Fatalf("native rejection lost: %+v", view)
						}
						if tc.Expected.Kind != "invalid" && tc.Expected.Kind != "schema_unknown" {
							t.Fatalf("unexpected native rejection: %v", view.Errors)
						}
						return
					}
					if len(view.Errors) != 0 || view.Dataflow == nil {
						t.Fatalf("missing public representation: %v", view.Errors)
					}
					target := &view
					if tc.Context == "child" {
						if len(view.Subsearches) == 0 {
							t.Fatal("missing independently owned child")
						}
						target = view.Subsearches[0]
					}
					flow := target.Dataflow
					if flow == nil || len(flow.Stages) == 0 {
						t.Fatal("missing local query graph")
					}
					stage := flow.Stages[0]
					if tc.Expected.Kind == "generator" {
						for _, condition := range target.Conditions {
							if condition.PipeStage == stage.PipeStage {
								t.Fatalf("generator command contents became predicates: %+v", condition)
							}
						}
					}
					if tc.Expected.Kind == "search" {
						if stage.Command != "search" {
							t.Fatalf("search reclassified: %+v", stage)
						}
						return
					}
					if stage.Command != "makeresults" || len(stage.Inputs) != 0 {
						t.Fatalf("source lost zero-input ownership: %+v", stage)
					}
					var scope FieldScope
					for _, candidate := range flow.Scopes {
						if candidate.ID == stage.OutputScopeID {
							scope = candidate
						}
					}
					if scope.ParentID != "" {
						t.Fatalf("source inherits parent: %+v", scope)
					}
					if tc.Expected.Complete != nil {
						wantMode := "opaque"
						if *tc.Expected.Complete {
							wantMode = "closed"
						}
						if scope.Mode != wantMode {
							t.Fatalf("source scope=%s want %s", scope.Mode, wantMode)
						}
						if !*tc.Expected.Complete && flow.Complete {
							t.Fatal("unverified source namespace marked complete")
						}
					}
					names := map[string]bool{}
					for _, binding := range flow.Bindings {
						if binding.StageID == stage.ID {
							if binding.Kind != "generated" || binding.InputScopeID != "" {
								t.Fatalf("wrong generated producer: %+v", binding)
							}
							names[binding.Field] = true
						}
					}
					for _, field := range tc.Expected.GeneratedFields {
						if !names[field] {
							t.Errorf("missing authored ownership for %q: %v", field, names)
						}
					}
					// The approved projection promises payload-declared fields only;
					// an opaque remainder never authorizes invented binding names.
					if tc.Expected.Kind == "generator" && len(names) != len(tc.Expected.GeneratedFields) {
						t.Fatalf("closed schema added fields: %v", names)
					}
					for _, field := range tc.Expected.AbsentFields {
						if kind, _ := makeresultsFixtureLookup(flow, stage.OutputScopeID, field); kind != "absent" {
							t.Errorf("%q source ownership=%s want absent", field, kind)
						}
					}
					for _, field := range tc.Expected.UnknownFields {
						if kind, _ := makeresultsFixtureLookup(flow, stage.OutputScopeID, field); kind != "unknown" {
							t.Errorf("%q source ownership=%s want unknown", field, kind)
						}
					}
					for _, field := range tc.Expected.FinalKnownFields {
						if kind, _ := makeresultsFixtureLookup(flow, flow.OutputScopeID, field); kind != "binding" {
							t.Errorf("final %q ownership=%s", field, kind)
						}
					}
					for _, field := range tc.Expected.FinalAbsentFields {
						if kind, _ := makeresultsFixtureLookup(flow, flow.OutputScopeID, field); kind != "absent" {
							t.Errorf("final %q ownership=%s want absent", field, kind)
						}
					}
					for field, path := range tc.Expected.FinalProducers {
						_, binding := makeresultsFixtureLookup(flow, flow.OutputScopeID, field)
						if binding == nil {
							t.Fatalf("final producer missing for %s", field)
						}
						got := makeresultsFixtureProducer(flow, *binding, strings.Contains(path, "assignment/"))
						if got != strings.TrimPrefix(strings.TrimPrefix(path, "root/"), "child/") {
							t.Errorf("final %s producer=%s want %s", field, got, path)
						}
					}
					for reference, paths := range tc.Expected.ReferenceProducerPaths {
						parts := strings.SplitN(reference, ":", 2)
						number, _ := strconv.Atoi(strings.TrimPrefix(parts[0], "stage/"))
						var binding *FieldBinding
						if strings.HasPrefix(parts[1], "rhs:") {
							for _, candidate := range flow.Bindings {
								if candidate.StageID == flow.Stages[number].ID && candidate.Ordinal == 0 {
									_, binding = makeresultsFixtureLookup(flow, candidate.InputScopeID, strings.TrimPrefix(parts[1], "rhs:"))
									break
								}
							}
						} else {
							for _, condition := range target.Conditions {
								if condition.PipeStage == number && condition.Field == parts[1] && condition.FieldBinding != nil {
									for i := range flow.Bindings {
										if flow.Bindings[i].ID == condition.FieldBinding.BindingID {
											binding = &flow.Bindings[i]
										}
									}
								}
							}
						}
						var actual []string
						for binding != nil {
							actual = append(actual, makeresultsFixtureProducer(flow, *binding, strings.Contains(strings.Join(paths, " "), "assignment/")))
							if binding.Kind != "alias" && binding.Kind != "passthrough" {
								break
							}
							name := binding.Field
							if binding.Kind == "alias" {
								name = binding.Expression
							}
							_, binding = makeresultsFixtureLookup(flow, binding.InputScopeID, name)
						}
						if !reflect.DeepEqual(actual, paths) {
							t.Errorf("reference %s producers=%v want %v", reference, actual, paths)
						}
					}
					for reference, want := range tc.Expected.ReferenceOwnership {
						parts := strings.SplitN(reference, ":", 2)
						number, _ := strconv.Atoi(strings.TrimPrefix(parts[0], "stage/"))
						found := false
						for _, condition := range target.Conditions {
							if condition.PipeStage == number && condition.Field == parts[1] {
								found = true
								if condition.FieldBinding == nil || condition.FieldBinding.Kind != want {
									t.Errorf("reference %s ownership=%+v want %s", reference, condition.FieldBinding, want)
								}
							}
						}
						if !found {
							t.Errorf("missing reference %s", reference)
						}
					}
					for _, history := range tc.Expected.HistoricalProducers {
						found := false
						for _, binding := range flow.Bindings {
							if makeresultsFixtureProducer(flow, binding, false)+":"+binding.Field == history {
								found = true
							}
						}
						if !found {
							t.Errorf("missing historical producer %s", history)
						}
					}
				})
			}
		})
	}
}

// Read only the serialized graph. No parser builder, expression evaluator, or
// production scope lookup is used to calculate the independent expectations.
func makeresultsFixtureLookup(flow *QueryDataflow, scopeID, field string) (string, *FieldBinding) {
	for hops := 0; scopeID != "" && hops < len(flow.Scopes); hops++ {
		var scope *FieldScope
		for i := range flow.Scopes {
			if flow.Scopes[i].ID == scopeID {
				scope = &flow.Scopes[i]
				break
			}
		}
		if scope == nil {
			return "unknown", nil
		}
		for i := len(scope.BindingIDs) - 1; i >= 0; i-- {
			for j := range flow.Bindings {
				binding := &flow.Bindings[j]
				if binding.ID == scope.BindingIDs[i] && binding.Field == field {
					return "binding", binding
				}
			}
		}
		if scope.Mode == "closed" {
			return "absent", nil
		}
		if scope.Mode == "opaque" {
			return "unknown", nil
		}
		for _, removed := range scope.RemovedFields {
			if removed == field {
				return "absent", nil
			}
		}
		scopeID = scope.ParentID
	}
	return "unknown", nil
}

func makeresultsFixtureProducer(flow *QueryDataflow, binding FieldBinding, ordinal bool) string {
	for _, stage := range flow.Stages {
		if stage.ID == binding.StageID {
			if ordinal && binding.Kind == "assignment" {
				return fmt.Sprintf("stage/%d:assignment/%d:%s", stage.PipeStage, binding.Ordinal, stage.Command)
			}
			return fmt.Sprintf("stage/%d:%s", stage.PipeStage, stage.Command)
		}
	}
	return "missing"
}

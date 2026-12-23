package spl

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

// Authored before production: grammar omission, partial decoding, joined trivia,
// count-policy bypass, concrete wildcard aliases, lost source/child ownership and
// partial resource output are independent failure modes. SPL1 count/syntax rules
// do not establish wildcard expansion or backend execution.
func TestRenameMiddleWildcardFinite(t *testing.T) {
	sources := []string{"pre", "pre*mid", "pre*mid*post", "pre*mid*post*lastpart"}
	destinations := []string{"out", "out*end", "out*tail*end", "out*tail*end*finalpart"}
	for i, source := range sources {
		for j, destination := range destinations {
			stage := "rename " + source + " AS " + destination
			t.Run(fmt.Sprintf("%d_%d", i, j), func(t *testing.T) {
				checkRenameWildcardQuery(t, "index=x | "+stage, stage, i != j, i != 0 || j != 0)
			})
		}
	}
}

func TestRenameMiddleWildcardAuthored(t *testing.T) {
	for _, tc := range []struct{ stage, source, destination string }{
		{"rename pre*mid*post AS out*tail*end", "pre*mid*post", "out*tail*end"},
		{"ReNaMe _pre1*mid2*_post3 as _out1*tail2*_end3", "_pre1*mid2*_post3", "_out1*tail2*_end3"},
		{"rename pre*mid AS out*tail", "pre*mid", "out*tail"},
	} {
		t.Run(tc.stage, func(t *testing.T) {
			checkRenameMiddleWildcardAuthored(t, tc.stage, tc.source, tc.destination)
		})
	}
}

func TestRenameTrailingWildcardAfterMiddleSegments(t *testing.T) {
	for _, tc := range []struct{ stage, source, destination string }{
		{"rename pre*mid* AS out*tail*", "pre*mid*", "out*tail*"},
		{"rename pre*mid*post* AS out*tail*end*", "pre*mid*post*", "out*tail*end*"},
	} {
		t.Run(tc.stage, func(t *testing.T) {
			checkRenameMiddleWildcardAuthored(t, tc.stage, tc.source, tc.destination)
		})
	}
	for _, stage := range []string{
		"rename pre*mid* AS out*tail",
		"rename pre*mid AS out*tail*end*",
	} {
		t.Run(stage, func(t *testing.T) {
			checkRenameWildcardQuery(t, "index=x | "+stage, stage, true, true)
		})
	}
}

func checkRenameMiddleWildcardAuthored(t *testing.T, authoredStage, expectedSource, expectedDestination string) {
	t.Helper()
	query := "index=x | " + authoredStage
	checkRenameWildcardQuery(t, query, authoredStage, false, true)
	listener := &errorListener{}
	parser := NewSPLParser(antlr.NewCommonTokenStream(NewSPLLexer(antlr.NewInputStream(query)), antlr.TokenDefaultChannel))
	parser.RemoveErrorListeners()
	parser.AddErrorListener(listener)
	root := parser.Root()
	if len(listener.errors) > 0 {
		t.Fatalf("clean authored syntax: %v", listener.errors)
	}
	specs := root.Query().AllPipelineStage()[1].RenameCommand().AllRenameSpec()
	if len(specs) != 1 || specs[0].GetChildCount() != 3 || specs[0].AS() == nil || specs[0].AS().GetSymbol().GetTokenIndex() < 0 {
		t.Fatalf("pair ownership: %v", specs)
	}
	source, destination := renameSpecNames(specs[0], nil)
	if source != expectedSource || destination != expectedDestination {
		t.Fatalf("decoded pair: %q %q", source, destination)
	}
	for api, v := range statsAliasViews(t, query) {
		stage := v.Dataflow.Stages[1]
		if stage.Source != " "+authoredStage || stage.Command != "rename" || stage.Effect != "opaque" || len(stage.BindingIDs) != 0 {
			t.Errorf("%s opaque authored stage: %+v", api, stage)
		}
		for _, b := range v.Dataflow.Bindings {
			if b.StageID == stage.ID {
				t.Errorf("%s wildcard binding fabricated: %+v", api, b)
			}
		}
	}
	if aliases := ExtractConditions(query).FieldAliases; len(aliases) != 0 {
		t.Errorf("wildcard concrete aliases: %v", aliases)
	}
}

func TestRenameMiddleWildcardPairsAndPrecedence(t *testing.T) {
	for _, tc := range []struct {
		stage   string
		invalid bool
	}{
		{"rename pre*mid AS out*tail foo*bar AS baz*qux", false},
		{"rename pre*mid*post AS out*tail*end, foo AS bar", false},
		{"rename pre*mid*post AS out*end, A AS B A AS C", true},
		{"rename pre*mid AS out*tail foo*bar*baz AS qux*end", true},
		{"rename pre*mid AS out*tail, pre*mid AS other*tail", false},
	} {
		t.Run(tc.stage, func(t *testing.T) { checkRenameWildcardQuery(t, "index=x | "+tc.stage, tc.stage, tc.invalid, true) })
	}
}

func TestRenameMiddleWildcardExcludedAndGaps(t *testing.T) {
	// Excluded from this new arm, not a vendor-invalidity claim. Existing quoted
	// and fieldName alternatives retain their separate historical coverage.
	for _, operand := range []string{
		"pre *mid*post", "pre* mid*post", "pre*mid *post", "pre*mid* post",
		"pre*mid```comment```*post", "pre*mid\\\n*post", "pre*mid\u00a0*post",
		"pre.mid*mid*post", "pre::mid*mid*post",
		"pre*2*post", "2pre*mid*post", "pré*mid*post", "pre{}*mid*post",
		"<<FIELD>>*mid*post", "*pre*mid", "pre**mid*post",
		"pre*AS*post",
	} {
		t.Run(operand, func(t *testing.T) {
			query := "index=x | rename " + operand + " AS out*tail*end"
			if errors := transactionNativeErrors(query); len(errors) == 0 {
				t.Error("excluded operand accepted natively")
			}
			assertClassifierSyntaxFailure(t, query)
			for api, v := range statsAliasViews(t, query) {
				if !v.ExpressionIncomplete || len(v.Expression) != 0 || v.Dataflow != nil {
					t.Errorf("%s excluded operand became authoritative: %+v", api, v)
				}
			}
		})
	}
	// AS spacing is outside the operand and stays permitted.
	checkRenameWildcard(t, "rename pre*mid*post\tAS\tout*tail*end", false, true)
}

func TestRenameMiddleWildcardOwnedChildren(t *testing.T) {
	for _, stage := range []string{"rename pre*mid*post AS out*tail*end", "rename pre*mid*post AS out*end"} {
		invalid := strings.HasSuffix(stage, "out*end")
		checkRenameMiddleWildcardOwnedChildren(t, stage, invalid)
	}
}

func checkRenameMiddleWildcardOwnedChildren(t *testing.T, stage string, invalid bool) {
	t.Helper()
	for _, query := range []string{
		"index=parent [search index=child | " + stage + "]",
		"index=parent | append [search index=child | " + stage + "]",
		"index=parent | join key [search index=child | " + stage + "]",
	} {
		t.Run(query, func(t *testing.T) {
			if invalid {
				assertClassifierSyntaxFailure(t, query)
			} else if len(ClassifyPipelineStages(query)) == 0 {
				t.Error("clean child classification rejected")
			}
			for api, v := range statsAliasViews(t, query) {
				var child *statsAliasView
				if len(v.Subsearches) > 0 {
					child = v.Subsearches[0]
				} else if len(v.Joins) > 0 {
					child = v.Joins[0].Subquery
				}
				if child == nil {
					t.Fatalf("%s child lost", api)
				}
				if invalid {
					checkRenameWildcardRejected(t, api, v)
					checkRenameWildcardRejected(t, api+" child", *child)
				} else {
					if len(v.Errors) != 0 || v.ExpressionIncomplete || len(child.Errors) != 0 || child.ExpressionIncomplete || child.Dataflow == nil {
						t.Fatalf("%s clean child lost: %+v", api, v)
					}
					found := false
					for _, s := range child.Dataflow.Stages {
						if s.Command == "rename" {
							found = true
							if strings.TrimSpace(s.Source) != stage || s.Effect != "opaque" || len(s.BindingIDs) != 0 {
								t.Errorf("%s child opacity/source: %+v", api, s)
							}
						}
					}
					if !found {
						t.Errorf("%s child rename lost", api)
					}
				}
			}
		})
	}
}

func TestRenameMiddleWildcardResources(t *testing.T) {
	checkRenameMiddleWildcardResources(t, "index=x | rename pre*mid*post AS out*tail*end")
}

func checkRenameMiddleWildcardResources(t *testing.T, query string) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if r := ExtractConditionsContext(ctx, query); len(r.Errors) == 0 || len(r.Conditions) != 0 || r.Dataflow != nil {
		t.Errorf("canceled extraction: %+v", r)
	}
	if r := AnalyzeQueryContext(ctx, query); len(r.Errors) == 0 || len(r.Conditions) != 0 || r.Dataflow != nil {
		t.Errorf("canceled semantic: %+v", r)
	}
	if stages, err := ClassifyPipelineStagesContext(ctx, query); stages != nil || err == nil {
		t.Errorf("canceled classifier: %v %v", stages, err)
	}
	limits := defaultParseLimits()
	limits.maxWork = 1
	if r := extractConditionsContext(context.Background(), query, limits); len(r.Errors) == 0 || !strings.Contains(fmt.Sprint(r.Errors), "work") || len(r.Conditions) != 0 || r.Dataflow != nil {
		t.Errorf("tiny work extraction: %+v", r)
	}
	if r := analyzeQueryContext(context.Background(), query, limits); len(r.Errors) == 0 || !strings.Contains(fmt.Sprint(r.Errors), "work") || len(r.Conditions) != 0 || r.Dataflow != nil {
		t.Errorf("tiny work semantic: %+v", r)
	}
}

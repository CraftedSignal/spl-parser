package spl

import (
	"context"
	"reflect"
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

// SPL1 documents unquoted replacement strings; these are command literals,
// never field references or search predicates.
// https://help.splunk.com/en/splunk-enterprise/spl-search-reference/10.6/search-commands/fillnull
func TestFillnullBareReplacementPublicAPIs(t *testing.T) {
	for _, command := range []string{`fillnull value=NULL`, `fillnull value=unknown host kbps`, `fillnull value=host host`, `fillnull value=source.name host`, `fillnull value="unknown" host`, `fillnull value=0 host`, `fillnull value=-1 host`, `fillnull value=-.5 host`, `fillnull value="-1" host`, `fillnull value=-1 "123"`, `fillnull value=+.5 host`, `fillnull value=-1.5 host`, `fillnull value=+2 host`, `fillnull host kbps`, `fillnull value`, `fillnull`} {
		t.Run(command, func(t *testing.T) {
			query := `index=main | ` + command + ` | where marker=1`
			assertNativeParse(t, query, "search", "fillnull", "where")
			p, s := ExtractConditions(query), AnalyzeQuery(query)
			pc, sc := ExtractConditionsContext(context.Background(), query), AnalyzeQueryContext(context.Background(), query)
			for api, r := range map[string]struct {
				errors     []string
				conditions []Condition
				flow       *QueryDataflow
			}{"extract": {p.Errors, p.Conditions, p.Dataflow}, "extract-context": {pc.Errors, pc.Conditions, pc.Dataflow}, "analyze": {s.Errors, s.Conditions, s.Dataflow}, "analyze-context": {sc.Errors, sc.Conditions, sc.Dataflow}} {
				if len(r.errors) != 0 || len(r.conditions) != 2 {
					t.Fatalf("%s option became predicate or syntax failed: %v %+v", api, r.errors, r.conditions)
				}
				if r.flow == nil || len(r.flow.Stages) != 3 || r.flow.Stages[1].Command != "fillnull" || r.flow.Stages[1].Effect != "opaque" {
					t.Fatalf("%s fillnull must retain opaque mutation: %+v", api, r.flow)
				}
				if !reflect.DeepEqual(r.conditions, p.Conditions) || !reflect.DeepEqual(r.flow, p.Dataflow) {
					t.Fatalf("%s ownership differs", api)
				}
			}
			stages, err := ClassifyPipelineStagesContext(context.Background(), query)
			if err != nil {
				t.Fatal(err)
			}
			for _, got := range [][]PipelineStageInfo{stages, ClassifyPipelineStages(query)} {
				if len(got) != 3 || got[1].CommandType != "fillnull" || got[1].OriginalText != command {
					t.Fatalf("lost replacement syntax: %+v", got)
				}
			}
		})
	}
}

func TestFillnullBareReplacementNativeFieldOwnership(t *testing.T) {
	query := `index=main | fillnull value=unknown host kbps | where marker=1`
	parser := NewSPLParser(antlr.NewCommonTokenStream(NewSPLLexer(antlr.NewInputStream(query)), antlr.TokenDefaultChannel))
	tree := parser.Root().Query()
	stage := tree.PipelineStage(1).FillnullCommand()
	if stage == nil || len(stage.AllFillnullOption()) != 1 || stage.FillnullOption(0).FieldName() == nil || stage.FillnullOption(0).FieldName().GetText() != "unknown" {
		t.Fatalf("replacement lost its option role: %s", tree.ToStringTree(parser.RuleNames, parser))
	}
	if got := stage.FieldList().GetText(); got != "hostkbps" {
		t.Fatalf("replacement consumed a target field: %q", got)
	}
}

func TestFillnullReplacementMalformedControls(t *testing.T) {
	for _, command := range []string{`fillnull value=`, `fillnull value=()`, `fillnull value=unknown=value`, `fillnull value=-1+2 host`, `fillnull value=+host`, `fillnull value=-(1)`, `fillnull value=--1`, `fillnull value=- 1 host`} {
		query := `index=main | ` + command + ` | where marker=1`
		if len(syntaxErrors(query)) == 0 {
			t.Errorf("accepted malformed option %s", command)
		}
		for _, stage := range ClassifyPipelineStages(query) {
			if stage.CommandType == "fillnull" {
				t.Errorf("classified malformed option: %+v", stage)
			}
		}
	}
}

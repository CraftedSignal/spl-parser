package spl

import (
	"context"
	"reflect"
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

// SPL1 permits an integer count or limit=<int>, with zero meaning all results.
// https://help.splunk.com/en/splunk-enterprise/spl-search-reference/9.3/search-commands/sort
func TestSortCountNativeValidation(t *testing.T) {
	for _, command := range []string{`sort 1.5`, `sort 12`, `sort 1.5, host`, `sort 1.5 host`, `sort .5 host`, `sort limit=1.5 host`, `sort banana=12 host`, `sort host=12 source`} {
		t.Run(command, func(t *testing.T) {
			lexer := NewSPLLexer(antlr.NewInputStream(`| ` + command))
			parser := NewSPLParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
			listener := &errorListener{}
			parser.RemoveErrorListeners()
			parser.AddErrorListener(listener)
			parser.Root()
			if len(listener.errors) == 0 {
				t.Fatal("native parser accepted invalid sort count")
			}
			for name, extract := range map[string]func() *ParseResult{
				"direct":  func() *ParseResult { return ExtractConditions(`index=main | ` + command) },
				"context": func() *ParseResult { return ExtractConditionsContext(context.Background(), `index=main | `+command) },
			} {
				r := extract()
				if len(r.Errors) == 0 && !r.ExpressionIncomplete {
					t.Fatalf("%s extraction reported unsupported sort as complete", name)
				}
				if r.Dataflow != nil {
					for _, stage := range r.Dataflow.Stages {
						if stage.Command == "sort" && stage.Effect != "opaque" {
							t.Fatalf("%s extraction built typed sort: %+v", name, stage)
						}
					}
				}
			}
			for _, r := range []*SemanticQuery{AnalyzeQuery(`index=main | ` + command), AnalyzeQueryContext(context.Background(), `index=main | `+command)} {
				if len(r.Errors) == 0 && !r.ExpressionIncomplete {
					t.Fatal("semantic analysis reported unsupported sort as complete")
				}
			}
			for name, classify := range map[string]func() []PipelineStageInfo{
				"direct": func() []PipelineStageInfo { return ClassifyPipelineStages(`index=main | ` + command) },
				"context": func() []PipelineStageInfo {
					stages, _ := ClassifyPipelineStagesContext(context.Background(), `index=main | `+command)
					return stages
				},
			} {
				for _, stage := range classify() {
					if stage.CommandType == "sort" {
						t.Fatalf("%s classifier accepted invalid count: %+v", name, stage)
					}
				}
			}
		})
	}
	for _, command := range []string{`sort 12 1.5`, `sort host`, `sort 0 host`, `sort 12 host`, `sort limit=0 host`, `sort limit=12 -num(size), +str(source) desc`, `sort 12 limit`, `sort 0 limit, banana`, `sort "1.5"`, `sort limit=0 "1.5", limit`} {
		t.Run(command, func(t *testing.T) {
			query := `index=main | ` + command + ` | where marker=1`
			assertNativeParse(t, query, "search", "sort", "where")
			p, s := ExtractConditions(query), AnalyzeQuery(query)
			if fields, ok := map[string][]string{
				`sort 12 1.5`:               {"1.5"},
				`sort 12 limit`:             {"limit"},
				`sort 0 limit, banana`:      {"limit", "banana"},
				`sort "1.5"`:                {"1.5"},
				`sort limit=0 "1.5", limit`: {"1.5", "limit"},
			}[command]; ok && !reflect.DeepEqual(p.GroupByFields, fields) {
				t.Fatalf("count consumed a sort field: got %q want %q", p.GroupByFields, fields)
			}
			if len(p.Errors)+len(s.Errors) != 0 || p.ExpressionIncomplete || s.ExpressionIncomplete || !reflect.DeepEqual(p.Conditions, s.Conditions) || !reflect.DeepEqual(p.Dataflow, s.Dataflow) {
				t.Fatalf("valid sort extraction parity failed: %+v / %+v", p, s)
			}
		})
	}
}

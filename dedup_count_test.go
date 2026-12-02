package spl

import (
	"context"
	"reflect"
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

// SPL1 requires an integer N greater than zero, unlike sort's zero=all count.
// https://help.splunk.com/en/splunk-enterprise/spl-search-reference/9.1/search-commands/dedup
func TestDedupCountValidationPublicAPIs(t *testing.T) {
	for _, command := range []string{`dedup 0 host`, `dedup 000 host`, `dedup 1.5 host`, `dedup .5 host`, `dedup 12`, `dedup 1.5`, `dedup -1 host`} {
		t.Run(command, func(t *testing.T) {
			query := `index=main | ` + command + ` | where marker=1`
			p := NewSPLParser(antlr.NewCommonTokenStream(NewSPLLexer(antlr.NewInputStream(query)), antlr.TokenDefaultChannel))
			listener := &errorListener{}
			p.RemoveErrorListeners()
			p.AddErrorListener(listener)
			p.Root()
			if len(listener.errors) == 0 {
				t.Fatal("native parser accepted invalid dedup count")
			}
			for _, r := range []*ParseResult{ExtractConditions(query), ExtractConditionsContext(context.Background(), query)} {
				if len(r.Errors) == 0 && !r.ExpressionIncomplete {
					t.Fatal("extraction certified malformed dedup")
				}
				if r.Dataflow != nil {
					for _, stage := range r.Dataflow.Stages {
						if stage.Command == "dedup" && stage.Effect != "opaque" {
							t.Fatalf("malformed dedup claims field retention: %+v", stage)
						}
					}
				}
			}
			for _, r := range []*SemanticQuery{AnalyzeQuery(query), AnalyzeQueryContext(context.Background(), query)} {
				if len(r.Errors) == 0 && !r.ExpressionIncomplete {
					t.Fatal("semantic API certified malformed dedup")
				}
			}
			stages, _ := ClassifyPipelineStagesContext(context.Background(), query)
			for _, stages := range [][]PipelineStageInfo{stages, ClassifyPipelineStages(query)} {
				for _, stage := range stages {
					if stage.CommandType == "dedup" {
						t.Fatalf("classifier certified malformed dedup: %+v", stage)
					}
				}
			}
		})
	}
	for _, command := range []string{`dedup host`, `dedup 1 host`, `dedup 0002 host`, `dedup 999999999999999999999 host`, `dedup 2 "0"`, `dedup "1.5"`, `dedup 2 123`, `dedup keepempty=true 123`, `dedup 2 keepempty=true host sortby -_time`} {
		t.Run(command, func(t *testing.T) {
			query := `index=main | ` + command + ` | where marker=1`
			assertNativeParse(t, query, "search", "dedup", "where")
			p, s := ExtractConditions(query), AnalyzeQuery(query)
			if len(p.Errors)+len(s.Errors) != 0 || !reflect.DeepEqual(p.Conditions, s.Conditions) || !reflect.DeepEqual(p.Dataflow, s.Dataflow) {
				t.Fatalf("valid dedup parity failed: %+v/%+v", p, s)
			}
		})
	}
}

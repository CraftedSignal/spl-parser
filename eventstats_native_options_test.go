package spl

import (
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

// SPL1 eventstats permits only [allnum=<bool>] before its aggregation terms.
// https://help.splunk.com/en/splunk-enterprise/spl-search-reference/10.4/search-commands/eventstats
func TestEventstatsNativeOptionValidation(t *testing.T) {
	for _, stage := range []string{
		`eventstats window=10 count`, `eventstats partitions=2 count`,
		`eventstats unknown=true count`, `eventstats allnum=maybe count`,
		`eventstats allnum=2 count`, `eventstats allnum=true-f count`, `eventstats allnum=true allnum=false count`,
	} {
		t.Run(stage, func(t *testing.T) {
			query := `search index=main | ` + stage + ` | where host="after"`
			listener := &errorListener{}
			parser := NewSPLParser(antlr.NewCommonTokenStream(NewSPLLexer(antlr.NewInputStream(query)), antlr.TokenDefaultChannel))
			parser.RemoveErrorListeners()
			parser.AddErrorListener(listener)
			parser.Root()
			if len(listener.errors) == 0 {
				t.Error("native parser accepted unsupported eventstats option")
			}
			assertClassifierSyntaxFailure(t, query)
			if parsed := ExtractConditions(query); len(parsed.Errors) != 1 || !parsed.ExpressionIncomplete {
				t.Fatalf("invalid option must retain one diagnostic and incomplete expression: %+v", parsed)
			}
			if semantic := AnalyzeQuery(query); len(semantic.Errors) != 1 || !semantic.ExpressionIncomplete {
				t.Fatalf("invalid option must retain one semantic diagnostic: %+v", semantic)
			}
		})
	}
}

func TestEventstatsNativeBooleanCompatibility(t *testing.T) {
	for _, value := range []string{`true`, `false`, `t`, `f`, `yes`, `no`, `1`, `0`, `TRUE`, `False`, `"true"`} {
		query := `search index=main | eventstats allnum=` + value + ` avg(allnum) AS window BY partitions | where window>1`
		if got := ClassifyPipelineStages(query); len(got) != 3 || got[1].CommandType != "eventstats" {
			t.Fatalf("boolean %s rejected: %+v", value, got)
		}
		parsed := ExtractConditions(query)
		if len(parsed.Errors) > 0 || parsed.ExpressionIncomplete || parsed.Dataflow == nil || !parsed.Dataflow.Complete {
			t.Fatalf("boolean %s changed semantics: %+v", value, parsed)
		}
	}
	// Streamstats retains its own documented options.
	if got := ClassifyPipelineStages(`search index=main | streamstats window=10 count`); len(got) != 2 {
		t.Fatalf("streamstats options regressed: %+v", got)
	}
}

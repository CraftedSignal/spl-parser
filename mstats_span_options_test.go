package spl

import (
	"strings"
	"testing"
)

func TestMstatsStandaloneSpanOptionsAcrossPublicAPIs(t *testing.T) {
	for _, query := range []string{
		`| mstats avg(active_logins) span=10s`,
		`| mstats avg(active_logins) span=10s every=20s`,
	} {
		t.Run(query, func(t *testing.T) {
			parsed := ExtractConditions(query)
			if len(parsed.Errors) != 0 || parsed.ExpressionIncomplete || parsed.Dataflow == nil || len(parsed.Dataflow.Stages) != 1 ||
				parsed.Dataflow.Stages[0].Command != "mstats" || strings.TrimSpace(parsed.Dataflow.Stages[0].Source) != query[2:] {
				t.Fatalf("ExtractConditions did not retain the opaque mstats stage syntax: errors=%v incomplete=%v dataflow=%+v", parsed.Errors, parsed.ExpressionIncomplete, parsed.Dataflow)
			}
			if len(parsed.Commands) != 1 || parsed.Commands[0] != "mstats" {
				t.Fatalf("commands = %v, want [mstats]", parsed.Commands)
			}

			semantic := AnalyzeQuery(query)
			if len(semantic.Errors) != 0 || semantic.ExpressionIncomplete || semantic.Dataflow == nil || len(semantic.Dataflow.Stages) != 1 ||
				semantic.Dataflow.Stages[0].Command != "mstats" || strings.TrimSpace(semantic.Dataflow.Stages[0].Source) != query[2:] {
				t.Fatalf("AnalyzeQuery did not retain the opaque mstats stage syntax: errors=%v incomplete=%v dataflow=%+v", semantic.Errors, semantic.ExpressionIncomplete, semantic.Dataflow)
			}

			stages := ClassifyPipelineStages(query)
			if len(stages) != 1 || stages[0].CommandType != "mstats" || !stages[0].IsAggregation || stages[0].OriginalText != query[2:] {
				t.Fatalf("ClassifyPipelineStages = %+v, want one complete mstats aggregation preserving %q", stages, query[2:])
			}
		})
	}
}

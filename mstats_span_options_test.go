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

func TestMstatsSpanOptionsAtClauseBoundaries(t *testing.T) {
	for _, tc := range []struct{ name, query, whereField, whereValue string }{
		{"before WHERE", `| mstats count span=10s WHERE index=main BY host`, "index", "main"},
		{"between WHERE and BY", `| mstats count WHERE index=main span=10s BY host`, "index", "main"},
		{"with every between WHERE and BY", `| mstats count WHERE index=main span=10s every=20s BY host`, "index", "main"},
		{"after BY", `| mstats count WHERE index=main BY host span=10s`, "index", "main"},
		{"auto before WHERE", `| mstats count span=auto WHERE index=main BY host`, "index", "main"},
		{"auto between WHERE and BY", `| mstats count WHERE index=main span=auto BY host`, "index", "main"},
		{"documented metrics example", `| mstats count where metric_name=* span=10s BY metric_name`, "metric_name", "*"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parsed := ExtractConditions(tc.query)
			if len(parsed.Errors) != 0 || parsed.ExpressionIncomplete || parsed.Dataflow == nil || len(parsed.Dataflow.Stages) != 1 ||
				parsed.Dataflow.Stages[0].Command != "mstats" || strings.TrimSpace(parsed.Dataflow.Stages[0].Source) != tc.query[2:] {
				t.Fatalf("mstats span placement did not retain a complete opaque stage: errors=%v incomplete=%v dataflow=%+v", parsed.Errors, parsed.ExpressionIncomplete, parsed.Dataflow)
			}
			foundWhere := false
			for _, condition := range parsed.Conditions {
				if condition.Field == tc.whereField && condition.Value == tc.whereValue && condition.Operator == "=" {
					foundWhere = true
				}
				if condition.Field == "span" || condition.Field == "every" {
					t.Fatalf("mstats time option leaked into search conditions: %+v", parsed.Conditions)
				}
			}
			if !foundWhere {
				t.Fatalf("mstats WHERE predicate was not preserved: %+v", parsed.Conditions)
			}
			for _, diagnostic := range parsed.Dataflow.Diagnostics {
				if strings.Contains(diagnostic.Message, "field span") || strings.Contains(diagnostic.Message, "field every") {
					t.Fatalf("mstats time option leaked into field binding: %+v", parsed.Dataflow.Diagnostics)
				}
			}
			semantic := AnalyzeQuery(tc.query)
			if len(semantic.Errors) != 0 || semantic.ExpressionIncomplete || semantic.Dataflow == nil || len(semantic.Dataflow.Stages) != 1 ||
				semantic.Dataflow.Stages[0].Command != "mstats" || strings.TrimSpace(semantic.Dataflow.Stages[0].Source) != tc.query[2:] {
				t.Fatalf("AnalyzeQuery did not retain mstats span placement: errors=%v incomplete=%v dataflow=%+v", semantic.Errors, semantic.ExpressionIncomplete, semantic.Dataflow)
			}
			stages := ClassifyPipelineStages(tc.query)
			if len(stages) != 1 || stages[0].CommandType != "mstats" || !stages[0].IsAggregation || stages[0].OriginalText != tc.query[2:] {
				t.Fatalf("ClassifyPipelineStages = %+v, want one complete mstats aggregation preserving %q", stages, tc.query[2:])
			}
		})
	}
}

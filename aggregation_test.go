package spl

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestExtractConditions_StatsAggregations(t *testing.T) {
	tests := []struct {
		name     string
		query    string
		expected []Aggregation
	}{
		{
			name:     "default count column",
			query:    `index=main action=failure | stats count by user | where count > 5`,
			expected: []Aggregation{{Command: "stats", Function: "count", Column: "count"}},
		},
		{
			name:     "alias",
			query:    `index=main action=failure | stats count as Failed by user | where Failed > 5`,
			expected: []Aggregation{{Command: "stats", Function: "count", Column: "Failed"}},
		},
		{
			name:     "default column of an aggregated field",
			query:    `index=main | stats dc(src) by user`,
			expected: []Aggregation{{Command: "stats", Function: "dc", Field: "src", Column: "dc(src)"}},
		},
		{
			name:  "several aggregations",
			query: `index=main | stats dc(src) as Sources, sum(bytes) as "Total Bytes" by user`,
			expected: []Aggregation{
				{Command: "stats", Function: "dc", Field: "src", Column: "Sources"},
				{Command: "stats", Function: "sum", Field: "bytes", Column: "Total Bytes"},
			},
		},
		{
			name:     "expression argument",
			query:    `index=main | stats count(eval(action="failure")) as failures by user`,
			expected: []Aggregation{{Command: "stats", Function: "count", Column: "failures"}},
		},
		{
			name:     "eventstats",
			query:    `index=main | eventstats count by user | where count > 5`,
			expected: []Aggregation{{Command: "eventstats", Function: "count", Column: "count"}},
		},
		{
			name:     "implicit wildcard has no asserted output name",
			query:    `index=main | stats avg`,
			expected: []Aggregation{{Command: "stats", Function: "avg", Column: ""}},
		},
		{
			name:     "implicit wildcard retains authored alias separately",
			query:    `index=main | stats avg as mean`,
			expected: []Aggregation{{Command: "stats", Function: "avg", AuthoredAlias: "mean", Column: ""}},
		},
		{
			name:     "eventstats implicit wildcard retains alias without output claim",
			query:    `index=main | eventstats avg as mean`,
			expected: []Aggregation{{Command: "eventstats", Function: "avg", AuthoredAlias: "mean", Column: ""}},
		},
		{
			name:     "streamstats implicit wildcard retains alias without output claim",
			query:    `index=main | streamstats avg as mean`,
			expected: []Aggregation{{Command: "streamstats", Function: "avg", AuthoredAlias: "mean", Column: ""}},
		},
		{
			name:  "top",
			query: `index=main | top user | where count > 5`,
			expected: []Aggregation{
				{Command: "top", Function: "count", Column: "count"},
				{Command: "top", Function: "percent", Column: "percent"},
			},
		},
		{
			name:     "subsearch aggregation belongs to the subsearch",
			query:    `index=main [search index=other | stats count by user | fields user]`,
			expected: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ExtractConditions(tt.query)
			got := make([]Aggregation, len(result.Aggregations))
			for i, aggregation := range result.Aggregations {
				if aggregation.StageID != "" && aggregation.BindingID == "" {
					t.Fatalf("aggregation has stage without binding: %+v", aggregation)
				}
				aggregation.StageID, aggregation.BindingID = "", ""
				aggregation.PipeStage = 0
				got[i] = aggregation
			}
			if len(got) == 0 {
				got = nil
			}
			if !reflect.DeepEqual(got, tt.expected) {
				t.Fatalf("aggregations = %+v, want %+v", result.Aggregations, tt.expected)
			}
		})
	}
}

func TestImplicitWildcardAggregationDoesNotInventFieldBindings(t *testing.T) {
	for _, command := range []string{
		`stats avg as mean`,
		`eventstats avg as mean`,
		`streamstats avg as mean`,
	} {
		t.Run(command, func(t *testing.T) {
			query := `index=main | ` + command + ` | where mean > 3`
			result := ExtractConditions(query)
			if len(result.Errors) != 0 || len(result.Aggregations) != 1 {
				t.Fatalf("unexpected extraction: %+v", result)
			}
			aggregation := result.Aggregations[0]
			if aggregation.AuthoredAlias != "mean" || aggregation.Column != "" || aggregation.BindingID != "" {
				t.Errorf("implicit wildcard aggregation asserted an output binding: %+v", aggregation)
			}
			if _, ok := result.ComputedFields["mean"]; ok {
				t.Errorf("implicit wildcard alias leaked into computed fields: %#v", result.ComputedFields)
			}
			if result.Dataflow == nil {
				t.Fatal("dataflow missing")
			}
			if got := ClassifyFieldProvenance(result, "mean"); got != ProvenanceAmbiguous {
				t.Errorf("provenance = %q, want ambiguous across unknown output scope", got)
			}
			for _, condition := range result.Conditions {
				if condition.Field == "mean" && condition.FieldBinding != nil {
					t.Errorf("downstream filter got fabricated binding: %+v", condition)
				}
			}
			encoded, err := json.Marshal(result)
			if err != nil {
				t.Fatalf("marshal ParseResult: %v", err)
			}
			var roundTrip ParseResult
			if err := json.Unmarshal(encoded, &roundTrip); err != nil {
				t.Fatalf("unmarshal ParseResult: %v", err)
			}
			if roundTrip.Aggregations[0].Column != "" || roundTrip.Aggregations[0].AuthoredAlias != "mean" {
				t.Errorf("JSON changed unknown output metadata: %+v", roundTrip.Aggregations[0])
			}
			semantic := AnalyzeQuery(query)
			if len(semantic.Aggregations) != 1 || semantic.Aggregations[0].Column != "" || semantic.Aggregations[0].AuthoredAlias != "mean" {
				t.Errorf("semantic view lost conservative aggregation metadata: %+v", semantic.Aggregations)
			}
		})
	}
}

func TestExtractConditions_FilterOnStatsDefaultColumn(t *testing.T) {
	for _, command := range []string{"where", "search"} {
		t.Run(command, func(t *testing.T) {
			result := ExtractConditions(`index=main action=failure | stats count by user | ` + command + ` count > 5`)
			if len(result.Aggregations) != 1 {
				t.Fatalf("expected one aggregation, got %+v", result.Aggregations)
			}
			stage := result.Aggregations[0].PipeStage
			for _, condition := range result.Conditions {
				switch condition.Field {
				case "action":
					if condition.PipeStage >= stage {
						t.Errorf("filter before stats has stage %d, aggregation stage %d", condition.PipeStage, stage)
					}
				case "count":
					if condition.Operator != ">" || condition.Value != "5" || condition.PipeStage <= stage {
						t.Errorf("unexpected filter on the count column: %+v (aggregation stage %d)", condition, stage)
					}
					return
				}
			}
			t.Fatalf("filter on the count column was not extracted: %+v", result.Conditions)
		})
	}
}

func TestExtractConditions_TstatsWithoutWhereAfterConditions(t *testing.T) {
	result := ExtractConditions("index=aws eventName=CreateAccessKey | tstats count from datamodel=Endpoint.Processes by Processes.dest")
	for _, msg := range result.Errors {
		if strings.Contains(msg, "panic") {
			t.Fatalf("ExtractConditions panicked: %s", msg)
		}
	}
}

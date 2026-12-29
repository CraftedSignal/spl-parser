package spl

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNativeHeadRowCountLiteralFacts(t *testing.T) {
	cases := []struct {
		name       string
		query      string
		facts      []string
		incomplete bool
	}{
		{"direct integer", `search index=x | head 5`, []string{"", "5"}, false},
		{"zero", `search index=x | head 0`, []string{"", "0"}, false},
		{"leading zeroes retained", `search index=x | head 0005`, []string{"", "0005"}, false},
		{"overflow spelling retained", `search index=x | head 184467440737095516160000`, []string{"", "184467440737095516160000"}, false},
		{"options withhold fact", `search index=x | head 5 keeplast=true`, []string{"", ""}, false},
		{"stopping expression withholds fact", `search index=x | head (count<5)`, []string{"", ""}, false},
		{"expression and options withhold fact", `search index=x | head limit=10 (count<5)`, []string{"", ""}, false},
		{"decimal withholds fact", `search index=x | head 5.5`, []string{"", ""}, false},
		{"plus sign has incomplete recovery", `search index=x | head +5`, nil, true},
		{"minus sign is expression syntax", `search index=x | head -5`, []string{"", ""}, false},
		{"omitted argument", `search index=x | head`, []string{"", ""}, false},
		{"stage ownership across neighbors", `search index=x | head 5 | eval y=1 | head 8`, []string{"", "5", "", "8"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed, analyzed := ExtractConditions(tc.query), AnalyzeQuery(tc.query)
			if tc.incomplete {
				if !parsed.ExpressionIncomplete || !analyzed.ExpressionIncomplete || parsed.Dataflow != nil || analyzed.Dataflow != nil {
					t.Fatalf("recovered signed count changed status: extract=%+v analyze=%+v", parsed, analyzed)
				}
				return
			}
			for api, flow := range map[string]*QueryDataflow{"extract": parsed.Dataflow, "analyze": analyzed.Dataflow} {
				if flow == nil || len(flow.Stages) != len(tc.facts) {
					t.Fatalf("%s: unexpected dataflow: %+v", api, flow)
				}
				for i, want := range tc.facts {
					if got := flow.Stages[i].RowCountLiteral; got != want {
						t.Errorf("%s stage %d (%s): RowCountLiteral=%q, want %q", api, i, flow.Stages[i].Command, got, want)
					}
				}
			}
		})
	}
}

func TestNativeHeadRowCountLiteralJSONShape(t *testing.T) {
	encoded, err := json.Marshal(DataflowStage{ID: "t0", Command: "head", RowCountLiteral: "0005"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"row_count_literal":"0005"`) {
		t.Fatalf("literal field missing or normalized: %s", encoded)
	}
	encoded, err = json.Marshal(DataflowStage{ID: "t0", Command: "head"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), `row_count_literal`) {
		t.Fatalf("unavailable literal should be omitted: %s", encoded)
	}
}

func TestNativeHeadRowCountLiteralNestedOwnership(t *testing.T) {
	const query = `search index=outer | append [search index=inner | head 7] | head 3`
	result := ExtractConditions(query)
	if len(result.Errors) != 0 || result.Dataflow == nil || len(result.Dataflow.Stages) != 3 || len(result.Subsearches) != 1 {
		t.Fatalf("unexpected outer/child parse shape: %+v", result)
	}
	if result.Dataflow.Stages[2].Command != "head" || result.Dataflow.Stages[2].RowCountLiteral != "3" {
		t.Fatalf("outer head fact: %+v", result.Dataflow.Stages)
	}
	child := result.Subsearches[0]
	if child.Dataflow == nil || len(child.Dataflow.Stages) != 2 || child.Dataflow.Stages[1].Command != "head" || child.Dataflow.Stages[1].RowCountLiteral != "7" {
		t.Fatalf("child head fact escaped its query owner: %+v", child.Dataflow)
	}
}

package spl

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

// Failure modes fixed before production: a failed recognized boolean check
// must preserve its authored option facts; valid bool spellings must not emit
// one; unsupported/nonboolean/duplicate/placement checks must not masquerade
// as boolean failures; a preceding failure must short-circuit later options;
// child facts must stay child-owned; and semantic copies must own their slice.
// Legacy rejection/error/completeness facts are asserted first and independently.
func TestStatisticalOptionDiagnosticsOracle(t *testing.T) {
	fixtureData, err := os.ReadFile("testdata/statistical_option_diagnostics_expectations.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture statisticalOptionOracle
	if err := json.Unmarshal(fixtureData, &fixture); err != nil {
		t.Fatal(err)
	}

	type legacyResult struct {
		parsed  *ParseResult
		parsedC *ParseResult
		sem     *SemanticQuery
		semC    *SemanticQuery
	}
	legacyResults := make([]legacyResult, len(fixture.LegacyCases))
	for i, tc := range fixture.LegacyCases {
		parsed := ExtractConditions(tc.Query)
		parsedC := ExtractConditionsContext(context.Background(), tc.Query)
		sem := AnalyzeQuery(tc.Query)
		semC := AnalyzeQueryContext(context.Background(), tc.Query)
		legacyResults[i] = legacyResult{parsed, parsedC, sem, semC}
		wantLegacy := struct {
			name       string
			query      string
			rejected   bool
			incomplete bool
			errors     []string
			flow       bool
			nested     bool
		}{tc.Name, tc.Query, tc.Rejected, tc.Incomplete, tc.Errors, tc.Flow, tc.Nested}
		assertStatisticalOptionFact(t, "ExtractConditions "+tc.Name, parsed.StatisticalOptionsRejected, parsed.ExpressionIncomplete, parsed.Expression != nil, parsed.Errors, parsed.Dataflow != nil && parsed.Dataflow.Complete, wantLegacy)
		assertStatisticalOptionFact(t, "ExtractConditionsContext "+tc.Name, parsedC.StatisticalOptionsRejected, parsedC.ExpressionIncomplete, parsedC.Expression != nil, parsedC.Errors, parsedC.Dataflow != nil && parsedC.Dataflow.Complete, wantLegacy)
		assertStatisticalOptionFact(t, "AnalyzeQuery "+tc.Name, sem.StatisticalOptionsRejected, sem.ExpressionIncomplete, sem.Expression != nil, sem.Errors, sem.Dataflow != nil && sem.Dataflow.Complete, wantLegacy)
		assertStatisticalOptionFact(t, "AnalyzeQueryContext "+tc.Name, semC.StatisticalOptionsRejected, semC.ExpressionIncomplete, semC.Expression != nil, semC.Errors, semC.Dataflow != nil && semC.Dataflow.Complete, wantLegacy)
		if tc.Nested {
			for _, child := range []struct {
				name  string
				value *ParseResult
			}{{"extract", parsed}, {"extract-context", parsedC}} {
				if len(child.value.Subsearches) != 1 || !child.value.Subsearches[0].StatisticalOptionsRejected {
					t.Errorf("legacy nested rejection missing from %s child: %+v", child.name, child.value.Subsearches)
				}
			}
			for _, child := range []struct {
				name  string
				value *SemanticQuery
			}{{"analyze", sem}, {"analyze-context", semC}} {
				if len(child.value.Subsearches) != 1 || !child.value.Subsearches[0].StatisticalOptionsRejected {
					t.Errorf("legacy nested rejection missing from %s child: %+v", child.name, child.value.Subsearches)
				}
			}
		}
	}

	// This is the intended old-main RED boundary: all independent legacy
	// assertions above must pass before reflection reports the missing API.
	for _, result := range legacyResults {
		for _, value := range []any{result.parsed, result.parsedC, result.sem, result.semC} {
			if _, ok := reflect.TypeOf(value).Elem().FieldByName("StatisticalOptionDiagnostics"); !ok {
				t.Fatalf("legacy assertions passed; %T lacks StatisticalOptionDiagnostics", value)
			}
		}
	}

	queries := make([]statisticalOptionQueryExpectation, 0, len(fixture.Families)*12+len(fixture.SourceControls)+len(fixture.NoRecordControls))
	for _, family := range fixture.Families {
		badQuery := "index=main | " + strings.ReplaceAll(family.Template, "{value}", family.RejectedValue)
		queries = append(queries, statisticalOptionQueryExpectation{
			Name: family.Name + " rejected value", Query: badQuery,
			Records: []statisticalOptionDiagnosticFact{{"boolean-value", family.Command, family.Option, family.RejectedValue, family.Source}},
		})
		for _, value := range fixture.AcceptedValues {
			queries = append(queries, statisticalOptionQueryExpectation{Name: family.Name + " accepted " + value, Query: "index=main | " + strings.ReplaceAll(family.Template, "{value}", value)})
		}
	}
	queries = append(queries, fixture.SourceControls...)
	queries = append(queries, fixture.NoRecordControls...)
	for _, expected := range queries {
		results := statisticalOptionPublicResults(expected.Query)
		for _, result := range results {
			assertStatisticalOptionDiagnostics(t, expected.Name+" / "+result.Name, result.Value, expected.Records)
		}
	}

	for i, tc := range fixture.LegacyCases {
		got := []struct {
			name  string
			value any
		}{{"extract", legacyResults[i].parsed}, {"extract-context", legacyResults[i].parsedC}, {"analyze", legacyResults[i].sem}, {"analyze-context", legacyResults[i].semC}}
		for _, result := range got {
			assertStatisticalOptionDiagnostics(t, "legacy "+tc.Name+" / "+result.name, result.value, tc.Records)
		}
		if tc.Nested {
			if len(legacyResults[i].parsed.Subsearches) != 1 || len(legacyResults[i].parsedC.Subsearches) != 1 || len(legacyResults[i].sem.Subsearches) != 1 || len(legacyResults[i].semC.Subsearches) != 1 {
				t.Fatalf("nested child ownership missing: extract=%d extract-context=%d analyze=%d analyze-context=%d", len(legacyResults[i].parsed.Subsearches), len(legacyResults[i].parsedC.Subsearches), len(legacyResults[i].sem.Subsearches), len(legacyResults[i].semC.Subsearches))
			}
			for _, child := range []any{legacyResults[i].parsed.Subsearches[0], legacyResults[i].parsedC.Subsearches[0], legacyResults[i].sem.Subsearches[0], legacyResults[i].semC.Subsearches[0]} {
				assertStatisticalOptionDiagnostics(t, "nested child "+tc.Name, child, tc.ChildRecords)
			}
		}
	}

	parsedResult := ExtractConditions("index=main | stats allnum=maybe count by host")
	budget, cancel := newParseBudget(context.Background(), defaultParseLimits())
	semanticCopy := semanticFromExtraction(parsedResult, budget)
	cancel()
	parsed := reflect.ValueOf(parsedResult).Elem().FieldByName("StatisticalOptionDiagnostics")
	semantic := reflect.ValueOf(semanticCopy).Elem().FieldByName("StatisticalOptionDiagnostics")
	if parsed.Len() != 1 || semantic.Len() != 1 {
		t.Fatalf("ownership fixture diagnostics: parsed=%d semantic=%d", parsed.Len(), semantic.Len())
	}
	parsed.Index(0).FieldByName("Source").SetString("mutated parsed source")
	if got := semantic.Index(0).FieldByName("Source").String(); got != "allnum=maybe" {
		t.Fatalf("semantic diagnostic shares parsed slice storage: source=%q", got)
	}
}

type statisticalOptionOracle struct {
	AcceptedValues   []string                             `json:"accepted_values"`
	Families         []statisticalOptionFamily            `json:"families"`
	SourceControls   []statisticalOptionQueryExpectation  `json:"source_controls"`
	NoRecordControls []statisticalOptionQueryExpectation  `json:"no_record_controls"`
	LegacyCases      []statisticalOptionLegacyExpectation `json:"legacy_cases"`
}

type statisticalOptionFamily struct {
	Name          string `json:"name"`
	Command       string `json:"command"`
	Option        string `json:"option"`
	Template      string `json:"template"`
	RejectedValue string `json:"rejected_value"`
	Source        string `json:"source"`
}

type statisticalOptionDiagnosticFact struct {
	Kind    string `json:"kind"`
	Command string `json:"command"`
	Option  string `json:"option"`
	Value   string `json:"value"`
	Source  string `json:"source"`
}

type statisticalOptionQueryExpectation struct {
	Name    string                            `json:"name"`
	Query   string                            `json:"query"`
	Records []statisticalOptionDiagnosticFact `json:"records"`
}

type statisticalOptionLegacyExpectation struct {
	Name         string                            `json:"name"`
	Query        string                            `json:"query"`
	Rejected     bool                              `json:"rejected"`
	Incomplete   bool                              `json:"incomplete"`
	Errors       []string                          `json:"errors"`
	Flow         bool                              `json:"flow"`
	Nested       bool                              `json:"nested"`
	Records      []statisticalOptionDiagnosticFact `json:"records"`
	ChildRecords []statisticalOptionDiagnosticFact `json:"child_records"`
}

type statisticalOptionNamedResult struct {
	Name  string
	Value any
}

func statisticalOptionPublicResults(query string) []statisticalOptionNamedResult {
	return []statisticalOptionNamedResult{
		{"ExtractConditions", ExtractConditions(query)},
		{"ExtractConditionsContext", ExtractConditionsContext(context.Background(), query)},
		{"AnalyzeQuery", AnalyzeQuery(query)},
		{"AnalyzeQueryContext", AnalyzeQueryContext(context.Background(), query)},
	}
}

func assertStatisticalOptionDiagnostics(t *testing.T, name string, value any, want []statisticalOptionDiagnosticFact) {
	t.Helper()
	field := reflect.ValueOf(value).Elem().FieldByName("StatisticalOptionDiagnostics")
	if !field.IsValid() {
		t.Fatalf("%s: public diagnostic field missing", name)
	}
	if field.Kind() != reflect.Slice {
		t.Fatalf("%s: diagnostic field kind=%s, want slice", name, field.Kind())
	}
	if field.Len() != len(want) {
		t.Errorf("%s: diagnostic slice length=%d want=%d", name, field.Len(), len(want))
	}
	if len(want) == 0 {
		want = nil
	}
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("%s: marshal: %v", name, err)
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(data, &object); err != nil {
		t.Fatalf("%s: decode object: %v", name, err)
	}
	raw, present := object["statistical_option_diagnostics"]
	if len(want) == 0 {
		if present {
			t.Errorf("%s: empty diagnostics key was not omitted: %s", name, data)
		}
	} else if !present {
		t.Fatalf("%s: expected diagnostics omitted from JSON: %s", name, data)
	}
	var got []statisticalOptionDiagnosticFact
	if present {
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatalf("%s: decode diagnostic records: %v", name, err)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: diagnostics=%+v want=%+v", name, got, want)
	}
	roundTrip := reflect.New(reflect.TypeOf(value).Elem()).Interface()
	if err := json.Unmarshal(data, roundTrip); err != nil {
		t.Fatalf("%s: round-trip decode: %v", name, err)
	}
	roundData, err := json.Marshal(roundTrip)
	if err != nil {
		t.Fatalf("%s: round-trip marshal: %v", name, err)
	}
	var roundObject map[string]json.RawMessage
	if err := json.Unmarshal(roundData, &roundObject); err != nil {
		t.Fatalf("%s: round-trip object: %v", name, err)
	}
	if !reflect.DeepEqual(object["statistical_option_diagnostics"], roundObject["statistical_option_diagnostics"]) {
		t.Errorf("%s: diagnostic JSON changed on round trip: before=%s after=%s", name, data, roundData)
	}
}

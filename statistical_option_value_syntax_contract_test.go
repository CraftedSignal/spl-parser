package spl

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"testing"
)

// The 55 expectations are authored from the native command-option families
// and grammar forms. Verify every existing diagnostic field first so an
// unreachable fixture fails before the new ValueSyntax API boundary.
func TestStatisticalOptionValueSyntaxOracle(t *testing.T) {
	data, err := os.ReadFile("testdata/statistical_option_value_syntax_expectations.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture statisticalOptionValueSyntaxOracle
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 55 {
		t.Fatalf("fixture cases=%d want=55", len(fixture.Cases))
	}

	type publicResult struct {
		name  string
		value any
	}
	type checkedCase struct {
		name    string
		want    statisticalOptionValueSyntaxFact
		results []publicResult
	}
	checked := make([]checkedCase, 0, len(fixture.Cases))
	var priorMismatches []string
	for _, tc := range fixture.Cases {
		results := []publicResult{
			{"ExtractConditions", ExtractConditions(tc.Query)},
			{"ExtractConditionsContext", ExtractConditionsContext(context.Background(), tc.Query)},
			{"AnalyzeQuery", AnalyzeQuery(tc.Query)},
			{"AnalyzeQueryContext", AnalyzeQueryContext(context.Background(), tc.Query)},
		}
		for _, result := range results {
			field := reflect.ValueOf(result.value).Elem().FieldByName("StatisticalOptionDiagnostics")
			if !field.IsValid() || field.Kind() != reflect.Slice || field.Len() != 1 {
				priorMismatches = append(priorMismatches, fmt.Sprintf("%s / %s: existing diagnostic count=%d, want=1", tc.Name, result.name, sliceLen(field)))
				continue
			}
			got := field.Index(0)
			for _, check := range []struct{ field, want string }{
				{"Kind", tc.Diagnostic.Kind}, {"Command", tc.Diagnostic.Command}, {"Option", tc.Diagnostic.Option},
				{"Value", tc.Diagnostic.Value}, {"Source", tc.Diagnostic.Source},
			} {
				member := got.FieldByName(check.field)
				if !member.IsValid() || member.Kind() != reflect.String || member.String() != check.want {
					actual := "<missing>"
					if member.IsValid() && member.Kind() == reflect.String {
						actual = member.String()
					}
					priorMismatches = append(priorMismatches, fmt.Sprintf("%s / %s: %s=%q want %q", tc.Name, result.name, check.field, actual, check.want))
				}
			}
		}
		checked = append(checked, checkedCase{tc.Name, tc.Diagnostic, results})
	}
	if len(priorMismatches) != 0 {
		t.Fatalf("prior diagnostic expectations failed before ValueSyntax boundary:\n%s", joinLines(priorMismatches))
	}

	for _, tc := range checked {
		for _, result := range tc.results {
			value := reflect.ValueOf(result.value).Elem()
			field := value.FieldByName("StatisticalOptionDiagnostics")
			member := field.Index(0).FieldByName("ValueSyntax")
			if !member.IsValid() {
				t.Fatalf("all prior diagnostic facts passed; %T diagnostic lacks ValueSyntax", result.value)
			}
			if member.Kind() != reflect.String || member.String() != tc.want.ValueSyntax {
				t.Errorf("%s / %s: ValueSyntax=%q want %q", tc.name, result.name, member.String(), tc.want.ValueSyntax)
			}
			encoded, err := json.Marshal(result.value)
			if err != nil {
				t.Fatalf("%s / %s: marshal: %v", tc.name, result.name, err)
			}
			var object map[string]json.RawMessage
			if err := json.Unmarshal(encoded, &object); err != nil {
				t.Fatalf("%s / %s: object: %v", tc.name, result.name, err)
			}
			var records []map[string]json.RawMessage
			if err := json.Unmarshal(object["statistical_option_diagnostics"], &records); err != nil || len(records) != 1 {
				t.Fatalf("%s / %s: diagnostic JSON records=%d err=%v", tc.name, result.name, len(records), err)
			}
			var got string
			if err := json.Unmarshal(records[0]["value_syntax"], &got); err != nil || got != tc.want.ValueSyntax {
				t.Errorf("%s / %s: JSON value_syntax=%q want %q (err=%v)", tc.name, result.name, got, tc.want.ValueSyntax, err)
			}
		}
	}
}

func sliceLen(value reflect.Value) int {
	if value.IsValid() && value.Kind() == reflect.Slice {
		return value.Len()
	}
	return -1
}

func joinLines(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	out := lines[0]
	for _, line := range lines[1:] {
		out += "\n" + line
	}
	return out
}

type statisticalOptionValueSyntaxOracle struct {
	Cases []statisticalOptionValueSyntaxCase `json:"cases"`
}
type statisticalOptionValueSyntaxCase struct {
	Name       string                           `json:"name"`
	Query      string                           `json:"query"`
	Diagnostic statisticalOptionValueSyntaxFact `json:"diagnostic"`
}
type statisticalOptionValueSyntaxFact struct {
	Kind        string `json:"kind"`
	Command     string `json:"command"`
	Option      string `json:"option"`
	Value       string `json:"value"`
	Source      string `json:"source"`
	ValueSyntax string `json:"value_syntax"`
}

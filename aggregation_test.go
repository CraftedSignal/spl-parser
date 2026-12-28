package spl

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestExtractConditions_StatsAggregations(t *testing.T) {
	tests := []struct {
		name              string
		query             string
		expected          []Aggregation
		expectedArguments []*AggregationArgument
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
			expectedArguments: []*AggregationArgument{{
				Kind: AggregationArgumentCall, Function: "eval", ReferencedFields: []string{"action"}, Complete: true,
			}},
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
				aggregation.Argument = nil
				got[i] = aggregation
			}
			if len(got) == 0 {
				got = nil
			}
			if !reflect.DeepEqual(got, tt.expected) {
				t.Fatalf("aggregations = %+v, want %+v", result.Aggregations, tt.expected)
			}
			if tt.expectedArguments != nil {
				if len(result.Aggregations) != len(tt.expectedArguments) {
					t.Fatalf("argument count = %d, want %d", len(result.Aggregations), len(tt.expectedArguments))
				}
				for i, expected := range tt.expectedArguments {
					if !reflect.DeepEqual(result.Aggregations[i].Argument, expected) {
						t.Errorf("aggregation %d argument = %+v, want %+v", i, result.Aggregations[i].Argument, expected)
					}
				}
			}
		})
	}
}

func TestStatsSingleQuotedFieldArgument(t *testing.T) {
	for _, command := range []string{"stats", "eventstats", "streamstats"} {
		query := "index=x | " + command + ` sum('field name') AS total`
		result := ExtractConditions(query)
		if len(result.Aggregations) != 1 || result.Aggregations[0].Field != "field name" {
			t.Fatalf("%s did not decode a single-quoted field argument: %+v", command, result.Aggregations)
		}
		if result.Aggregations[0].Column != "total" || result.Aggregations[0].BindingID == "" {
			t.Fatalf("%s lost aggregation output metadata: %+v", command, result.Aggregations[0])
		}
		if result.Dataflow == nil || !result.Dataflow.Complete {
			t.Fatalf("%s changed field inventory completeness: %+v", command, result.Dataflow)
		}
		foundBinding := false
		for _, binding := range result.Dataflow.Bindings {
			if binding.ID == result.Aggregations[0].BindingID && binding.Field == "total" {
				foundBinding = true
				break
			}
		}
		if !foundBinding {
			t.Fatalf("%s aggregation binding missing from dataflow: %+v", command, result.Dataflow.Bindings)
		}
		encoded, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		var decoded ParseResult
		if err := json.Unmarshal(encoded, &decoded); err != nil || decoded.Aggregations[0].Field != "field name" {
			t.Fatalf("ParseResult JSON lost field argument: %s, %v", encoded, err)
		}
		semantic := AnalyzeQuery(query)
		if len(semantic.Aggregations) != 1 || semantic.Aggregations[0].Field != "field name" {
			t.Fatalf("AnalyzeQuery lost single-quoted field argument: %+v", semantic.Aggregations)
		}
		semanticJSON, err := json.Marshal(semantic)
		if err != nil {
			t.Fatal(err)
		}
		var decodedSemantic SemanticQuery
		if err := json.Unmarshal(semanticJSON, &decodedSemantic); err != nil || decodedSemantic.Aggregations[0].Field != "field name" {
			t.Fatalf("SemanticQuery JSON lost field argument: %s, %v", semanticJSON, err)
		}
		if contextual := ExtractConditionsContext(context.Background(), query); len(contextual.Aggregations) != 1 || contextual.Aggregations[0].Field != "field name" {
			t.Fatalf("context extraction lost field argument: %+v", contextual.Aggregations)
		}
		if contextual := AnalyzeQueryContext(context.Background(), query); len(contextual.Aggregations) != 1 || contextual.Aggregations[0].Field != "field name" {
			t.Fatalf("context analysis lost field argument: %+v", contextual.Aggregations)
		}
	}
	for _, tc := range []struct {
		query  string
		field  string
		column string
	}{
		{`index=x | stats sum("field name") AS total`, "", "total"},
		{`index=x | stats sum('field\'s name') AS total`, "field's name", "total"},
		{`index=x | stats sum('path\\name') AS total`, `path\name`, "total"},
		{`index=x | stats sum(bytes+1) AS total`, "", "total"},
		{`index=x | stats sum(coalesce('field name', fallback)) AS total`, "", "total"},
		{`index=x | stats sum('field name')`, "field name", `sum('field name')`},
	} {
		result := ExtractConditions(tc.query)
		if len(result.Aggregations) != 1 || result.Aggregations[0].Field != tc.field || result.Aggregations[0].Column != tc.column {
			t.Errorf("%s aggregation = %+v, want field %q column %q", tc.query, result.Aggregations, tc.field, tc.column)
		}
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
				if condition.Field == "mean" && condition.FieldBinding != nil && condition.FieldBinding.BindingID != "" {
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
			semanticJSON, err := json.Marshal(semantic)
			if err != nil {
				t.Fatalf("marshal SemanticQuery: %v", err)
			}
			var semanticRoundTrip SemanticQuery
			if err := json.Unmarshal(semanticJSON, &semanticRoundTrip); err != nil {
				t.Fatalf("unmarshal SemanticQuery: %v", err)
			}
			if semanticRoundTrip.Aggregations[0].Column != "" || semanticRoundTrip.Aggregations[0].AuthoredAlias != "mean" {
				t.Errorf("semantic JSON changed unknown output metadata: %+v", semanticRoundTrip.Aggregations[0])
			}
		})
	}
}

func TestImplicitWildcardAggregationWithoutAliasHasNoOutputColumn(t *testing.T) {
	for _, command := range []string{"stats avg", "eventstats avg", "streamstats avg"} {
		t.Run(command, func(t *testing.T) {
			result := ExtractConditions("index=main | " + command)
			if len(result.Errors) != 0 || len(result.Aggregations) != 1 {
				t.Fatalf("unexpected extraction: %+v", result)
			}
			aggregation := result.Aggregations[0]
			if aggregation.Column != "" || aggregation.AuthoredAlias != "" || aggregation.BindingID != "" {
				t.Errorf("implicit wildcard invented an output name: %+v", aggregation)
			}
		})
	}
}

func TestKnownStatsAggregationOutputsRemainBound(t *testing.T) {
	tests := []struct {
		command string
		column  string
		field   string
	}{
		{command: `stats count as total`, column: "total"},
		{command: `stats avg(bytes) as mean`, column: "mean", field: "bytes"},
		{command: `eventstats count as total`, column: "total"},
		{command: `eventstats avg(bytes) as mean`, column: "mean", field: "bytes"},
		{command: `streamstats count as total`, column: "total"},
		{command: `streamstats avg(bytes) as mean`, column: "mean", field: "bytes"},
	}
	for _, tt := range tests {
		t.Run(tt.command, func(t *testing.T) {
			result := ExtractConditions(`index=main | ` + tt.command + ` | where ` + tt.column + ` > 3`)
			if len(result.Errors) != 0 || len(result.Aggregations) != 1 {
				t.Fatalf("unexpected extraction: %+v", result)
			}
			aggregation := result.Aggregations[0]
			if aggregation.Column != tt.column || aggregation.AuthoredAlias != "" || aggregation.BindingID == "" || aggregation.Field != tt.field {
				t.Errorf("known output metadata changed: %+v", aggregation)
			}
			if result.ComputedFields[tt.column] == "" {
				t.Errorf("known alias missing from computed fields: %#v", result.ComputedFields)
			}
			foundBinding := false
			for _, condition := range result.Conditions {
				if condition.Field == tt.column && condition.FieldBinding != nil && condition.FieldBinding.BindingID == aggregation.BindingID {
					foundBinding = true
				}
			}
			if !foundBinding {
				t.Errorf("downstream filter lost known aggregation binding: %+v", result.Conditions)
			}
		})
	}
}

func TestImplicitWildcardStatsStageBlocksPriorBindingsAndAllowsLaterDefinitions(t *testing.T) {
	for _, command := range []string{"stats", "eventstats", "streamstats"} {
		t.Run(command, func(t *testing.T) {
			query := "index=main | eval prior=bytes | " + command + " avg as mean by host | where prior > 3 AND mean > 1 | eval fresh=other | where fresh > 2"
			result := ExtractConditions(query)
			if len(result.Errors) != 0 {
				t.Fatalf("unexpected extraction errors: %+v", result.Errors)
			}
			if result.ComputedFields["prior"] != "bytes" {
				t.Errorf("historical public computed-field map lost prior binding: %#v", result.ComputedFields)
			}
			if result.ComputedFields["mean"] != "" {
				t.Errorf("implicit wildcard alias was recorded as a computed field: %#v", result.ComputedFields)
			}
			if result.ComputedFields["fresh"] != "other" {
				t.Errorf("post-barrier explicit definition missing: %#v", result.ComputedFields)
			}

			priorCondition, meanCondition, freshCondition := false, false, false
			for _, condition := range result.Conditions {
				switch condition.Field {
				case "prior":
					priorCondition = true
					if command == "stats" && (condition.IsComputed || condition.SourceField != "") {
						t.Errorf("replacing stats stage retained a pre-stage binding: %+v", condition)
					}
					if command != "stats" && (!condition.IsComputed || condition.SourceField != "bytes") {
						t.Errorf("event/stream stats lost a preserved input binding: %+v", condition)
					}
				case "mean":
					meanCondition = true
					if condition.IsComputed || condition.SourceField != "" {
						t.Errorf("implicit wildcard alias fabricated downstream binding: %+v", condition)
					}
				case "fresh":
					freshCondition = true
					if !condition.IsComputed || condition.SourceField != "other" {
						t.Errorf("post-barrier definition lost its binding: %+v", condition)
					}
				}
			}
			if !priorCondition || !meanCondition || !freshCondition {
				t.Fatalf("expected downstream conditions missing: %+v", result.Conditions)
			}

			query = "index=main | join key [ search index=other | eval prior=bytes | " + command + " avg as mean by host | where host=1 | eval fresh=other ]"
			result = ExtractConditions(query)
			if len(result.Errors) != 0 || len(result.Joins) != 1 {
				t.Fatalf("unexpected nested extraction: errors=%+v joins=%+v", result.Errors, result.Joins)
			}
			expectedExposed := "fresh,host,key"
			if command != "stats" {
				expectedExposed = "fresh,host,key,prior"
			}
			exposed := strings.Join(result.Joins[0].ExposedFields, ",")
			if exposed != expectedExposed {
				t.Errorf("nested exposure = %q, want %s", exposed, expectedExposed)
			}
			jsonData, err := json.Marshal(result)
			if err != nil {
				t.Fatalf("marshal ParseResult: %v", err)
			}
			var roundTrip ParseResult
			if err := json.Unmarshal(jsonData, &roundTrip); err != nil {
				t.Fatalf("unmarshal ParseResult: %v", err)
			}
			if len(roundTrip.Joins) != 1 || strings.Join(roundTrip.Joins[0].ExposedFields, ",") != exposed {
				t.Errorf("JSON changed ordered nested exposure: %+v", roundTrip.Joins)
			}
		})
	}
}

func TestMixedImplicitAndKnownStatsOutputsKeepKnownAlias(t *testing.T) {
	for _, command := range []string{"stats", "eventstats", "streamstats"} {
		t.Run(command, func(t *testing.T) {
			query := "index=main | " + command + " avg count as n by host | where n=1"
			result := ExtractConditions(query)
			if len(result.Errors) != 0 || len(result.Aggregations) != 2 {
				t.Fatalf("unexpected extraction: %+v", result)
			}
			var count *Aggregation
			for i := range result.Aggregations {
				if result.Aggregations[i].Function == "count" {
					count = &result.Aggregations[i]
				}
			}
			if count == nil || count.Column != "n" || result.ComputedFields["n"] == "" {
				t.Errorf("known count alias was lost beside wildcard avg: %+v, computed=%#v", result.Aggregations, result.ComputedFields)
			}
			for _, condition := range result.Conditions {
				if condition.Field == "n" && (!condition.IsComputed || condition.SourceField != "count") {
					t.Errorf("known count alias not available downstream: %+v", condition)
				}
			}
		})
	}
}

func TestImplicitWildcardGeneratedNamesInvalidateOnlyCollidingBindings(t *testing.T) {
	for _, command := range []string{"eventstats avg", "streamstats avg"} {
		t.Run(command, func(t *testing.T) {
			query := `index=main | eval "avg(bytes)"=user | eval x=owner | ` + command + ` | where 'avg(bytes)'="alice" AND x="bob"`
			result := ExtractConditions(query)
			if len(result.Errors) != 0 {
				t.Fatalf("unexpected extraction: %+v", result.Errors)
			}
			for _, condition := range result.Conditions {
				switch condition.Field {
				case "avg(bytes)":
					if condition.IsComputed || condition.SourceField != "" {
						t.Errorf("wildcard-generated name retained stale input binding: %+v", condition)
					}
				case "x":
					if !condition.IsComputed || condition.SourceField != "owner" {
						t.Errorf("noncolliding input binding was lost: %+v", condition)
					}
				}
			}

			query = `index=main | eval x=user | ` + command + ` as x | where x="alice" | eval x=owner | where x="bob"`
			result = ExtractConditions(query)
			var sawUnknown, sawRedefined bool
			for _, condition := range result.Conditions {
				if condition.Field != "x" {
					continue
				}
				if condition.PipeStage == 3 {
					sawUnknown = true
					if condition.IsComputed || condition.SourceField != "" {
						t.Errorf("authored wildcard AS alias retained stale binding: %+v", condition)
					}
				} else if condition.PipeStage > 3 {
					sawRedefined = true
					if !condition.IsComputed || condition.SourceField != "owner" {
						t.Errorf("later explicit redefinition was not restored: %+v", condition)
					}
				}
			}
			if !sawUnknown || !sawRedefined {
				t.Errorf("missing before/after alias controls: %+v", result.Conditions)
			}

			query = `index=main | join key [ search index=other | eval "avg(bytes)"=user | ` + command + ` | where 'avg(bytes)'="alice" ]`
			result = ExtractConditions(query)
			if len(result.Joins) != 1 || len(result.Subsearches) != 1 {
				t.Fatalf("unexpected nested result: %+v", result)
			}
			for _, condition := range result.Subsearches[0].Conditions {
				if condition.Field == "avg(bytes)" && (condition.IsComputed || condition.SourceField != "") {
					t.Errorf("nested wildcard collision retained computed binding: %+v", condition)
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
			if len(roundTrip.Subsearches) != 1 || len(roundTrip.Subsearches[0].Conditions) == 0 {
				t.Errorf("JSON lost nested collision conditions: %+v", roundTrip.Subsearches)
			}
		})
	}
}

func TestImplicitWildcardNamespaceCollisionSuppressesMixedAlias(t *testing.T) {
	result := ExtractConditions(`index=main | stats AVG count as "avg(bytes)" by host | where 'avg(bytes)'=1`)
	if len(result.Errors) != 0 || len(result.Aggregations) != 2 {
		t.Fatalf("unexpected extraction: %+v", result)
	}
	count := result.Aggregations[1]
	if count.Column != "" || count.AuthoredAlias != "avg(bytes)" || count.BindingID != "" {
		t.Errorf("colliding authored alias was asserted as a column: %+v", count)
	}
	if _, ok := result.ComputedFields["avg(bytes)"]; ok {
		t.Errorf("colliding alias leaked into computed fields: %#v", result.ComputedFields)
	}
}

func TestImplicitWildcardAuthoredAliasPatternsInvalidateMatchingBindings(t *testing.T) {
	tests := []struct {
		name, query, field string
	}{
		{name: "all names", query: `index=main | eval bytes=user | eventstats avg as "*" | where bytes=1`, field: "bytes"},
		{name: "prefix wildcard", query: `index=main | eval value_bytes=user | eval x=owner | streamstats avg as value_* | where value_bytes=1 AND x=1`, field: "value_bytes"},
		{name: "unquoted prefix wildcard", query: `index=main | eval value_bytes=user | eventstats avg as value_* | where value_bytes=1`, field: "value_bytes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ExtractConditions(tt.query)
			if len(result.Errors) != 0 {
				t.Fatalf("unexpected extraction: %+v", result.Errors)
			}
			var sawCollision bool
			for _, condition := range result.Conditions {
				if condition.Field == tt.field {
					sawCollision = true
					if condition.IsComputed || condition.SourceField != "" {
						t.Errorf("pattern-colliding field kept stale source binding: %+v", condition)
					}
				}
				if condition.Field == "x" && (!condition.IsComputed || condition.SourceField != "owner") {
					t.Errorf("nonmatching field lost its binding: %+v", condition)
				}
			}
			if !sawCollision {
				t.Fatalf("missing collision condition for %q: %+v", tt.field, result.Conditions)
			}
			encoded, err := json.Marshal(result)
			if err != nil {
				t.Fatalf("marshal ParseResult: %v", err)
			}
			var roundTrip ParseResult
			if err := json.Unmarshal(encoded, &roundTrip); err != nil {
				t.Fatalf("unmarshal ParseResult: %v", err)
			}
			for _, condition := range roundTrip.Conditions {
				if condition.Field == tt.field && (condition.IsComputed || condition.SourceField != "") {
					t.Errorf("JSON round-trip restored stale source binding: %+v", condition)
				}
			}
		})
	}
}

func TestImplicitWildcardAliasPatternSuppressesMatchingKnownOutput(t *testing.T) {
	result := ExtractConditions(`index=main | stats avg as "value_*" count as value_bytes by host | where value_bytes=1`)
	if len(result.Errors) != 0 || len(result.Aggregations) != 2 {
		t.Fatalf("unexpected extraction: %+v", result)
	}
	count := result.Aggregations[1]
	if count.Column != "" || count.AuthoredAlias != "value_bytes" || count.BindingID != "" {
		t.Errorf("known alias colliding with wildcard pattern was asserted: %+v", count)
	}
	if _, ok := result.ComputedFields["value_bytes"]; ok {
		t.Errorf("pattern-colliding known alias leaked into computed fields: %#v", result.ComputedFields)
	}
}

func TestImplicitWildcardAliasPatternsSuppressDefaultAndExplicitOutputNames(t *testing.T) {
	queries := []string{
		`index=main | stats avg as "count*" count by host | where count=1`,
		`index=main | stats count, avg as "count*" by host | where count=1`,
		`index=main | stats avg as "sum(*)" sum(bytes) by host | where 'sum(bytes)'=1`,
		`index=main | stats avg as "count*" count as count by host | where count=1`,
	}
	for _, query := range queries {
		t.Run(query, func(t *testing.T) {
			result := ExtractConditions(query)
			if len(result.Errors) != 0 {
				t.Fatalf("unexpected extraction: %+v", result)
			}
			var collision *Aggregation
			for i := range result.Aggregations {
				if result.Aggregations[i].Function == "count" || result.Aggregations[i].Function == "sum" {
					collision = &result.Aggregations[i]
				}
			}
			if collision == nil || collision.Column != "" || collision.BindingID != "" {
				t.Fatalf("pattern-colliding output was asserted: %+v", result.Aggregations)
			}
			if strings.Contains(query, "count as count") && collision.AuthoredAlias != "count" {
				t.Errorf("authored alias was not preserved separately: %+v", collision)
			}
			encoded, err := json.Marshal(result)
			if err != nil {
				t.Fatalf("marshal ParseResult: %v", err)
			}
			var roundTrip ParseResult
			if err := json.Unmarshal(encoded, &roundTrip); err != nil {
				t.Fatalf("unmarshal ParseResult: %v", err)
			}
			if len(roundTrip.Aggregations) != len(result.Aggregations) {
				t.Fatalf("JSON lost aggregation records: %+v", roundTrip.Aggregations)
			}
			if got := AnalyzeQuery(query); len(got.Aggregations) != len(result.Aggregations) {
				t.Fatalf("graph omitted aggregations: %+v", got.Aggregations)
			}
		})
	}
}

func TestImplicitWildcardAliasPatternNestedScopeSurvivesJSON(t *testing.T) {
	query := `index=main | join key [ search index=other | eval value_bytes=user | eventstats avg as value_* | where value_bytes=1 ]`
	result := ExtractConditions(query)
	if len(result.Errors) != 0 || len(result.Joins) != 1 || len(result.Subsearches) != 1 {
		t.Fatalf("unexpected extraction: %+v", result)
	}
	for _, condition := range result.Subsearches[0].Conditions {
		if condition.Field == "value_bytes" && (condition.IsComputed || condition.SourceField != "") {
			t.Errorf("nested pattern collision retained stale source binding: %+v", condition)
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
	if len(roundTrip.Subsearches) != 1 {
		t.Fatalf("JSON lost nested pattern subsearch: %+v", roundTrip.Subsearches)
	}
	for _, condition := range roundTrip.Subsearches[0].Conditions {
		if condition.Field == "value_bytes" && (condition.IsComputed || condition.SourceField != "") {
			t.Errorf("JSON round-trip restored nested stale binding: %+v", condition)
		}
	}
}

func TestBareCountShorthandCIsNotImplicitWildcard(t *testing.T) {
	tests := []struct {
		query, command, column string
	}{
		{query: `index=main | stats c as n by host | where n=1`, command: "stats", column: "n"},
		{query: `index=main | stats c by host | where c=1`, command: "stats", column: "c"},
		{query: `index=main | eventstats c as n by host | where n=1`, command: "eventstats", column: "n"},
		{query: `index=main | streamstats c as n by host | where n=1`, command: "streamstats", column: "n"},
		{query: `index=main | stats c() as n by host | where n=1`, command: "stats", column: "n"},
		{query: `index=main | stats count as n by host | where n=1`, command: "stats", column: "n"},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			result := ExtractConditions(tt.query)
			if len(result.Errors) != 0 || len(result.Aggregations) != 1 {
				t.Fatalf("unexpected extraction: %+v", result)
			}
			aggregation := result.Aggregations[0]
			if aggregation.Command != tt.command || aggregation.Column != tt.column || aggregation.BindingID == "" {
				t.Errorf("bare count shorthand output was not preserved: %+v", aggregation)
			}
			if tt.column != "c" {
				if got := result.ComputedFields[tt.column]; got == "" {
					t.Errorf("known count output missing from computed fields: %#v", result.ComputedFields)
				}
			}
			for _, condition := range result.Conditions {
				if condition.Field == tt.column && condition.PipeStage > aggregation.PipeStage && !condition.IsComputed {
					t.Errorf("downstream count filter lost computed output metadata: %+v", condition)
				}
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

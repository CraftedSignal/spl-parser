package spl

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestFromCommandPreservesTypedResourceAcrossSyntaxForms(t *testing.T) {
	cases := []struct {
		name, query, field, value string
	}{
		{"datamodel_colon", `| from datamodel:Endpoint.Processes`, "_spl.datamodel", "Endpoint.Processes"},
		{"datamodel_space", `| from datamodel Endpoint.Processes`, "_spl.datamodel", "Endpoint.Processes"},
		{"datamodel_tab", "| from\tdatamodel\tEndpoint.Processes", "_spl.datamodel", "Endpoint.Processes"},
		{"lookup_colon", `| from lookup:threat_intel.csv`, "_spl.from.lookup", "threat_intel.csv"},
		{"lookup_quoted_space", `| from lookup "threat intel.csv"`, "_spl.from.lookup", "threat intel.csv"},
		{"lookup_colon_quoted_space", `| from lookup:"threat intel.csv"`, "_spl.from.lookup", "threat intel.csv"},
		{"lookup_quoted_pipe", `| from lookup:"threat|intel.csv"`, "_spl.from.lookup", "threat|intel.csv"},
		{"lookup_dotted_name", `| from lookup:threat.intel`, "_spl.from.lookup", "threat.intel"},
		{"savedsearch_colon", `| from savedsearch:auth_failures`, "_spl.from.savedsearch", "auth_failures"},
		{"savedsearch_space", `| from savedsearch auth_failures`, "_spl.from.savedsearch", "auth_failures"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed := ExtractConditions(tc.query)
			if len(parsed.Errors) != 0 {
				t.Fatalf("unexpected parse errors: %v", parsed.Errors)
			}
			if len(parsed.Commands) != 1 || parsed.Commands[0] != "from" {
				t.Fatalf("commands = %v", parsed.Commands)
			}
			if len(parsed.Conditions) != 1 {
				t.Fatalf("conditions = %+v", parsed.Conditions)
			}
			resource := parsed.Conditions[0]
			if resource.Field != tc.field || resource.Context != PredicateResource || resource.Value != tc.value || resource.PipeStage != 0 {
				t.Fatalf("resource = %+v", resource)
			}
			if strings.HasPrefix(tc.field, "_spl.datamodel") {
				if _, found := parsed.ComputedFields["_datamodel"]; found {
					t.Fatalf("resource metadata leaked into computed field mappings: %v", parsed.ComputedFields)
				}
			}
			if parsed.Dataflow == nil || parsed.Dataflow.Complete || len(parsed.Dataflow.Stages) != 1 {
				t.Fatalf("dataflow = %+v", parsed.Dataflow)
			}
			stage := parsed.Dataflow.Stages[0]
			if stage.Command != "from" || stage.Effect != "opaque" || strings.TrimSpace(stage.Source) != strings.TrimSpace(strings.TrimPrefix(tc.query, "|")) || stage.OutputScopeID == "" {
				t.Fatalf("stage provenance = %+v", stage)
			}
			if len(stage.Inputs) != 0 {
				t.Fatalf("generating source unexpectedly consumes pipeline input: %+v", stage.Inputs)
			}
			if len(parsed.Dataflow.Diagnostics) == 0 || parsed.Dataflow.Diagnostics[0].Code != "unsupported_stage_dataflow" {
				t.Fatalf("expected explicit opaque-stage diagnostic: %+v", parsed.Dataflow.Diagnostics)
			}

			semantic := AnalyzeQuery(tc.query)
			encoded, err := json.Marshal(semantic)
			if err != nil {
				t.Fatal(err)
			}
			var roundTrip SemanticQuery
			if err := json.Unmarshal(encoded, &roundTrip); err != nil {
				t.Fatal(err)
			}
			if len(roundTrip.Conditions) != 1 || roundTrip.Conditions[0].Field != tc.field || roundTrip.Conditions[0].Value != tc.value || roundTrip.Dataflow == nil || roundTrip.Dataflow.Stages[0].Source != stage.Source || len(roundTrip.Dataflow.Stages[0].Inputs) != 0 {
				t.Fatalf("semantic JSON lost source metadata: %s", encoded)
			}
			if strings.HasPrefix(tc.field, "_spl.datamodel") {
				if _, found := roundTrip.ComputedFields["_datamodel"]; found {
					t.Fatalf("semantic JSON exposed resource metadata as a computed field: %s", encoded)
				}
			}
		})
	}
}

func TestFromDatamodelSearchUsesOpaqueGeneratedFieldScope(t *testing.T) {
	query := `| from datamodel:Authentication.Authentication | search Authentication.action=failure earliest=-7d latest=now`
	parsed := ExtractConditions(query)
	if len(parsed.Errors) != 0 {
		t.Fatalf("unexpected parse errors: %v", parsed.Errors)
	}
	if len(parsed.Conditions) != 2 || parsed.Conditions[0].Field != "Authentication.action" || parsed.Conditions[0].Value != "failure" || parsed.Conditions[1].Field != "_spl.datamodel" {
		t.Fatalf("conditions = %+v", parsed.Conditions)
	}
	if parsed.Conditions[0].PipeStage != 1 || parsed.Conditions[0].FieldBinding == nil || parsed.Conditions[0].FieldBinding.Kind != "unknown" {
		t.Fatalf("downstream field should retain unknown provenance: %+v", parsed.Conditions[0])
	}
	if parsed.Dataflow == nil || parsed.Dataflow.Complete || len(parsed.Dataflow.Stages) != 2 || len(parsed.Dataflow.Stages[0].Inputs) != 0 || parsed.Dataflow.Stages[1].Effect != "filter" {
		t.Fatalf("dataflow = %+v", parsed.Dataflow)
	}
}

func TestFromCommandSupportsNormalSearchControls(t *testing.T) {
	query := `| from lookup:"threat intel.csv" | search category=credential_access earliest=-24h latest=now | sort -_time | head 20`
	parsed := ExtractConditions(query)
	if len(parsed.Errors) != 0 || len(parsed.Conditions) != 2 {
		t.Fatalf("normal controls after from = %+v", parsed)
	}
	if parsed.Conditions[0].Field != "category" || parsed.Conditions[0].PipeStage != 1 || parsed.Conditions[1].Field != "_spl.from.lookup" || parsed.Conditions[1].Value != "threat intel.csv" {
		t.Fatalf("search/source conditions = %+v", parsed.Conditions)
	}
	if parsed.Dataflow == nil || len(parsed.Dataflow.Stages) != 4 || parsed.Dataflow.Stages[0].Command != "from" || parsed.Dataflow.Stages[0].Inputs != nil || parsed.Dataflow.Stages[1].Command != "search" || parsed.Dataflow.Stages[2].Command != "sort" || parsed.Dataflow.Stages[3].Command != "head" {
		t.Fatalf("normal controls were not retained after from: %+v", parsed.Dataflow)
	}
	classified, err := ClassifyPipelineStagesContext(context.Background(), query)
	if err != nil || len(classified) != 4 || classified[0].CommandType != "from" || classified[1].CommandType != "search" || classified[2].CommandType != "sort" || classified[3].CommandType != "head" {
		t.Fatalf("stage classification after from = %+v, %v", classified, err)
	}
	semantic := AnalyzeQuery(query)
	if len(semantic.Errors) != 0 || semantic.Dataflow == nil || semantic.Dataflow.Stages[0].Command != "from" || len(semantic.Conditions) != 2 {
		t.Fatalf("semantic analysis after from = %+v", semantic)
	}
}

func TestFromResourceUsesParsedNameAndRejectsUnconsumedTail(t *testing.T) {
	for _, tc := range []struct{ query, field, value string }{
		{`| from datamodel : Endpoint.Processes`, "_spl.datamodel", "Endpoint.Processes"},
		{`| from datamodel: Endpoint.Processes`, "_spl.datamodel", "Endpoint.Processes"},
		{`| from datamodel :Endpoint.Processes`, "_spl.datamodel", "Endpoint.Processes"},
		{`| from lookup : threat_intel.csv`, "_spl.from.lookup", "threat_intel.csv"},
		{`| from lookup: threat_intel.csv`, "_spl.from.lookup", "threat_intel.csv"},
		{`| from lookup :threat_intel.csv`, "_spl.from.lookup", "threat_intel.csv"},
		{"| from ```type comment\nlookup:foo", "_spl.from.lookup", "foo"},
		{"| from lookup ```type comment\n:foo", "_spl.from.lookup", "foo"},
		{"| from lookup: ```name comment\nfoo", "_spl.from.lookup", "foo"},
		{"| from ```type comment``` lookup:foo", "_spl.from.lookup", "foo"},
		{"| from lookup:foo```tail comment```", "_spl.from.lookup", "foo"},
		{"| from\u00a0lookup\u00a0:\u00a0foo", "_spl.from.lookup", "foo"},
	} {
		t.Run(tc.query, func(t *testing.T) {
			result := ExtractConditions(tc.query)
			if len(result.Errors) != 0 {
				t.Fatalf("valid whitespace around source delimiter rejected: %v", result.Errors)
			}
			if len(result.Conditions) != 1 || result.Conditions[0].Field != tc.field || result.Conditions[0].Value != tc.value {
				t.Fatalf("resource did not follow parsed dataset name: %+v", result.Conditions)
			}
		})
	}
	for _, query := range []string{
		`| from lookup:foo:bar`,
		`| from lookup:foo garbage`,
		`| from lookup:foo/bar`,
		`| from lookup:foo,bar`,
		"| from lookup:foo```comment\n.bar",
	} {
		t.Run("unconsumed "+query, func(t *testing.T) {
			result := ExtractConditions(query)
			for _, condition := range result.Conditions {
				if condition.Context == PredicateResource {
					t.Fatalf("unconsumed source tail fabricated resource metadata: %+v", condition)
				}
			}
			if len(result.Errors) == 0 && !result.ExpressionIncomplete {
				t.Fatalf("unconsumed source tail was reported complete: %+v", result)
			}
		})
	}
}

func TestFromCommandNestedAndMalformedSources(t *testing.T) {
	nested := ExtractConditions(`| append [| from lookup:"threat intel.csv"]`)
	if len(nested.Errors) != 0 || len(nested.Subsearches) != 1 || len(nested.Subsearches[0].Errors) != 0 {
		t.Fatalf("nested from not preserved: %+v", nested)
	}
	if len(nested.Subsearches[0].Conditions) != 1 || nested.Subsearches[0].Conditions[0].Field != "_spl.from.lookup" || nested.Subsearches[0].Conditions[0].Value != "threat intel.csv" {
		t.Fatalf("nested source conditions = %+v", nested.Subsearches[0].Conditions)
	}
	if nested.Subsearches[0].Dataflow == nil || len(nested.Subsearches[0].Dataflow.Stages) != 1 || nested.Subsearches[0].Dataflow.Stages[0].Command != "from" || nested.Subsearches[0].Dataflow.Stages[0].Inputs != nil {
		t.Fatalf("nested source dataflow = %+v", nested.Subsearches[0].Dataflow)
	}
	for _, query := range []string{`| from datamodel:`, `| from lookup`, `| from unknown:source`} {
		t.Run(query, func(t *testing.T) {
			result := ExtractConditions(query)
			if len(result.Errors) == 0 {
				t.Fatalf("malformed/unsupported source accepted without error: %+v", result)
			}
			for _, condition := range result.Conditions {
				if condition.Context == PredicateResource && (strings.HasPrefix(condition.Field, "_spl.from.") || condition.Field == "_spl.datamodel") {
					t.Fatalf("invalid source produced resource metadata: %+v", condition)
				}
			}
		})
	}
}

func TestFromCommandHonorsContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	result := ExtractConditionsContext(ctx, `| from datamodel:Endpoint.Processes`)
	if len(result.Errors) == 0 || len(result.Conditions) != 0 {
		t.Fatalf("canceled parse returned partial source metadata: %+v", result)
	}
	semantic := AnalyzeQueryContext(ctx, `| from lookup:threat_intel.csv`)
	if len(semantic.Errors) == 0 || len(semantic.Conditions) != 0 {
		t.Fatalf("canceled semantic parse returned partial source metadata: %+v", semantic)
	}
}

func TestFromCommandHonorsWorkBudget(t *testing.T) {
	limits := defaultParseLimits()
	limits.maxWork = 1
	result := extractConditionsContext(context.Background(), `| from datamodel:Endpoint.Processes`, limits)
	if len(result.Errors) == 0 || len(result.Conditions) != 0 {
		t.Fatalf("work-limited extraction returned partial source metadata: %+v", result)
	}
	semantic := analyzeQueryContext(context.Background(), `| from lookup:threat_intel.csv`, limits)
	if len(semantic.Errors) == 0 || len(semantic.Conditions) != 0 || semantic.Dataflow != nil {
		t.Fatalf("work-limited semantic parse returned partial source metadata: %+v", semantic)
	}
}

func TestFromCommandBoundaryScanHonorsSharedWorkBudget(t *testing.T) {
	limits := defaultParseLimits()
	limits.maxWork = 1000
	result := extractConditionsContext(context.Background(), `| from lookup:threat-feed-2024.csv`, limits)
	if len(result.Errors) == 0 || !strings.Contains(result.Errors[0], "work budget") || len(result.Conditions) != 0 {
		t.Fatalf("bounded boundary scan returned partial source metadata: %+v", result)
	}
}

func TestFromCommandRequiresOwnedAuthenticatedBoundary(t *testing.T) {
	for _, query := range []string{
		`| from lookup:foo! | search a=b`,
		`| from lookup:foo]`,
		`| from lookup:foo *`,
		`| from lookup:foo [ * ]`,
		`| from lookup"foo"`,
		`| from savedsearch"foo bar"`,
		`| from datamodel"A.B"`,
		`| from lookup:""`,
		`| from savedsearch:""`,
		`| from datamodel:""`,
		"| from lookup:foo\u00a0bar",
		"| from lookup:foo```type comment\n-bar",
	} {
		t.Run(query, func(t *testing.T) {
			result := ExtractConditions(query)
			for _, condition := range result.Conditions {
				if condition.Context == PredicateResource && (condition.Field == "_spl.datamodel" || strings.HasPrefix(condition.Field, "_spl.from.")) {
					t.Fatalf("unauthenticated FROM source produced metadata: %+v", condition)
				}
			}
			if len(result.Errors) == 0 && !result.ExpressionIncomplete {
				t.Fatalf("malformed or unpiped FROM was reported complete: %+v", result)
			}
		})
	}
}

func TestFromCommandDoesNotClaimUnpipedSearchOrGenericText(t *testing.T) {
	for _, query := range []string{`from lookup:foo`, `from lookup foo`, `from datamodel:Endpoint.Processes`} {
		result := ExtractConditions(query)
		if len(result.Errors) == 0 {
			t.Fatalf("unpiped FROM-like text did not retain a syntax error: %+v", result)
		}
		if result.Dataflow != nil {
			t.Fatalf("unpiped FROM-like text produced dataflow: %+v", result)
		}
		for _, condition := range result.Conditions {
			if condition.Context == PredicateResource && (condition.Field == "_spl.datamodel" || strings.HasPrefix(condition.Field, "_spl.from.")) {
				t.Fatalf("unpiped text produced FROM metadata: %+v", condition)
			}
		}
	}
	for _, query := range []string{`| search from=foo`, `from=foo`} {
		result := ExtractConditions(query)
		if len(result.Conditions) == 0 || result.Conditions[0].Field != "from" || result.Conditions[0].Value != "foo" {
			t.Fatalf("ordinary search control changed: %+v", result)
		}
	}
}

func TestFromCommandAcceptsContiguousNumericAndHyphenatedNames(t *testing.T) {
	for _, tc := range []struct{ query, value string }{
		{`| from lookup:7zip.csv`, "7zip.csv"},
		{`| from lookup:2024-threats.csv`, "2024-threats.csv"},
		{`| from lookup:threats.2024.csv`, "threats.2024.csv"},
		{`| from lookup:threat-feed-2024.csv`, "threat-feed-2024.csv"},
		{`| from savedsearch:daily-report-2024`, "daily-report-2024"},
	} {
		t.Run(tc.query, func(t *testing.T) {
			parsed := ExtractConditions(tc.query)
			if len(parsed.Errors) != 0 || len(parsed.Conditions) != 1 || parsed.Conditions[0].Value != tc.value {
				t.Fatalf("contiguous dataset name rejected or changed: %+v", parsed)
			}
		})
	}
}

func TestFromCommandDecodesQuotedNameExactlyOnce(t *testing.T) {
	for _, tc := range []struct{ query, value string }{
		{`| from lookup:"\"foo.csv\""`, `"foo.csv"`},
		{`| from lookup:" foo.csv "`, ` foo.csv `},
		{`| from lookup:" "`, ` `},
		{`| from savedsearch:"'VIP'"`, `'VIP'`},
		{`| from lookup:"foo\\bar.csv"`, `foo\bar.csv`},
	} {
		t.Run(tc.query, func(t *testing.T) {
			parsed := ExtractConditions(tc.query)
			semantic := AnalyzeQuery(tc.query)
			if len(parsed.Errors) != 0 || len(parsed.Conditions) != 1 || parsed.Conditions[0].Value != tc.value {
				t.Fatalf("resource value was not decoded exactly once: %+v", parsed)
			}
			if parsed.Conditions[0].RHS == nil || parsed.Conditions[0].RHS.Source != strings.TrimPrefix(tc.query, "| from lookup:") {
				// Savedsearch uses a different source prefix; all cases still require the
				// exact authored quoted source to survive on the typed operand.
				raw := tc.query[strings.Index(tc.query, ":")+1:]
				if parsed.Conditions[0].RHS == nil || parsed.Conditions[0].RHS.Source != raw {
					t.Fatalf("raw quoted source changed: %+v", parsed.Conditions[0].RHS)
				}
			}
			encoded, err := json.Marshal(semantic)
			if err != nil {
				t.Fatal(err)
			}
			var roundTrip SemanticQuery
			if err := json.Unmarshal(encoded, &roundTrip); err != nil {
				t.Fatal(err)
			}
			if len(semantic.Conditions) != 1 || len(roundTrip.Conditions) != 1 || semantic.Conditions[0].Value != tc.value || roundTrip.Conditions[0].Value != tc.value {
				t.Fatalf("quoted resource value changed across JSON: %s; %+v", encoded, roundTrip.Conditions)
			}
		})
	}
}

func TestFromDatamodelCompatibilityMetadataDoesNotBindSearchField(t *testing.T) {
	parsed := ExtractConditions(`| from datamodel:A.B | search _datamodel=evil`)
	if len(parsed.Errors) != 0 || len(parsed.Conditions) != 2 {
		t.Fatalf("datamodel compatibility source lost: %+v", parsed)
	}
	if parsed.Conditions[0].Field != "_datamodel" || parsed.Conditions[0].IsComputed || parsed.Conditions[0].SourceField != "" {
		t.Fatalf("compatibility metadata falsely bound an event field: %+v", parsed.Conditions[0])
	}
	if ClassifyFieldProvenance(parsed, "_datamodel") != ProvenanceAmbiguous {
		t.Fatalf("field provenance without joins should remain ambiguous: %+v", parsed)
	}
	joined := ExtractConditions(`| from datamodel:A.B | join id [| search id=1] | where _datamodel=evil`)
	if len(joined.Errors) != 0 || len(joined.Conditions) == 0 || ClassifyFieldProvenance(joined, "_datamodel") != ProvenanceAmbiguous {
		t.Fatalf("from metadata created false main-side provenance: %+v (%v)", joined, ClassifyFieldProvenance(joined, "_datamodel"))
	}
	encoded, err := json.Marshal(joined)
	if err != nil {
		t.Fatal(err)
	}
	var joinedRoundTrip ParseResult
	if err := json.Unmarshal(encoded, &joinedRoundTrip); err != nil {
		t.Fatal(err)
	}
	if ClassifyFieldProvenance(&joinedRoundTrip, "_datamodel") != ProvenanceAmbiguous {
		t.Fatalf("JSON round-trip created false main-side provenance: %s", encoded)
	}
	eval := ExtractConditions(`| from datamodel:A.B | eval _datamodel=real_field | search _datamodel=evil`)
	if len(eval.Errors) != 0 || len(eval.Conditions) != 2 || !eval.Conditions[0].IsComputed || eval.Conditions[0].SourceField != "real_field" {
		t.Fatalf("real eval mapping was not retained: %+v", eval)
	}
	if eval.ComputedFields["_datamodel"] != "real_field" || ClassifyFieldProvenance(eval, "_datamodel") != ProvenanceAmbiguous {
		t.Fatalf("real eval mapping was lost or no-join provenance changed: %+v", eval)
	}
}

func TestFromResourceConditionsDoNotBecomeJoinedFields(t *testing.T) {
	for _, query := range []string{
		`| join id [| from lookup:foo] | search _spl.from.lookup=evil`,
		`| append [| from lookup:foo] | search _spl.from.lookup=evil`,
	} {
		t.Run(query, func(t *testing.T) {
			parsed := ExtractConditions(query)
			if len(parsed.Errors) != 0 || len(parsed.Joins) != 1 {
				t.Fatalf("resource subsearch parse failed: %+v", parsed)
			}
			for _, field := range parsed.Joins[0].ExposedFields {
				if field == "_spl.from.lookup" {
					t.Fatalf("resource metadata was exposed as a joined event field: %+v", parsed.Joins[0])
				}
			}
			if ClassifyFieldProvenance(parsed, "_spl.from.lookup") != ProvenanceAmbiguous {
				t.Fatalf("resource metadata created joined provenance: %+v", parsed.Joins[0])
			}
			encoded, err := json.Marshal(parsed)
			if err != nil {
				t.Fatal(err)
			}
			var roundTrip ParseResult
			if err := json.Unmarshal(encoded, &roundTrip); err != nil {
				t.Fatal(err)
			}
			if ClassifyFieldProvenance(&roundTrip, "_spl.from.lookup") != ProvenanceAmbiguous {
				t.Fatalf("JSON round-trip exposed resource as a joined field: %s", encoded)
			}
		})
	}

	actualField := ExtractConditions(`| join id [| search _spl.from.lookup=event] | where _spl.from.lookup=evil`)
	if len(actualField.Errors) != 0 || len(actualField.Joins) != 1 || ClassifyFieldProvenance(actualField, "_spl.from.lookup") != ProvenanceJoined {
		t.Fatalf("authored event field sharing the resource name was hidden: %+v", actualField)
	}
}

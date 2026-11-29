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
			if strings.HasPrefix(tc.field, "_spl.datamodel") && parsed.ComputedFields["_datamodel"] != tc.value {
				t.Fatalf("_datamodel compatibility metadata = %v", parsed.ComputedFields)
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
			if strings.HasPrefix(tc.field, "_spl.datamodel") && roundTrip.ComputedFields["_datamodel"] != tc.value {
				t.Fatalf("semantic JSON lost datamodel compatibility metadata: %s", encoded)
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

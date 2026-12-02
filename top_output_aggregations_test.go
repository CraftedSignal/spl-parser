package spl

import (
	"context"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

func TestTopAndRareAggregationMetadataFollowsOutputOptions(t *testing.T) {
	tests := []struct {
		name  string
		query string
		want  []string
	}{
		{
			name:  "default output names",
			query: `search index=main | top uri`,
			want:  []string{"count", "percent"},
		},
		{
			name:  "renamed count and hidden percent",
			query: `search index=main | top countfield=total percentfield=share showcount=t showperc=f uri`,
			want:  []string{"total"},
		},
		{
			name:  "two post-by options with quoted output names",
			query: `search index=main | top uri by status countfield="event total" percentfield="percentage share"`,
			want:  []string{"event total", "percentage share"},
		},
		{
			name:  "rare output options",
			query: `search index=main | rare countfield=total showcount=f showperc=t uri`,
			want:  []string{"percent"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ExtractConditions(tt.query)
			if len(result.Errors) != 0 {
				t.Fatalf("unexpected parse errors: %v", result.Errors)
			}
			if len(result.Aggregations) != len(tt.want) {
				t.Fatalf("got aggregation output columns %#v, want %v", result.Aggregations, tt.want)
			}
			for i, aggregation := range result.Aggregations {
				if aggregation.Column != tt.want[i] {
					t.Fatalf("aggregation %d has output column %q, want %q", i, aggregation.Column, tt.want[i])
				}
			}
		})
	}
}

func TestTopOutputMetadataFlowsThroughSemanticAnalysisAndBindings(t *testing.T) {
	query := `search index=main | top countfield=total percentfield=share uri | where share>1`
	parsed, semantic := ExtractConditions(query), AnalyzeQuery(query)
	for api, result := range map[string]struct {
		errors       []string
		aggregations []Aggregation
		conditions   []Condition
		flow         *QueryDataflow
	}{
		"extract": {parsed.Errors, parsed.Aggregations, parsed.Conditions, parsed.Dataflow},
		"analyze": {semantic.Errors, semantic.Aggregations, semantic.Conditions, semantic.Dataflow},
	} {
		if len(result.errors) != 0 || result.flow == nil || !result.flow.Complete {
			t.Fatalf("%s did not resolve top-stage outputs: errors=%v flow=%+v", api, result.errors, result.flow)
		}
		if len(result.aggregations) != 2 || result.aggregations[0].Column != "total" || result.aggregations[1].Column != "share" {
			t.Fatalf("%s aggregation aliases changed: %+v", api, result.aggregations)
		}
		var condition *Condition
		for i := range result.conditions {
			if result.conditions[i].Field == "share" {
				condition = &result.conditions[i]
				break
			}
		}
		if condition == nil || condition.FieldBinding == nil || condition.FieldBinding.Kind != "binding" {
			t.Fatalf("%s failed to bind the renamed top percent output: %+v", api, result.conditions)
		}
		foundOutput := false
		for _, binding := range result.flow.Bindings {
			if binding.ID == condition.FieldBinding.BindingID && binding.Field == "share" && binding.Kind == "aggregate" {
				foundOutput = true
				break
			}
		}
		if !foundOutput {
			t.Fatalf("%s share reference did not point to the top percentage binding: %+v", api, condition.FieldBinding)
		}
	}
}

func TestTopMalformedBooleanDoesNotClaimDefaultOutput(t *testing.T) {
	parsed := ExtractConditions(`search index=main | top showcount=maybe uri`)
	semantic := AnalyzeQuery(`search index=main | top showcount=maybe uri`)
	for api, result := range map[string]struct {
		errors       []string
		incomplete   bool
		dataflow     *QueryDataflow
		aggregations []Aggregation
	}{
		"extract": {parsed.Errors, parsed.ExpressionIncomplete, parsed.Dataflow, parsed.Aggregations},
		"analyze": {semantic.Errors, semantic.ExpressionIncomplete, semantic.Dataflow, semantic.Aggregations},
	} {
		if len(result.errors) == 0 || !strings.Contains(strings.Join(result.errors, " "), "invalid or unsupported top option") || !result.incomplete || result.dataflow != nil {
			t.Fatalf("%s did not surface invalid boolean option: %+v", api, result)
		}
		for _, aggregation := range result.aggregations {
			if aggregation.Function == "count" {
				t.Fatalf("%s invalid showcount claimed the default count output: %+v", api, result.aggregations)
			}
		}
	}
}

func TestTopUseotherRequiresDocumentedBooleanValue(t *testing.T) {
	for _, tt := range []struct {
		name    string
		value   string
		invalid bool
	}{
		{name: "true", value: "true"},
		{name: "false abbreviation", value: "f"},
		{name: "malformed", value: "maybe", invalid: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			result := ExtractConditions(`search index=main | top useother=` + tt.value + ` uri`)
			if tt.invalid {
				if len(result.Errors) == 0 || !strings.Contains(strings.Join(result.Errors, " "), "invalid or unsupported top option") || !result.ExpressionIncomplete || result.Dataflow != nil {
					t.Fatalf("malformed useother value was not surfaced: %+v", result)
				}
				return
			}
			if len(result.Errors) != 0 || result.ExpressionIncomplete || result.Dataflow == nil {
				t.Fatalf("valid useother value was rejected: %+v", result)
			}
		})
	}
}

func TestTopEmptyOutputNameDoesNotFallBackToDefault(t *testing.T) {
	result := ExtractConditions(`search index=main | top countfield="" uri`)
	if len(result.Errors) != 0 {
		t.Fatalf("parser rejected an option whose empty-string semantics are unspecified: %v", result.Errors)
	}
	if len(result.Aggregations) != 2 || result.Aggregations[0].Function != "count" || result.Aggregations[0].Column != "" ||
		result.Aggregations[1].Function != "percent" || result.Aggregations[1].Column != "percent" {
		t.Fatalf("empty authored output name was replaced with a default or lost its unknown column: %+v", result.Aggregations)
	}
}

func TestTopOptionRangeUsesSharedWorkBudget(t *testing.T) {
	query := `top countfield="a very long authored output column name" uri`
	parser := NewSPLParser(antlr.NewCommonTokenStream(NewSPLLexer(antlr.NewInputStream(query)), antlr.TokenDefaultChannel))
	root := parser.Root()
	var options []ITopOptionContext
	for _, stage := range root.Query().AllPipelineStage() {
		if command := stage.TopCommand(); command != nil {
			options = command.AllTopOption()
			break
		}
	}
	if len(options) != 1 {
		t.Fatalf("fixture did not parse one top option: %v", options)
	}

	budget := &parseBudget{ctx: context.Background(), limits: parseLimits{maxWork: 1}}
	extractor := &conditionExtractor{budget: budget}
	defer func() {
		recovered := recover()
		abort, ok := recovered.(budgetAbort)
		if !ok || abort.err == nil || !strings.Contains(abort.err.Error(), "work budget") {
			t.Fatalf("long option range escaped the shared work budget: %v", recovered)
		}
	}()
	extractor.addValueCountAggregations("top", options)
	t.Fatal("option range was not charged against the shared work budget")
}

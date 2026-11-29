package spl

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

func TestTstatsPrestatsAppendAndIgnoredAlias(t *testing.T) {
	result := ExtractConditions(`| tstats prestats=true append=true count as total where index=main by host`)
	if len(result.Errors) != 0 {
		t.Fatalf("unexpected errors: %v", result.Errors)
	}
	if len(result.Aggregations) != 1 {
		t.Fatalf("aggregations = %+v, want one", result.Aggregations)
	}
	aggregation := result.Aggregations[0]
	if aggregation.Column != "" {
		t.Errorf("prestats output column = %q, want unknown", aggregation.Column)
	}
	if aggregation.AuthoredAlias != "total" {
		t.Errorf("authored alias = %q, want total", aggregation.AuthoredAlias)
	}
	if _, ok := result.ComputedFields["total"]; ok {
		t.Errorf("prestats alias was registered as a computed output: %+v", result.ComputedFields)
	}
	if len(result.GroupByFields) != 1 || result.GroupByFields[0] != "host" {
		t.Errorf("group-by fields = %v, want [host]", result.GroupByFields)
	}

	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatalf("marshal result: %v", err)
	}
	if strings.Contains(string(encoded), `"column"`) || !strings.Contains(string(encoded), `"authored_alias":"total"`) {
		t.Errorf("JSON must preserve the alias without asserting an output column: %s", encoded)
	}
	semanticResult := AnalyzeQuery(`| tstats prestats=true count as total where index=main by host`)
	if len(semanticResult.Aggregations) != 1 || semanticResult.Aggregations[0].Column != "" || semanticResult.Aggregations[0].AuthoredAlias != "total" {
		t.Fatalf("semantic aggregation = %+v, want preserved alias and unknown output column", semanticResult.Aggregations)
	}
	semantic, err := json.Marshal(semanticResult)
	if err != nil {
		t.Fatalf("marshal semantic result: %v", err)
	}
	if strings.Contains(string(semantic), `"column"`) || !strings.Contains(string(semantic), `"authored_alias":"total"`) {
		t.Errorf("semantic JSON must preserve the alias without asserting an output column: %s", semantic)
	}
	if result.Dataflow == nil {
		t.Fatal("expected dataflow result")
	}
	for _, binding := range result.Dataflow.Bindings {
		if binding.Field == "total" {
			t.Errorf("prestats alias appeared as a dataflow output binding: %+v", binding)
		}
	}
}

func TestTstatsPrestatsAliasAndColumnControls(t *testing.T) {
	tests := []struct {
		name         string
		options      string
		wantColumn   string
		wantAlias    string
		wantComputed bool
		withAlias    bool
	}{
		{name: "default false", withAlias: true, wantColumn: "total", wantAlias: "", wantComputed: true},
		{name: "explicit false", options: "prestats=false ", withAlias: true, wantColumn: "total", wantAlias: "", wantComputed: true},
		{name: "true with alias", options: "prestats=t ", withAlias: true, wantAlias: "total"},
		{name: "true without alias", options: "prestats=true "},
		{name: "unknown boolean", options: "prestats=maybe ", withAlias: true, wantAlias: "total"},
		{name: "macro with default", options: "`maybe_prestats` ", withAlias: true, wantAlias: "total"},
		{name: "macro with explicit false", options: "prestats=false `maybe_prestats` ", withAlias: true, wantAlias: "total"},
		{name: "conflicting duplicate options", options: "prestats=true prestats=false ", withAlias: true, wantAlias: "total"},
		{name: "repeated duplicate options", options: "prestats=false prestats=false ", withAlias: true, wantAlias: "total"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			alias := ""
			if tt.withAlias {
				alias = " as total"
			}
			result := ExtractConditions(`| tstats ` + tt.options + `count` + alias + ` where index=main by host`)
			if len(result.Errors) != 0 {
				t.Fatalf("unexpected errors: %v", result.Errors)
			}
			if len(result.Aggregations) != 1 {
				t.Fatalf("aggregations = %+v, want one", result.Aggregations)
			}
			aggregation := result.Aggregations[0]
			if aggregation.Column != tt.wantColumn || aggregation.AuthoredAlias != tt.wantAlias {
				t.Errorf("aggregation = %+v, want column %q and authored alias %q", aggregation, tt.wantColumn, tt.wantAlias)
			}
			_, computed := result.ComputedFields["total"]
			if computed != tt.wantComputed {
				t.Errorf("computed alias presence = %t, want %t (%v)", computed, tt.wantComputed, result.ComputedFields)
			}
		})
	}
}

func TestMstatsPrestatsAppendAndAliasControls(t *testing.T) {
	tests := []struct {
		name         string
		options      string
		wantColumn   string
		wantAlias    string
		wantComputed bool
	}{
		{name: "default false", wantColumn: "total", wantAlias: "", wantComputed: true},
		{name: "explicit false", options: "prestats=f ", wantColumn: "total", wantAlias: "", wantComputed: true},
		{name: "true short spelling", options: "prestats=t append=true ", wantAlias: "total"},
		{name: "unknown boolean", options: "prestats=maybe ", wantAlias: "total"},
		{name: "macro with default", options: "`maybe_prestats` ", wantAlias: "total"},
		{name: "macro with explicit false", options: "prestats=false `maybe_prestats` ", wantAlias: "total"},
		{name: "conflicting duplicate options", options: "prestats=true prestats=false ", wantAlias: "total"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ExtractConditions(`| mstats ` + tt.options + `count(_value) as total where metric_name=cpu by host`)
			if len(result.Errors) != 0 {
				t.Fatalf("unexpected errors: %v", result.Errors)
			}
			if len(result.Aggregations) != 1 {
				t.Fatalf("aggregations = %+v, want one", result.Aggregations)
			}
			aggregation := result.Aggregations[0]
			if aggregation.Column != tt.wantColumn || aggregation.AuthoredAlias != tt.wantAlias {
				t.Errorf("aggregation = %+v, want column %q and authored alias %q", aggregation, tt.wantColumn, tt.wantAlias)
			}
			_, computed := result.ComputedFields["total"]
			if computed != tt.wantComputed {
				t.Errorf("computed alias presence = %t, want %t (%v)", computed, tt.wantComputed, result.ComputedFields)
			}
		})
	}
}

func TestMstatsPrestatsWithoutAliasDoesNotInventColumn(t *testing.T) {
	result := ExtractConditions(`| mstats prestats=true count(_value) where metric_name=cpu by host`)
	if len(result.Errors) != 0 {
		t.Fatalf("unexpected errors: %v", result.Errors)
	}
	if len(result.Aggregations) != 1 {
		t.Fatalf("aggregations = %+v, want one", result.Aggregations)
	}
	aggregation := result.Aggregations[0]
	if aggregation.Function != "count" || aggregation.Field != "_value" {
		t.Errorf("prestats function/input were not preserved: %+v", aggregation)
	}
	if aggregation.Column != "" || aggregation.AuthoredAlias != "" {
		t.Errorf("prestats must not invent an output column or alias: %+v", aggregation)
	}
}

func TestPrestatsSuppressionPreservesEarlierComputedAlias(t *testing.T) {
	result := ExtractConditions(`| stats count as total | tstats prestats=true count as total where index=main by host`)
	if len(result.Errors) != 0 {
		t.Fatalf("unexpected errors: %v", result.Errors)
	}
	if result.ComputedFields["total"] != "count" {
		t.Errorf("earlier computed field was erased or replaced: %v", result.ComputedFields)
	}
	if len(result.Aggregations) != 2 || result.Aggregations[0].Column != "total" || result.Aggregations[1].Column != "" || result.Aggregations[1].AuthoredAlias != "total" {
		t.Errorf("aggregations do not distinguish earlier output from prestats alias: %+v", result.Aggregations)
	}
}

func TestPrestatsOpaqueStageHidesEarlierFlatBindings(t *testing.T) {
	tests := []struct {
		name    string
		command string
	}{
		{name: "tstats append", command: `tstats prestats=true append=true count as total where index=main by host`},
		{name: "tstats no append", command: `tstats prestats=true count as total where index=main by host`},
		{name: "mstats append", command: `mstats prestats=true append=true count(_value) as total where metric_name=cpu by host`},
		{name: "mstats no append", command: `mstats prestats=true count(_value) as total where metric_name=cpu by host`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ExtractConditions(`index=main | eval x=user,total=user | ` + tt.command + ` | search x=1 total=1`)
			if len(result.Errors) != 0 {
				t.Fatalf("unexpected errors: %v", result.Errors)
			}
			for _, field := range []string{"x", "total"} {
				if result.ComputedFields[field] != "user" {
					t.Errorf("prestats suppression erased historical %s metadata: %v", field, result.ComputedFields)
				}
				found := false
				for _, condition := range result.Conditions {
					if condition.Field == field && condition.Value == "1" {
						found = true
						if condition.IsComputed || condition.SourceField != "" {
							t.Errorf("post-prestats filter inherited stale %s binding: %+v", field, condition)
						}
					}
				}
				if !found {
					t.Errorf("post-prestats filter for %s not found: %+v", field, result.Conditions)
				}
			}
			encoded, err := json.Marshal(result)
			if err != nil {
				t.Fatalf("marshal result: %v", err)
			}
			if !strings.Contains(string(encoded), `"computed_fields":{"total":"user","x":"user"}`) {
				t.Errorf("historical computed fields missing from JSON: %s", encoded)
			}
		})
	}
}

func TestPrestatsOpaqueStageAllowsLaterComputedRedefinition(t *testing.T) {
	result := ExtractConditions(`index=main | eval x=user | tstats prestats=true count as total where index=main by host | eval x=host | search x=1`)
	if len(result.Errors) != 0 {
		t.Fatalf("unexpected errors: %v", result.Errors)
	}
	found := false
	for _, condition := range result.Conditions {
		if condition.Field == "x" && condition.Value == "1" {
			found = true
			if !condition.IsComputed || condition.SourceField != "host" {
				t.Errorf("later explicit definition did not restore binding: %+v", condition)
			}
		}
	}
	if !found {
		t.Errorf("post-redefinition filter condition not found: %+v", result.Conditions)
	}
}

func TestTstatsAppendOptionDoesNotChangePipelineAppend(t *testing.T) {
	result := ExtractConditions(`| tstats prestats=t append=t count where index=main by host | append [ search index=other ]`)
	if len(result.Errors) != 0 {
		t.Fatalf("unexpected errors: %v", result.Errors)
	}
	stages := ClassifyPipelineStages(`| tstats prestats=t append=t count where index=main by host | append [ search index=other ]`)
	if len(stages) != 2 || stages[0].CommandType != "tstats" || stages[1].CommandType != "append" {
		t.Errorf("stages = %+v, want tstats then append", stages)
	}
}

func TestTstatsPrestatsOptionScanIsCachedAndBudgeted(t *testing.T) {
	const count = 48
	query := "tstats " + strings.Repeat("scope=main ", count) + strings.Repeat("count ", count) + "where index=main"
	command, ok := splParserForTest(t, query).TstatsCommand().(*TstatsCommandContext)
	if !ok {
		t.Fatal("expected tstats command context")
	}
	budget := &parseBudget{ctx: context.Background(), limits: parseLimits{maxInputBytes: 1 << 20, maxNestingDepth: 100, maxTokens: 1 << 20, maxWork: 100000, maxOutputItems: 10000}}
	extractor := &conditionExtractor{budget: budget, currentStage: 0, statsOutputNameUnknown: make(map[antlr.ParserRuleContext]bool)}
	extractor.EnterTstatsCommand(command)
	if extractor.statsOutputNameUnknown[command] {
		t.Fatal("unrelated options should leave default prestats mode known")
	}
	beforeLookups := budget.work
	functions := command.AllStatsFunction()
	if len(functions) != count {
		t.Fatalf("parsed %d stats functions, want %d", len(functions), count)
	}
	for _, function := range functions {
		statsFunction, ok := function.(*StatsFunctionContext)
		if !ok {
			t.Fatal("expected concrete stats-function context")
		}
		if extractor.tstatsPrestatsOutputNameUnknown(statsFunction) {
			t.Fatal("cached default output name unexpectedly unknown")
		}
	}
	if got := budget.work - beforeLookups; got != count {
		t.Fatalf("cached option lookup charged %d work units for %d functions, want one per lookup", got, count)
	}
	if budget.work > 12*count {
		t.Fatalf("option/function traversal work grew unexpectedly: %d for %d options and functions", budget.work, count)
	}
}

func TestTstatsPrestatsOptionScanHonorsWorkAndCancellation(t *testing.T) {
	command, ok := splParserForTest(t, `tstats prestats=false count where index=main`).TstatsCommand().(*TstatsCommandContext)
	if !ok {
		t.Fatal("expected tstats command context")
	}
	for _, tc := range []struct {
		name   string
		budget *parseBudget
	}{
		{name: "work budget", budget: &parseBudget{ctx: context.Background(), limits: parseLimits{maxWork: 1}}},
		{name: "canceled", budget: canceledParseBudget(t)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recovered := recover(); recovered == nil {
					t.Fatal("option scan did not abort at its shared budget boundary")
				} else if _, ok := recovered.(budgetAbort); !ok {
					t.Fatalf("unexpected panic: %v", recovered)
				}
			}()
			tstatsPrestatsOutputUnknown(command, tc.budget)
		})
	}
}

func canceledParseBudget(t *testing.T) *parseBudget {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return &parseBudget{ctx: ctx, limits: defaultParseLimits()}
}

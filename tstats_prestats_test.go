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

func TestTstatsSourceWhereDoesNotUsePriorStreamBindings(t *testing.T) {
	result := ExtractConditions(`index=main | eval x=user | tstats prestats=true append=true count where x=1 by host | search x=2`)
	if len(result.Errors) != 0 {
		t.Fatalf("unexpected errors: %v", result.Errors)
	}
	var sourceWhere, downstream *Condition
	for i := range result.Conditions {
		condition := &result.Conditions[i]
		if condition.Field == "x" && condition.Value == "1" {
			sourceWhere = condition
		}
		if condition.Field == "x" && condition.Value == "2" {
			downstream = condition
		}
	}
	if sourceWhere == nil || downstream == nil {
		t.Fatalf("missing tstats source/downstream filters: %+v", result.Conditions)
	}
	if sourceWhere.IsComputed || sourceWhere.SourceField != "" || sourceWhere.FieldBinding == nil || sourceWhere.FieldBinding.Kind == "binding" {
		t.Errorf("tstats WHERE inherited a prior stream binding: %+v", *sourceWhere)
	}
	if downstream.IsComputed || downstream.SourceField != "" || downstream.FieldBinding == nil || downstream.FieldBinding.Kind == "binding" {
		t.Errorf("post-tstats filter inherited a prior stream binding: %+v", *downstream)
	}
	var tstatsStage *DataflowStage
	for i := range result.Dataflow.Stages {
		if result.Dataflow.Stages[i].Command == "tstats" {
			tstatsStage = &result.Dataflow.Stages[i]
		}
	}
	if tstatsStage == nil || len(tstatsStage.Inputs) != 1 {
		t.Fatalf("tstats append input was not retained in stage graph: %+v", result.Dataflow)
	}
	if sourceWhere.InputScopeID == tstatsStage.Inputs[0].ScopeID {
		t.Errorf("tstats source filter reused the append/input stream scope: %+v", *sourceWhere)
	}
}

func TestMstatsSourceWhereDoesNotUsePriorStreamBindings(t *testing.T) {
	result := ExtractConditions(`index=main | eval metric_name=source | mstats prestats=false count(_value) where metric_name=cpu by host | search metric_name=cpu`)
	if len(result.Errors) != 0 {
		t.Fatalf("unexpected errors: %v", result.Errors)
	}
	for _, value := range []string{"cpu"} {
		found := 0
		for _, condition := range result.Conditions {
			if condition.Field == "metric_name" && condition.Value == value {
				found++
				if condition.IsComputed || condition.SourceField != "" || condition.FieldBinding == nil || condition.FieldBinding.Kind == "binding" {
					t.Errorf("mstats source/downstream predicate inherited prior binding: %+v", condition)
				}
			}
		}
		if found != 2 {
			t.Errorf("found %d metric_name predicates, want source and downstream filters: %+v", found, result.Conditions)
		}
	}
}

func TestOpaqueStatsSubsearchExposureUsesCurrentFields(t *testing.T) {
	tests := []struct {
		name       string
		child      string
		wrapper    string
		wantExpose bool
	}{
		{name: "drops earlier eval", child: `search index=other | eval x=user | tstats prestats=true append=true count where index=other by host`},
		{name: "drops append rename of earlier field", wrapper: "append", child: `search index=other | eval user=source | tstats prestats=true append=true count where index=other by host | rename user as x`},
		{name: "keeps later eval", child: `search index=other | eval x=user | tstats prestats=true append=true count where index=other by host | eval x=other`, wantExpose: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wrapper := tt.wrapper
			if wrapper == "" {
				wrapper = "join host"
			}
			query := `index=main | ` + wrapper + ` [` + tt.child + `] | search x=1`
			result := ExtractConditions(query)
			if len(result.Errors) != 0 {
				t.Fatalf("unexpected errors: %v", result.Errors)
			}
			if len(result.Joins) != 1 || result.Joins[0].Subsearch == nil {
				t.Fatalf("join child result missing: %+v", result.Joins)
			}
			childResult := result.Joins[0].Subsearch
			if childResult.ComputedFields["x"] != "user" && tt.name == "drops earlier eval" {
				t.Errorf("historical computed map should retain x=user: %v", childResult.ComputedFields)
			}
			found := containsString(result.Joins[0].ExposedFields, "x")
			if found != tt.wantExpose {
				t.Errorf("exposed fields = %v, x present=%t want %t", result.Joins[0].ExposedFields, found, tt.wantExpose)
			}
			encoded, err := json.Marshal(result)
			if err != nil {
				t.Fatalf("marshal result: %v", err)
			}
			var roundTrip ParseResult
			if err := json.Unmarshal(encoded, &roundTrip); err != nil {
				t.Fatalf("unmarshal result: %v", err)
			}
			if len(roundTrip.Joins) != 1 || containsString(roundTrip.Joins[0].ExposedFields, "x") != tt.wantExpose {
				t.Errorf("JSON roundtrip changed exposure: %+v", roundTrip.Joins)
			}
		})
	}
}

func TestOpaqueStatsSubsearchExposureRespectsProvenOutputsAndProjections(t *testing.T) {
	tests := []struct {
		name    string
		child   string
		wrapper string
		present []string
		absent  []string
	}{
		{name: "default output alias is exposed", child: `search index=other | tstats prestats=false count as x where index=other by host`, present: []string{"x", "host"}},
		{name: "rename proven output", child: `search index=other | tstats prestats=false count as x where index=other by host | rename x as y`, present: []string{"y", "host"}, absent: []string{"x"}},
		{name: "prestats alias remains unknown", child: `search index=other | tstats prestats=true count as x where index=other by host`, present: []string{"host"}, absent: []string{"x"}},
		{name: "pre-barrier projection cannot resurrect old fields", child: `search index=other | eval x=user | table x | tstats prestats=true count where index=other by host`, present: []string{"host"}, absent: []string{"x"}},
		{name: "post-barrier table intersects inventory", child: `search index=other | tstats prestats=false count as x where index=other by host | table host`, present: []string{"host"}, absent: []string{"x"}},
		{name: "post-barrier fields cannot claim unknown fields", child: `search index=other | tstats prestats=true count where index=other by host | fields x`, present: []string{}, absent: []string{"x"}},
		{name: "post-barrier fields retains known output", child: `search index=other | tstats prestats=false count as x where index=other by host | fields x`, present: []string{"x"}},
		{name: "post-barrier negative fields removes known output", child: `search index=other | tstats prestats=false count as x where index=other by host | fields - x`, present: []string{"host"}, absent: []string{"x"}},
		{name: "post-barrier fields plus is a positive projection", child: `search index=other | tstats count as x where index=other by host | fields + host`, present: []string{"host"}, absent: []string{"x"}},
		{name: "mstats false alias and BY field", child: `search index=other | mstats prestats=f count(_value) as x where metric_name=cpu by host`, wrapper: "join k", present: []string{"x", "host"}},
		{name: "later stats replaces prior output", child: `search index=other | tstats prestats=false count as x where index=other by host | stats count as z`, present: []string{"z"}, absent: []string{"x"}},
		{name: "later aggregation replaces prior output", child: `search index=other | tstats prestats=false count as x where index=other by host | stats sum(x) as z`, wrapper: "join k", present: []string{"z"}, absent: []string{"x"}},
		{name: "dedup keepevents invalidates field hints", child: `search index=other | tstats prestats=false count as x where index=other by host | dedup host keepevents=true`, present: []string{"host"}, absent: []string{"x"}},
		{name: "new input source invalidates prior fields", child: `search index=other | tstats prestats=false count as x where index=other by host | inputlookup demo.csv`, wrapper: "join k", present: []string{}, absent: []string{"x", "host"}},
		{name: "unmodeled stage invalidates prior fields", child: `search index=other | tstats prestats=false count as x where index=other by host | mystery banana`, wrapper: "join k", present: []string{}, absent: []string{"x"}},
		{name: "colliding rename invalidates prior fields", child: `search index=other | tstats count as x where index=other by host | rename x as host host as y`, present: []string{}, absent: []string{"x", "y"}},
		{name: "bare stats wildcard output is unknown", child: `search index=other | tstats count as x where index=other by host | stats avg`, wrapper: "join k", present: []string{}, absent: []string{"x", "avg", "host"}},
		{name: "bare stats alias is unknown", child: `search index=other | tstats count as x where index=other by host | stats avg as z`, wrapper: "join k", present: []string{}, absent: []string{"x", "z", "host"}},
		{name: "bare eventstats output invalidates hints", child: `search index=other | tstats count as x where index=other by host | eventstats avg`, wrapper: "join k", present: []string{}, absent: []string{"x", "avg", "host"}},
		{name: "bare streamstats output invalidates hints", child: `search index=other | tstats count as x where index=other by host | streamstats avg as z`, wrapper: "join k", present: []string{}, absent: []string{"x", "z", "host"}},
		{name: "quoted tstats BY field is decoded", child: `search index=other | tstats count where index=other by "a\\b"`, wrapper: "join k", present: []string{"a\\b"}},
		{name: "quoted mstats BY field is decoded", child: `search index=other | mstats count(_value) where metric_name=cpu by "a\\b"`, wrapper: "join k", present: []string{"a\\b"}},
		{name: "tstats keyword BY field is retained", child: `search index=other | tstats count as n where index=other by count`, wrapper: "join k", present: []string{"count", "n"}},
		{name: "tstats quoted keyword BY field is retained", child: `search index=other | tstats count as n where index=other by "latest"`, wrapper: "join k", present: []string{"latest", "n"}},
		{name: "mstats keyword BY field is retained", child: `search index=other | mstats count(_value) as n where metric_name=cpu by count`, wrapper: "join k", present: []string{"count", "n"}},
		{name: "mstats quoted keyword BY field is retained", child: `search index=other | mstats count(_value) as n where metric_name=cpu by "search"`, wrapper: "join k", present: []string{"search", "n"}},
		{name: "tstats escaped quote BY identity is decoded", child: `search index=other | tstats count where index=other by "\"quoted\""`, wrapper: "join k", present: []string{"\"quoted\""}},
		{name: "mstats escaped quote BY identity is decoded", child: `search index=other | mstats count(_value) where metric_name=cpu by "\"quoted\""`, wrapper: "join k", present: []string{"\"quoted\""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wrapper := tt.wrapper
			if wrapper == "" {
				wrapper = "join host"
			}
			result := ExtractConditions(`index=main | ` + wrapper + ` [` + tt.child + `]`)
			if len(result.Errors) != 0 {
				t.Fatalf("unexpected errors: %v", result.Errors)
			}
			if len(result.Joins) != 1 {
				t.Fatalf("join missing: %+v", result.Joins)
			}
			exposed := result.Joins[0].ExposedFields
			for _, field := range tt.present {
				if !containsString(exposed, field) {
					t.Errorf("exposed fields %v missing proven field %q", exposed, field)
				}
			}
			for _, field := range tt.absent {
				if containsString(exposed, field) {
					t.Errorf("exposed fields %v contain unproven field %q", exposed, field)
				}
			}
			encoded, err := json.Marshal(result)
			if err != nil {
				t.Fatalf("marshal result: %v", err)
			}
			var roundTrip ParseResult
			if err := json.Unmarshal(encoded, &roundTrip); err != nil {
				t.Fatalf("unmarshal result: %v", err)
			}
			if len(roundTrip.Joins) != 1 {
				t.Fatalf("JSON roundtrip lost join: %+v", roundTrip.Joins)
			}
			for _, field := range tt.present {
				if !containsString(roundTrip.Joins[0].ExposedFields, field) {
					t.Errorf("JSON roundtrip lost exposed field %q: %v", field, roundTrip.Joins[0].ExposedFields)
				}
			}
		})
	}
}

func TestGraphlessJSONDoesNotGuessComputedBindingAcrossOpaqueStats(t *testing.T) {
	legacy := &ParseResult{
		Conditions:     []Condition{},
		ComputedFields: map[string]string{"x": "user"},
		Commands:       []string{"eval", "tstats", "join"},
		Joins:          []JoinInfo{{Type: "inner", JoinFields: []string{"host"}, PipeStage: 2}},
	}
	encoded, err := json.Marshal(legacy)
	if err != nil {
		t.Fatalf("marshal legacy result: %v", err)
	}
	var roundTrip ParseResult
	if err := json.Unmarshal(encoded, &roundTrip); err != nil {
		t.Fatalf("unmarshal legacy result: %v", err)
	}
	if got := ClassifyFieldProvenance(&roundTrip, "x"); got != ProvenanceAmbiguous {
		t.Errorf("graphless JSON inferred %v across an opaque stats source, want ambiguous", got)
	}
	for _, commands := range [][]string{
		make([]string, maxJoinHelperItems+1),
		{strings.Repeat("t", maxJoinHelperText+1)},
	} {
		for i := range commands {
			if commands[i] == "" {
				commands[i] = "tstats"
			}
		}
		bounded := ParseResult{ComputedFields: map[string]string{"x": "user"}, Commands: commands, Joins: []JoinInfo{{Type: "inner", JoinFields: []string{"host"}}}}
		encoded, err := json.Marshal(bounded)
		if err != nil {
			t.Fatalf("marshal oversized reconstructed result: %v", err)
		}
		var decoded ParseResult
		if err := json.Unmarshal(encoded, &decoded); err != nil {
			t.Fatalf("unmarshal oversized reconstructed result: %v", err)
		}
		if got := ClassifyFieldProvenance(&decoded, "x"); got != ProvenanceAmbiguous {
			t.Errorf("oversized command inventory inferred %v, want ambiguous", got)
		}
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

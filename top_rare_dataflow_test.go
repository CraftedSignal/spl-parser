package spl

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func topRareStage(t *testing.T, query, command string) (*ParseResult, DataflowStage) {
	t.Helper()
	result := ExtractConditions(query)
	if len(result.Errors) != 0 {
		t.Fatalf("unexpected parse errors: %v", result.Errors)
	}
	if result.Dataflow == nil {
		t.Fatalf("missing dataflow: %+v", result)
	}
	for _, stage := range result.Dataflow.Stages {
		if stage.Command == command {
			return result, stage
		}
	}
	t.Fatalf("missing %s stage: %+v", command, result.Dataflow.Stages)
	return nil, DataflowStage{}
}

func bindingByField(t *testing.T, result *ParseResult, stage DataflowStage, field string) FieldBinding {
	t.Helper()
	for _, id := range stage.BindingIDs {
		for _, binding := range result.Dataflow.Bindings {
			if binding.ID == id && binding.Field == field {
				return binding
			}
		}
	}
	t.Fatalf("stage %s has no binding for %q: %+v", stage.ID, field, stage.BindingIDs)
	return FieldBinding{}
}

func TestTopDataflowPreservesMultiFieldTupleGroupsAndRenamedVisibleCount(t *testing.T) {
	query := `search index=main | top countfield=total percentfield=share showcount=t showperc=f uri,method by host,status | where uri="/home" AND method="GET" AND host="edge" AND status=200 AND total>2`
	result, stage := topRareStage(t, query, "top")
	if !result.Dataflow.Complete || stage.Effect != "aggregate" {
		t.Fatalf("top scope was not modeled completely: complete=%v stage=%+v diagnostics=%+v", result.Dataflow.Complete, stage, result.Dataflow.Diagnostics)
	}
	for field, kind := range map[string]string{"uri": "group", "method": "group", "host": "group", "status": "group", "total": "aggregate"} {
		binding := bindingByField(t, result, stage, field)
		if binding.Kind != kind || binding.InputScopeID != stage.Inputs[0].ScopeID {
			t.Errorf("%s binding = %+v, want kind %q from stage input", field, binding, kind)
		}
	}
	var outputOrder []string
	for _, id := range stage.BindingIDs {
		for _, binding := range result.Dataflow.Bindings {
			if binding.ID == id {
				outputOrder = append(outputOrder, binding.Field)
			}
		}
	}
	if got, want := strings.Join(outputOrder, ","), "host,status,uri,method,total"; got != want {
		t.Fatalf("top output binding order = %q, want %q", got, want)
	}
	if _, exists := func() (FieldBinding, bool) {
		for _, binding := range result.Dataflow.Bindings {
			if binding.StageID == stage.ID && binding.Field == "share" {
				return binding, true
			}
		}
		return FieldBinding{}, false
	}(); exists {
		t.Fatal("showperc=false published a percent output")
	}
	for _, condition := range result.Conditions {
		if condition.StageID == stage.ID {
			continue
		}
		if condition.Field == "uri" || condition.Field == "method" || condition.Field == "host" || condition.Field == "status" || condition.Field == "total" {
			if condition.FieldBinding == nil || condition.FieldBinding.Kind != "binding" {
				t.Errorf("downstream %s reference was not resolved to the top output: %+v", condition.Field, condition.FieldBinding)
			}
		}
	}
}

func TestRareDataflowUsesDocumentedVisibleOutputAliases(t *testing.T) {
	query := `search index=main | rare countfield=events percentfield=share showcount=f showperc=t uri by host | where host="edge" AND share>4`
	result, stage := topRareStage(t, query, "rare")
	if !result.Dataflow.Complete || stage.Effect != "aggregate" {
		t.Fatalf("rare scope was not modeled completely: complete=%v stage=%+v", result.Dataflow.Complete, stage)
	}
	for field, kind := range map[string]string{"uri": "group", "host": "group", "share": "aggregate"} {
		if binding := bindingByField(t, result, stage, field); binding.Kind != kind {
			t.Errorf("%s binding = %+v, want kind %q", field, binding, kind)
		}
	}
	for _, binding := range result.Dataflow.Bindings {
		if binding.StageID == stage.ID && binding.Field == "events" {
			t.Fatal("showcount=false published countfield output")
		}
	}
}

func TestTopUseotherKeepsSyntheticOutputOpaque(t *testing.T) {
	result, stage := topRareStage(t, `search index=main | top useother=true otherstr="rest" countfield=total showperc=f uri by host | where uri="rest" AND host="edge" AND total>0`, "top")
	if result.Dataflow.Complete || stage.Effect != "opaque" {
		t.Fatalf("top useother must remain opaque while source-or-OTHER values are unrepresentable: complete=%v stage=%+v", result.Dataflow.Complete, stage)
	}
	if len(result.Aggregations) != 1 || result.Aggregations[0].Column != "total" {
		t.Fatalf("opaque stage lost renamed count metadata: %+v", result.Aggregations)
	}
	for _, condition := range result.Conditions {
		if condition.Field == "uri" || condition.Field == "host" || condition.Field == "total" {
			if condition.FieldBinding == nil || condition.FieldBinding.Kind != "unknown" {
				t.Errorf("downstream %s reference crossed opaque useother output: %+v", condition.Field, condition.FieldBinding)
			}
		}
	}
}

func TestTopRareAmbiguousOutputShapesStayOpaque(t *testing.T) {
	for _, query := range []string{
		`search index=main | top uri* by host | where uri="x"`,
		`search index=main | top uri by host,host | where host="x"`,
		`search index=main | top uri by host countfield=host | where host="x"`,
		`search index=main | top countfield=total percentfield=total uri | where total>0`,
		`search index=main | rare useother=true uri | where uri="x"`,
	} {
		result := ExtractConditions(query)
		if len(result.Errors) != 0 || result.Dataflow == nil {
			t.Fatalf("%q extraction failed: errors=%v flow=%+v", query, result.Errors, result.Dataflow)
		}
		var stage *DataflowStage
		for i := range result.Dataflow.Stages {
			if result.Dataflow.Stages[i].Command == "top" || result.Dataflow.Stages[i].Command == "rare" {
				stage = &result.Dataflow.Stages[i]
				break
			}
		}
		if stage == nil || stage.Effect != "opaque" {
			t.Errorf("ambiguous shape %q was assigned a finite output: %+v", query, stage)
		}
	}
}

func TestTopRareProvenAbsentSelectorsStayOpaque(t *testing.T) {
	for _, query := range []string{
		`search index=main | table uri | top missing | where missing="x"`,
		`search index=main | table uri | top uri by missing | where missing="x"`,
		`search index=main | stats count by host | rare missing | where missing="x"`,
	} {
		result := ExtractConditions(query)
		if len(result.Errors) != 0 {
			t.Fatalf("%q: unexpected parse errors: %v", query, result.Errors)
		}
		if result.Dataflow == nil {
			t.Fatalf("%q: missing dataflow", query)
		}
		if result.Dataflow.Complete {
			t.Errorf("%q: expected incomplete dataflow for a proven absent selector", query)
		}
		for _, stage := range result.Dataflow.Stages {
			if stage.Command == "top" || stage.Command == "rare" {
				if stage.Effect != "opaque" {
					t.Errorf("%q: stage effect = %q, want opaque", query, stage.Effect)
				}
			}
		}
		for _, condition := range result.Conditions {
			if condition.StageID != "" && (condition.Field == "missing") {
				if condition.FieldBinding == nil || condition.FieldBinding.Kind != "unknown" {
					t.Errorf("%q: downstream absent-name reference crossed opaque stage: %+v", query, condition.FieldBinding)
				}
			}
		}
	}
}

func TestTopRareRepeatedOptionsPreserveMetadataButKeepDataflowOpaque(t *testing.T) {
	for _, tc := range []struct {
		command string
		query   string
		want    []string
	}{
		{
			command: "top",
			query:   `search index=main | top countfield=old countfield=new percentfield=oldshare percentfield=share showcount=true showcount=false showcount=true showperc=true showperc=false uri by host`,
			want:    []string{"new"},
		},
		{
			command: "rare",
			query:   `search index=main | rare countfield=old countfield=new showcount=true showcount=false uri by host`,
			want:    []string{"percent"},
		},
	} {
		result, stage := topRareStage(t, tc.query, tc.command)
		if result.Dataflow.Complete || stage.Effect != "opaque" {
			t.Fatalf("%s repeated options were assigned a proven output shape: %+v", tc.command, result.Dataflow)
		}
		var got []string
		for _, aggregation := range result.Aggregations {
			if aggregation.Command == tc.command {
				got = append(got, aggregation.Column)
			}
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s aggregation metadata = %v, want existing listener result %v", tc.command, got, tc.want)
		}
	}

	for _, tc := range []struct {
		query      string
		wantEffect string
	}{
		{`search index=main | top useother=true useother=false uri`, "opaque"},
		{`search index=main | top useother=false useother=true uri`, "opaque"},
	} {
		result, stage := topRareStage(t, tc.query, "top")
		if stage.Effect != tc.wantEffect {
			t.Errorf("top useother override for %q: effect=%s want=%s complete=%v", tc.query, stage.Effect, tc.wantEffect, result.Dataflow.Complete)
		}
	}
}

func TestTopRareDataflowKeepsPipelineAndSubsearchStagesScoped(t *testing.T) {
	query := `search index=main | top countfield=first uri | top countfield=last host | where last>0 | join [ search index=other | rare countfield=small host by user | where small>0 ]`
	result := ExtractConditions(query)
	if len(result.Errors) != 0 || result.Dataflow == nil {
		t.Fatalf("query extraction: errors=%v flow=%+v", result.Errors, result.Dataflow)
	}
	var topStages []DataflowStage
	for _, stage := range result.Dataflow.Stages {
		if stage.Command == "top" {
			topStages = append(topStages, stage)
		}
	}
	if len(topStages) != 2 || topStages[1].Inputs[0].ScopeID != topStages[0].OutputScopeID {
		t.Fatalf("sequential top scopes lost their stage inputs: %+v", topStages)
	}
	if len(result.Joins) != 1 || result.Joins[0].Subsearch == nil || result.Joins[0].Subsearch.Dataflow == nil {
		t.Fatalf("join subsearch dataflow missing: %+v", result.Joins)
	}
	child := result.Joins[0].Subsearch
	if !child.Dataflow.Complete || len(child.Dataflow.Stages) < 2 || child.Dataflow.Stages[1].Command != "rare" || child.Dataflow.Stages[1].Effect != "aggregate" {
		t.Fatalf("rare stage was not modeled inside its own subsearch scope: %+v", child.Dataflow)
	}
	if child.Dataflow.Stages[1].Inputs[0].ScopeID == topStages[1].OutputScopeID {
		t.Fatal("subsearch rare stage inherited the outer pipeline scope")
	}
}

func TestTopRareDataflowUsesSharedBudgetAndCancellation(t *testing.T) {
	query := `search index=main | top countfield=total uri by host,status | where total>2`
	baselineBudget, cancel := newParseBudget(context.Background(), defaultParseLimits())
	baseline := extractConditionsInternal(query, baselineBudget)
	usedWork, usedOutput := baselineBudget.work, baselineBudget.output
	cancel()
	if len(baseline.Errors) != 0 || baseline.Dataflow == nil || !baseline.Dataflow.Complete {
		t.Fatalf("baseline top parse: %+v", baseline)
	}
	for _, tc := range []struct {
		name string
		set  func(*parseLimits)
	}{
		{"work", func(limits *parseLimits) { limits.maxWork = usedWork - 1 }},
		{"output", func(limits *parseLimits) { limits.maxOutputItems = usedOutput - 1 }},
	} {
		limits := defaultParseLimits()
		tc.set(&limits)
		for api, errors := range map[string][]string{
			"extract": extractConditionsContext(context.Background(), query, limits).Errors,
			"analyze": analyzeQueryContext(context.Background(), query, limits).Errors,
		} {
			if len(errors) != 1 || !strings.Contains(errors[0], "parser limit exceeded: "+tc.name) {
				t.Fatalf("%s %s-budget errors: %q", api, tc.name, errors)
			}
		}
	}
	ctx, stop := context.WithCancel(context.Background())
	stop()
	for api, errors := range map[string][]string{
		"extract": ExtractConditionsContext(ctx, query).Errors,
		"analyze": AnalyzeQueryContext(ctx, query).Errors,
	} {
		if len(errors) != 1 || !strings.Contains(errors[0], "context canceled") {
			t.Fatalf("%s cancellation errors: %q", api, errors)
		}
	}
}

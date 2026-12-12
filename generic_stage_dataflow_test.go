package spl

import (
	"strings"
	"testing"
)

func TestUnmodeledSearchFallbackStagesHaveOpaqueDataflow(t *testing.T) {
	for _, tc := range []struct{ body, command, field string }{
		{`map search="search index=other user=$user$"`, "map", "result"},
		{`iplocation prefix=geo_ src_ip`, "iplocation", "geo_City"},
		{`appendcols [search index=other]`, "appendcols", "result"},
		{`mystery option=value`, "mystery", "result"},
		{"IPLOCATION ``` comment ``` src_ip", "iplocation", "City"},
	} {
		query := `index=main | ` + tc.body + ` | where ` + tc.field + `="Paris"`
		parsed, semantic := ExtractConditions(query), AnalyzeQuery(query)
		for name, flow := range map[string]*QueryDataflow{"extract": parsed.Dataflow, "analyze": semantic.Dataflow} {
			if flow == nil || flow.Complete || len(flow.Stages) != 3 {
				t.Fatalf("%s %s: incorrect flow %#v", name, query, flow)
			}
			stage := flow.Stages[1]
			if stage.Command != tc.command || stage.Effect != "opaque" || strings.TrimSpace(stage.Source) != tc.body {
				t.Errorf("%s %s: stage %#v", name, query, stage)
			}
		}
		if len(parsed.Errors) != 0 || len(semantic.Errors) != 0 {
			t.Fatalf("parse errors: %v %v", parsed.Errors, semantic.Errors)
		}
		for api, conditions := range map[string][]Condition{"extract": parsed.Conditions, "analyze": semantic.Conditions} {
			for _, c := range conditions {
				if c.PipeStage == 1 {
					t.Errorf("%s command body promoted to predicate: %#v", api, c)
				}
			}
			last := conditions[len(conditions)-1]
			if last.Field != tc.field || last.FieldBinding == nil || last.FieldBinding.Kind != "unknown" {
				t.Errorf("%s downstream binding %#v", api, last)
			}
		}
	}
}

func TestUnmodeledFallbackPreservesRealSearchScopes(t *testing.T) {
	for _, query := range []string{
		`map search=foo`,
		`iplocation clientip`,
		`makeresults format=csv data="name\nAlice"`,
		`index=main | search makeresults format=csv data="name\nAlice"`,
		`index=main | search iplocation clientip`,
		`index=main | iplocation OR host=foo`,
		`index=main | iplocation*`,
		`index=main | appendcols=foo`,
		"index=main | search \"`macro`\"",
		"index=main | search x=1 ``` `macro` ```",
		`index=main | search map search=foo`,
		`index=main | map=foo | where map="foo"`,
		`index=main | map IN (foo,bar) | where map="foo"`,
		`index=main | "map" | where map="foo"`,
		`index=main | NOT map=foo | where map="foo"`,
	} {
		r := ExtractConditions(query)
		if len(r.Errors) != 0 || r.Dataflow == nil || !r.Dataflow.Complete {
			t.Errorf("real search lost complete dataflow %s: errors=%v flow=%#v", query, r.Errors, r.Dataflow)
		}
	}
}

func TestNestedUnmodeledFallbackUsesLocalQueryScope(t *testing.T) {
	query := `index=main | append [search index=other | iplocation src_ip | where City="Paris"] | where City="Paris"`
	r := ExtractConditions(query)
	if len(r.Errors) != 0 || len(r.Joins) != 1 || r.Joins[0].Subsearch == nil {
		t.Fatalf("nested parse: %#v", r)
	}
	child := r.Joins[0].Subsearch
	if child.Dataflow.Complete || child.Dataflow.Stages[1].Command != "iplocation" || child.Dataflow.Stages[1].Effect != "opaque" {
		t.Errorf("nested stage: %#v", child.Dataflow)
	}
	last := child.Conditions[len(child.Conditions)-1]
	if last.FieldBinding == nil || last.FieldBinding.Kind != "unknown" {
		t.Errorf("nested binding: %#v", last)
	}
}

func TestMakeresultsGeneratedFieldsRetainUnverifiedNamespace(t *testing.T) {
	query := `| makeresults format=csv data="name
Alice" | where name="Alice"`
	check := func(api string, flow *QueryDataflow, conditions []Condition, errors []string) {
		t.Helper()
		if len(errors) != 0 || flow == nil || flow.Complete || flow.Stages[0].Command != "makeresults" || flow.Stages[0].Effect != "opaque" {
			t.Errorf("%s generated scope not opaque: errors=%v flow=%#v", api, errors, flow)
		}
		last := conditions[len(conditions)-1]
		if last.FieldBinding == nil || last.FieldBinding.Kind != "binding" {
			t.Errorf("%s generated field misbound: %#v", api, last)
		}
	}
	parsed, semantic := ExtractConditions(query), AnalyzeQuery(query)
	check("extract", parsed.Dataflow, parsed.Conditions, parsed.Errors)
	check("analyze", semantic.Dataflow, semantic.Conditions, semantic.Errors)
}

func TestUnresolvedSearchMacrosHaveOpaqueDataflow(t *testing.T) {
	for _, query := range []string{
		"index=main | `pipeline_macro` | where score=1",
		"| `generator_macro` | where score=1",
		"`initial_macro` | where score=1",
		"index=main | filldown `fields_macro` | where score=1",
		"index=main | reverse `options_macro` | where score=1",
		"index=main | regex `predicate_macro` | where score=1",
		"index=main | eval score=1 | search `filter_macro` | where score=1",
		"index=main | search score=1 `filter_macro` | where score=1",
	} {
		parsed, semantic := ExtractConditions(query), AnalyzeQuery(query)
		check := func(api string, flow *QueryDataflow, conditions []Condition, errors []string) {
			t.Helper()
			if flow == nil || flow.Complete {
				t.Fatalf("%s %s: false complete flow %#v", api, query, flow)
			}
			macroStage := flow.Stages[len(flow.Stages)-2]
			if macroStage.Command != "search" || macroStage.Effect != "opaque" {
				t.Errorf("%s macro scope %#v", api, macroStage)
			}
			if len(errors) != 0 {
				t.Errorf("%s parse errors: %v", api, errors)
			}
			last := conditions[len(conditions)-1]
			if last.Field != "score" || last.FieldBinding == nil || last.FieldBinding.Kind != "unknown" {
				t.Errorf("%s downstream macro binding: %#v", api, last)
			}
		}
		check("extract", parsed.Dataflow, parsed.Conditions, parsed.Errors)
		check("analyze", semantic.Dataflow, semantic.Conditions, semantic.Errors)
	}
}

func TestSearchMacroOpacityBelongsToNestedQuery(t *testing.T) {
	r := ExtractConditions("index=main [search `child_macro`] | where score=1")
	if len(r.Errors) != 0 || len(r.Subsearches) != 1 || r.Subsearches[0].Dataflow.Complete {
		t.Fatalf("nested macro not opaque: %#v", r)
	}
	if len(r.Dataflow.Stages) != 2 || r.Dataflow.Stages[0].Command != "search" || len(r.Dataflow.Stages[0].Inputs) != 2 || r.Dataflow.Stages[0].Inputs[1].QueryPath != "subsearches/0" {
		t.Errorf("child macro lost query ownership: %#v", r.Dataflow)
	}
}

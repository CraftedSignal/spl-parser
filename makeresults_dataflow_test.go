package spl

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

func TestMakeresultsDefaultSourceOwnership(t *testing.T) {
	r := ExtractConditions(`| makeresults | where _time=1`)
	if len(r.Errors) != 0 || r.Dataflow == nil || !r.Dataflow.Complete {
		t.Fatalf("generated source unavailable: errors=%v flow=%+v", r.Errors, r.Dataflow)
	}
	s := r.Dataflow.Stages[0]
	if s.Command != "makeresults" || len(s.Inputs) != 0 || len(s.BindingIDs) != 1 {
		t.Fatalf("incorrect zero-input source: %+v", s)
	}
	b := r.Dataflow.Bindings[0]
	if b.Field != "_time" || b.Kind != "generated" || b.InputScopeID != "" || b.StageID != s.ID {
		t.Fatalf("incorrect source binding: %+v", b)
	}
	for _, scope := range r.Dataflow.Scopes {
		if scope.ID == s.OutputScopeID && (scope.Mode != "closed" || scope.ParentID != "") {
			t.Fatalf("incorrect source scope: %+v", scope)
		}
	}
	if len(r.Conditions) != 1 || r.Conditions[0].FieldBinding == nil || r.Conditions[0].FieldBinding.BindingID != b.ID {
		t.Fatalf("generated reference not owned: %+v", r.Conditions)
	}
}

func TestMakeresultsDocumentedModes(t *testing.T) {
	for _, tc := range []struct {
		query    string
		fields   []string
		complete bool
	}{
		{`| makeresults annotate=true`, []string{"_raw", "_time", "host", "source", "sourcetype", "splunk_server", "splunk_server_group"}, true},
		{`| makeresults count=7 annotate=false splunk_server=local splunk_server_group=a splunk_server_group=b`, []string{"_time"}, true},
		{`| makeresults format=csv data="name,age\nAlice,7\nBob,8"`, []string{"name", "age"}, false},
		{`| makeresults annotate=true count=99 format=json data="[{\"name\":null},{\"other key\":{\"nested\":1},\"_time\":0}]"`, []string{"name", "other key", "_time"}, false},
		{`| makeresults format=json data="[]"`, nil, false},
	} {
		t.Run(tc.query, func(t *testing.T) {
			for api, view := range statsAliasViews(t, tc.query) {
				if len(view.Errors) != 0 || view.Dataflow == nil || view.Dataflow.Complete != tc.complete {
					t.Fatalf("%s incorrect mode: errors=%v flow=%+v", api, view.Errors, view.Dataflow)
				}
				stage := view.Dataflow.Stages[0]
				if len(stage.Inputs) != 0 {
					t.Fatalf("%s inherited input: %+v", api, stage)
				}
				var fields []string
				for _, binding := range view.Dataflow.Bindings {
					if binding.StageID == stage.ID {
						fields = append(fields, binding.Field)
						if binding.InputScopeID != "" || binding.Kind != "generated" {
							t.Fatalf("%s invalid producer: %+v", api, binding)
						}
					}
				}
				if !reflect.DeepEqual(fields, tc.fields) {
					t.Fatalf("%s fields=%q want %q", api, fields, tc.fields)
				}
			}
		})
	}
}

func TestMakeresultsChildRoleAndSearchLookalikes(t *testing.T) {
	for _, query := range []string{`makeresults format=csv data="name\nAlice"`, `search makeresults format=csv data="name\nAlice"`, `| search makeresults=foo`, `| makeresults=foo`, `index=x | search makeresults format=csv data="name\nAlice"`} {
		r := ExtractConditions(query)
		if len(r.Errors) != 0 || r.Dataflow == nil {
			t.Fatalf("search rejected %s: %v", query, r.Errors)
		}
		for _, stage := range r.Dataflow.Stages {
			if stage.Command == "makeresults" {
				t.Fatalf("search became generator: %s", query)
			}
		}
	}
	for _, query := range []string{`index=x [makeresults | where _time=1]`, `index=x | append [makeresults | where _time=1]`, `index=x | join [_maker=foo | append [makeresults | where _time=1]]`} {
		r := ExtractConditions(query)
		if len(r.Errors) != 0 {
			t.Fatalf("child rejected %s: %v", query, r.Errors)
		}
		var walk func(*ParseResult)
		found := false
		walk = func(child *ParseResult) {
			if child == nil {
				return
			}
			if child.Dataflow != nil && child.Dataflow.Stages[0].Command == "makeresults" {
				found = true
				stage := child.Dataflow.Stages[0]
				if len(stage.Inputs) != 0 || len(child.Conditions) != 1 || child.Conditions[0].Field != "_time" || child.Conditions[0].FieldBinding == nil || child.Conditions[0].FieldBinding.Kind != "binding" {
					t.Fatalf("child role lost: %+v", child)
				}
			}
			for _, sub := range child.Subsearches {
				walk(sub)
			}
			for _, join := range child.Joins {
				walk(join.Subsearch)
			}
		}
		walk(r)
		if !found {
			t.Fatalf("no generated child: %s", query)
		}
	}
}

func TestMakeresultsNativeSyntaxAndRecovery(t *testing.T) {
	for _, query := range []string{
		`| makeresults format=json`, `| makeresults data="[]"`,
		`| makeresults format=xml data="x"`, `| makeresults format=json data="[{}] false"`,
		`| makeresults format=json data="[1]"`, `| makeresults format=json data="[{\"a\":]"`,
		`| makeresults format=csv data="a\n\"unterminated"`,
		`| makeresults annotate=maybe`, `| makeresults count=garbage`,
		`index=x | makeresults | where x=1`,
		`index=x [makeresults format=json]`, `index=x | append [makeresults data="x"]`,
	} {
		t.Run(query, func(t *testing.T) {
			listener := &errorListener{}
			parser := NewSPLParser(antlr.NewCommonTokenStream(NewSPLLexer(antlr.NewInputStream(query)), antlr.TokenDefaultChannel))
			parser.RemoveErrorListeners()
			parser.AddErrorListener(listener)
			parser.Root()
			if len(listener.errors) == 0 {
				t.Fatalf("native parser accepted invalid source")
			}
			assertClassifierSyntaxFailure(t, query)
			for api, view := range statsAliasViews(t, query) {
				if len(view.Errors) == 0 || !view.ExpressionIncomplete || len(view.Expression) != 0 || view.Dataflow != nil {
					t.Fatalf("%s authoritative error lost: %+v", api, view)
				}
			}
		})
	}
	// An ordinary recoverable predicate syntax error remains recoverable.
	r := ExtractConditions(`index=x | where user!="a"`)
	if len(r.Errors) != 0 {
		t.Fatalf("ordinary search changed: %v", r.Errors)
	}
}

func TestMakeresultsBindingChainsAndMissingFields(t *testing.T) {
	for _, tc := range []struct{ query, field, kind string }{
		{`| makeresults | where missing=1`, "missing", "absent"},
		{`| makeresults format=json data="[{\"name\":null}]" | where missing=1`, "missing", "unknown"},
		{`| makeresults format=csv data="name\nAlice" | rename name AS user | table user | where user="Alice"`, "user", "binding"},
		{`| makeresults | eval value=_time | rename value AS when | fields - _time | where when=1`, "when", "binding"},
		{`| makeresults | rename missing AS user | where user=1`, "user", "absent"},
		{`| makeresults format=json data="[{\"_raw\":null,\"_time\":0,\"a.b\":[1],\"with space\":{}}]" | where 'with space'=1`, "with space", "binding"},
	} {
		for api, view := range statsAliasViews(t, tc.query) {
			if len(view.Errors) != 0 || view.Dataflow == nil || len(view.Conditions) == 0 {
				t.Fatalf("%s %s: %v", api, tc.query, view.Errors)
			}
			last := view.Conditions[len(view.Conditions)-1]
			if last.Field != tc.field || last.FieldBinding == nil || last.FieldBinding.Kind != tc.kind {
				t.Fatalf("%s %s: reference=%+v want %s", api, tc.query, last, tc.kind)
			}
		}
	}
}

func TestMakeresultsUnverifiedSchemaAndPayloadOverrides(t *testing.T) {
	for _, tc := range []struct {
		query  string
		fields []string
	}{
		{`| makeresults format=csv data="name, age,name,,unique\nA,7,B,,Z"`, []string{"age", "unique"}},
		{`| makeresults format=json data="[{\"a\":null},{\"b\":false,\"a\":{}},{\"a\":1,\"a\":2}]"`, []string{"a", "b"}},
		{`| makeresults format=json data="[{\"\":1,\"a\":2}]"`, []string{"a"}},
		{`| makeresults annotate=maybe count=bad format=json data="[{\"a\":1}]"`, []string{"a"}},
		{`| makeresults format=csv data="a\n1" annotate=true`, []string{"a"}},
		{`| makeresults format=csv data="a\n1" format=json`, nil},
		{`| makeresults unknown=1`, nil},
	} {
		for api, view := range statsAliasViews(t, tc.query) {
			if len(view.Errors) != 0 || view.Dataflow == nil || view.Dataflow.Complete || len(view.Dataflow.Diagnostics) == 0 {
				t.Fatalf("%s unsupported schema was certified: %+v", api, view)
			}
			var fields []string
			for _, binding := range view.Dataflow.Bindings {
				fields = append(fields, binding.Field)
			}
			if !reflect.DeepEqual(fields, tc.fields) {
				t.Fatalf("%s fields=%q want %q (%s)", api, fields, tc.fields, tc.query)
			}
		}
	}
}

func TestMakeresultsCancellationAndPayloadBudgets(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	query := `| makeresults format=json data="[{\"a\":1}]" | where a=1`
	for api, view := range map[string]any{"extract": ExtractConditionsContext(ctx, query), "analyze": AnalyzeQueryContext(ctx, query)} {
		encoded, _ := json.Marshal(view)
		var result statsAliasView
		if err := json.Unmarshal(encoded, &result); err != nil {
			t.Fatal(err)
		}
		if len(result.Errors) == 0 || len(result.Conditions) != 0 || result.Dataflow != nil {
			t.Fatalf("%s canceled source leaked: %+v", api, result)
		}
	}
	for _, kind := range []string{"work", "output", "nesting"} {
		limits := defaultParseLimits()
		q := query
		switch kind {
		case "work":
			limits.maxWork = 100
		case "output":
			limits.maxOutputItems = 2
		case "nesting":
			limits.maxNestingDepth = 3
			q = `| makeresults format=json data="[{\"a\":[[[[1]]]]}]"`
		}
		result := extractConditionsContext(context.Background(), q, limits)
		if len(result.Errors) == 0 || len(result.Conditions) != 0 || result.Dataflow != nil || !strings.Contains(strings.Join(result.Errors, " "), "limit exceeded") {
			t.Fatalf("%s budget leaked: %+v", kind, result)
		}
	}
}

func TestMakeresultsNativeAnalysisCacheAndSource(t *testing.T) {
	query := `| makeresults format=json data="[{\"a\":null}]" | where a=1`
	budget, cancel := newParseBudget(context.Background(), defaultParseLimits())
	defer cancel()
	stream := &budgetTokenStream{CommonTokenStream: preflight(query, budget, true, nil), budget: budget}
	parser := NewSPLParser(stream)
	parser.RemoveErrorListeners()
	tree := parser.Root().Query()
	first := tree.AllPipelineStage()[0]
	analysis := cachedMakeresults(first)
	if analysis == nil || len(stream.makeresults) != 1 || !reflect.DeepEqual(analysis.fields, []string{"a"}) {
		t.Fatalf("missing single native analysis: %+v", stream.makeresults)
	}
	used := budget.work
	for range 100 {
		if cachedMakeresults(first) != analysis {
			t.Fatal("cache identity changed")
		}
	}
	if budget.work != used {
		t.Fatal("cache reads repeated analysis work")
	}
	// The public source map preserves authored spelling/comments while parsing
	// the normalized command exactly once in this native parse.
	source := ` MaKeReSuLtS ` + "``` note ```" + ` format = csv data = "name\nAlice" `
	r := ExtractConditions("|" + source + `| where name="Alice"`)
	if len(r.Errors) != 0 || r.Dataflow == nil || r.Dataflow.Stages[0].Source != source || r.Conditions[0].FieldBinding == nil || r.Conditions[0].FieldBinding.Kind != "binding" {
		t.Fatalf("authored source lost: %+v", r)
	}
	for _, api := range []func(string) []PipelineStageInfo{ClassifyPipelineStages, func(q string) []PipelineStageInfo {
		got, err := ClassifyPipelineStagesContext(context.Background(), q)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}} {
		got := api(query)
		if len(got) != 2 || got[0].CommandType != "generic" || got[1].CommandType != "where" {
			t.Fatalf("classification changed: %+v", got)
		}
	}
}

func TestMakeresultsChildOwnershipAcrossPublicViews(t *testing.T) {
	for _, query := range []string{`index=x [makeresults format=json data="[{\"a\":null}]" | where a=1]`, `index=x | append [makeresults | where _time=1]`, `index=x | join [| makeresults annotate=true | where host="a"]`} {
		for api, view := range statsAliasViews(t, query) {
			if len(view.Errors) != 0 {
				t.Fatalf("%s child parse: %v", api, view.Errors)
			}
			children := view.Subsearches
			for _, join := range view.Joins {
				children = append(children, join.Subquery)
			}
			found := false
			for _, child := range children {
				if child == nil || child.Dataflow == nil {
					continue
				}
				if child.Dataflow.Stages[0].Command != "makeresults" {
					continue
				}
				found = true
				if len(child.Dataflow.Stages[0].Inputs) != 0 || len(child.Conditions) != 1 || child.Conditions[0].FieldBinding == nil || child.Conditions[0].FieldBinding.Kind != "binding" {
					t.Fatalf("%s lost child ownership: %+v", api, child)
				}
			}
			if !found {
				t.Fatalf("%s no source child in %s", api, query)
			}
		}
	}
}

func TestMakeresultsExactNamesAndUnverifiedCSVDialects(t *testing.T) {
	for _, tc := range []struct {
		payload string
		fields  []string
	}{
		{`[{"\ud800":1,"safe":2}]`, []string{"safe"}},
		{`[{"\udc00":1,"safe":2}]`, []string{"safe"}},
		{`[{"\ud800\u0041":1,"safe":2}]`, []string{"safe"}},
		{`[{"\ud83d\ude00":1,"�":2}]`, []string{"😀", "�"}},
		{`[{"slash\/name":1,"quote\"name":2,"back\\name":3}]`, []string{"slash/name", "quote\"name", "back\\name"}},
	} {
		query := `| makeresults format=json data=` + strconv.Quote(tc.payload)
		for api, view := range statsAliasViews(t, query) {
			if len(view.Errors) != 0 || view.Dataflow == nil {
				t.Fatalf("%s valid JSON shape rejected: %v", api, view.Errors)
			}
			var fields []string
			for _, binding := range view.Dataflow.Bindings {
				fields = append(fields, binding.Field)
			}
			if !reflect.DeepEqual(fields, tc.fields) {
				t.Fatalf("%s name identity=%q want %q", api, fields, tc.fields)
			}
		}
	}
	for _, tc := range []struct {
		payload string
		fields  []string
	}{
		{"name, age\nAlice,7", []string{"name", "age"}},
		{"name,  age\nAlice,7", []string{"name"}},
		{"name,age \nAlice,7", []string{"name"}},
		{"name,\tage\nAlice,7", []string{"name"}},
		{"name,\"display, name\"\nAlice,7", nil},
	} {
		r := ExtractConditions(`| makeresults format=csv data=` + strconv.Quote(tc.payload))
		if len(r.Errors) != 0 || r.Dataflow == nil || r.Dataflow.Complete {
			t.Fatalf("unverified dialect lost: %+v", r)
		}
		var fields []string
		for _, binding := range r.Dataflow.Bindings {
			fields = append(fields, binding.Field)
		}
		if !reflect.DeepEqual(fields, tc.fields) {
			t.Fatalf("CSV fields=%q want %q", fields, tc.fields)
		}
	}
	r := ExtractConditions("| makeresults `options_macro` | where field=1")
	if len(r.Errors) != 0 || r.Dataflow == nil || r.Dataflow.Complete || len(r.Dataflow.Bindings) != 0 {
		t.Fatalf("unresolved source macro certified/rejected: %+v", r)
	}
}

func TestMakeresultsChildRecoveryNeverPromotesOptions(t *testing.T) {
	for _, source := range []string{`makeresults`, `makeresults annotate=true`, `makeresults format=json data="[{\"name\":null}]"`, `makeresults format=csv data="name\nAlice"`} {
		for _, placement := range []string{`index=x [%s]`, `index=x | append [%s]`, `index=x | join [%s]`} {
			for _, suffix := range []string{"", ` | where _time=1`} {
				query := fmt.Sprintf(placement, source+suffix)
				t.Run(query, func(t *testing.T) {
					for api, view := range statsAliasViews(t, query) {
						if len(view.Errors) != 0 {
							t.Fatalf("%s child parse: %v", api, view.Errors)
						}
						children := view.Subsearches
						for _, join := range view.Joins {
							children = append(children, join.Subquery)
						}
						found := false
						for _, child := range children {
							if child == nil || child.Dataflow == nil || child.Dataflow.Stages[0].Command != "makeresults" {
								continue
							}
							found = true
							want := 0
							if suffix != "" {
								want = 1
							}
							if len(child.Conditions) != want {
								t.Fatalf("%s command options became predicates: %+v", api, child.Conditions)
							}
							if want == 1 && (child.Conditions[0].PipeStage != 1 || child.Conditions[0].Field != "_time") {
								t.Fatalf("%s downstream condition lost: %+v", api, child.Conditions)
							}
						}
						if !found {
							t.Fatalf("%s missing generator child", api)
						}
					}
				})
			}
		}
	}
}

func TestMakeresultsCSVHeaderAuthorityUsesConsumedRecord(t *testing.T) {
	for _, prefix := range []string{"", "\n", "\n\n", "\r\n", "\r\n\r\n"} {
		for _, tc := range []struct {
			header string
			fields []string
		}{
			{"name\n", []string{"name"}},
			{"name\r\n", []string{"name"}},
			{"\"name\"\n", nil},
			{"\"na\nme\"\n", nil},
			{"\"na\r\nme\"\r\n", nil},
		} {
			query := `| makeresults format=csv data=` + strconv.Quote(prefix+tc.header+"1") + ` | where name=1`
			t.Run(query, func(t *testing.T) {
				for api, view := range statsAliasViews(t, query) {
					if len(view.Errors) != 0 || view.Dataflow == nil || view.Dataflow.Complete {
						t.Fatalf("%s unverified header lost: %+v", api, view)
					}
					var fields []string
					for _, binding := range view.Dataflow.Bindings {
						fields = append(fields, binding.Field)
					}
					expected := tc.fields
					// encoding/csv skips leading physical lines. That behavior does not
					// establish the vendor's declared first-line header schema.
					if prefix != "" {
						expected = nil
					}
					if !reflect.DeepEqual(fields, expected) {
						t.Fatalf("%s unverified header acquired authority: fields=%q want %q", api, fields, expected)
					}
					wantKind := "unknown"
					if len(expected) > 0 {
						wantKind = "binding"
					}
					if len(view.Conditions) != 1 || view.Conditions[0].FieldBinding == nil || view.Conditions[0].FieldBinding.Kind != wantKind {
						t.Fatalf("%s header field reference=%+v want %s", api, view.Conditions, wantKind)
					}
				}
			})
		}
	}
}

func TestMakeresultsRecoveryProjectionPreservesMappedOwnership(t *testing.T) {
	for _, source := range []string{
		"makeresults\u00a0format==json\u00a0data==\"[{\\\"name\\\":\\\"left|[right]\\\"}]\"",
		"makeresults ``` command note ``` annotate==true",
		`makeresults format=json data="[{\"name\":\"left|[right]\"}]"`,
		`makeresults format=csv data="name\nleft|[right]"`,
	} {
		for _, placement := range []string{`index=x [%s]`, `index=x | append [%s]`, `index=x | join [%s]`} {
			query := fmt.Sprintf(placement, source)
			for api, view := range statsAliasViews(t, query) {
				if len(view.Errors) != 0 {
					t.Fatalf("%s %s: %v", api, query, view.Errors)
				}
				children := view.Subsearches
				for _, join := range view.Joins {
					children = append(children, join.Subquery)
				}
				found := false
				for _, child := range children {
					if child == nil || child.Dataflow == nil || child.Dataflow.Stages[0].Command != "makeresults" {
						continue
					}
					found = true
					if len(child.Conditions) != 0 {
						t.Fatalf("%s mapped payload escaped recovery projection: %+v", api, child.Conditions)
					}
					if child.Dataflow.Stages[0].Source != source {
						t.Fatalf("%s authored command changed: %q want %q", api, child.Dataflow.Stages[0].Source, source)
					}
				}
				if !found {
					t.Fatalf("%s missing mapped source", api)
				}
			}
		}
	}
	for _, tc := range []struct {
		source string
		fields []string
	}{
		{`makeresults=foo`, []string{"makeresults"}},
		{`search makeresults annotate=true`, []string{"_raw", "annotate"}},
	} {
		for api, view := range statsAliasViews(t, `index=x [`+tc.source+`]`) {
			if len(view.Errors) != 0 || len(view.Subsearches) != 1 {
				t.Fatalf("%s search child rejected: %+v", api, view)
			}
			child := view.Subsearches[0]
			var fields []string
			for _, condition := range child.Conditions {
				fields = append(fields, condition.Field)
			}
			if !reflect.DeepEqual(fields, tc.fields) {
				t.Fatalf("%s real search predicates masked: %v want %v", api, fields, tc.fields)
			}
		}
	}
}

package spl

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

func TestOutputcsvStaticRole(t *testing.T) {
	r := ExtractConditions(`index=threats | outputcsv append=true threat_report.csv`)
	if len(r.Errors) != 0 || r.ExpressionIncomplete {
		t.Fatalf("unexpected diagnostics: %+v", r)
	}
	if len(r.Conditions) != 2 {
		t.Fatalf("want search and resource only: %+v", r.Conditions)
	}
	c := r.Conditions[1]
	if c.Field != "_spl.outputcsv" || c.Value != "threat_report.csv" || c.Context != PredicateResource || c.PipeStage != 1 {
		t.Fatalf("bad resource: %+v", c)
	}
	if r.Dataflow == nil || r.Dataflow.Stages[1].Command != "outputcsv" || r.Dataflow.Complete {
		t.Fatalf("bad dataflow: %+v", r.Dataflow)
	}
}

func TestOutputcsvBooleanDomain(t *testing.T) {
	for _, option := range []string{"append", "create_empty", "override_if_empty", "singlefile", "usexml", "dispatch"} {
		for _, value := range []string{"true", "t", "yes", "1", "false", "f", "no", "0"} {
			query := "index=x | outputcsv " + option + "=" + value + " out.csv"
			for api, r := range statsAliasViews(t, query) {
				if len(r.Errors) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 2 || r.Conditions[0].Field != "index" || r.Conditions[1].Field != "_spl.outputcsv" || r.Conditions[1].Value != "out.csv" {
					t.Fatalf("%s %s: %+v", api, query, r)
				}
			}
		}
	}
}

func TestOutputcsvInvalidArguments(t *testing.T) {
	for _, query := range []string{`index=x | outputcsv append=banana out.csv`, `index=x | outputcsv "bad/report.csv"`, `index=x | outputcsv out.csv extra.csv`} {
		r := ExtractConditions(query)
		if len(r.Errors) == 0 || !r.ExpressionIncomplete || r.Expression != nil {
			t.Fatalf("%s: %+v", query, r)
		}
		for _, c := range r.Conditions {
			if c.Field == "_spl.outputcsv" || c.Field == "append" {
				t.Fatalf("%s leaked %+v", query, c)
			}
		}
	}
}

func TestOutputcsvControls(t *testing.T) {
	for _, tc := range []struct {
		query              string
		resource, complete bool
		children           int
	}{
		{`index=threats (host=a OR host=b) | outputcsv out.csv`, true, true, 0},
		{`| where x=1 OR y=2 | outputcsv out.csv | where z=3`, true, true, 0},
		{`| outputcsv out.csv override_if_empty=false`, true, true, 0},
		{`| outputcsv usexml=true`, false, true, 0},
		{`| outputcsv [search child=yes | eval search="out.csv"]`, false, true, 1},
		{`| outputcsv [search child=yes | mystery x=y]`, false, true, 1},
		{`| outputcsv "résumé [a|b].csv"`, true, true, 0},
		{`outputcsv append=true`, false, true, 0},
		{`search outputcsv append=true`, false, true, 0},
		{`| mystery append=true out.csv`, false, false, 0},
	} {
		t.Run(tc.query, func(t *testing.T) {
			r := ExtractConditions(tc.query)
			if len(r.Errors) != 0 || r.ExpressionIncomplete == tc.complete || len(r.Subsearches) != tc.children {
				t.Fatalf("unexpected result: %+v", r)
			}
			found := false
			for _, c := range r.Conditions {
				if c.Field == "_spl.outputcsv" {
					found = true
					if c.FieldBinding != nil {
						t.Fatalf("resource bound: %+v", c)
					}
				}
			}
			if found != tc.resource {
				t.Fatalf("resource=%v conditions=%+v", found, r.Conditions)
			}
		})
	}
}

func TestOutputcsvXMLBinding(t *testing.T) {
	r := ExtractConditions(`| eval _xml="old" | outputcsv | where _xml="new"`)
	if len(r.Errors) != 0 || r.Dataflow == nil || r.Dataflow.Complete || len(r.Conditions) != 1 || r.Conditions[0].FieldBinding == nil {
		t.Fatalf("bad result: %+v", r)
	}
	var output string
	for _, b := range r.Dataflow.Bindings {
		if b.Expression == "outputcsv" && b.Field == "_xml" {
			output = b.ID
		}
	}
	if output == "" || r.Conditions[0].FieldBinding.BindingID != output {
		t.Fatalf("wrong binding: %+v %+v", r.Conditions, r.Dataflow.Bindings)
	}
}

func TestOutputcsvAuthoredAndRecovery(t *testing.T) {
	for _, query := range []string{`index=x | outputcsv append=banana out.csv`, `index=x | outputcsv bad/report.csv`, `index=x | outputcsv out.csv extra.csv`} {
		r := ExtractConditions(query)
		if len(r.Errors) == 0 {
			t.Fatalf("missing error %s", query)
		}
		for _, c := range r.Conditions {
			if c.Field != "index" {
				t.Fatalf("argument leaked in %s: %+v", query, c)
			}
		}
		assertClassifierSyntaxFailure(t, query)
	}
	for _, query := range []string{`index=x | outputcsv append = true out.csv`, `index=x | outputcsv append= true out.csv`, `index=x | outputcsv append =true out.csv`} {
		r := ExtractConditions(query)
		if len(r.Errors) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 2 {
			t.Fatalf("spacing %s: %+v", query, r)
		}
	}
	query := "index==x ``` comment ``` | outputcsv \"résumé [a|b].csv\" | where z=3"
	r := ExtractConditions(query)
	if len(r.Errors) != 0 || r.ExpressionIncomplete {
		t.Fatalf("source recovery: %+v", r)
	}
	var found bool
	for _, c := range r.Conditions {
		if c.Field == "_spl.outputcsv" {
			found = true
			if c.RHS.Source != `"résumé [a|b].csv"` || c.Value != `résumé [a|b].csv` {
				t.Fatalf("bad source %+v", c)
			}
		}
	}
	if !found {
		t.Fatalf("missing resource %+v", r.Conditions)
	}
}

func TestOutputcsvChildOwnership(t *testing.T) {
	for _, query := range []string{`search parent=yes | append [search child=yes | outputcsv append=true out.csv]`, `search parent=yes | join user [search child=yes | outputcsv out.csv]`, `search parent=yes [search child=yes | outputcsv out.csv]`} {
		r := ExtractConditions(query)
		if len(r.Errors) != 0 {
			t.Fatalf("%s: %v", query, r.Errors)
		}
		for _, c := range r.Conditions {
			if c.Field == "_spl.outputcsv" || c.Field == "append" || c.Field == "child" {
				t.Fatalf("parent leaked %s: %+v", query, c)
			}
		}
		var child *ParseResult
		if len(r.Subsearches) > 0 {
			child = r.Subsearches[0]
		} else if len(r.Joins) > 0 {
			child = r.Joins[0].Subsearch
		}
		if child == nil || len(child.Errors) > 0 {
			t.Fatalf("child missing %s: %+v", query, r)
		}
		var found bool
		for _, c := range child.Conditions {
			if c.Field == "_spl.outputcsv" && c.Value == "out.csv" {
				found = true
			}
		}
		if !found {
			t.Fatalf("child resource missing %s: %+v", query, child)
		}
	}
}

func TestOutputcsvUnresolved(t *testing.T) {
	for _, query := range []string{"| outputcsv append=true append=false out.csv", "| outputcsv `my_macro` out.csv", "| outputcsv mystery=true out.csv"} {
		r := ExtractConditions(query)
		if !r.ExpressionIncomplete || r.Expression != nil {
			t.Fatalf("unexpected authority %s: %+v", query, r)
		}
		for _, c := range r.Conditions {
			if c.Field == "_spl.outputcsv" {
				t.Fatalf("unresolved resource: %+v", c)
			}
		}
	}
}

func TestOutputcsvPublicViews(t *testing.T) {
	for _, tc := range []struct {
		query, source, resource string
		stage                   int
		invalid                 bool
	}{
		{`index=threats | stats count by indicator type severity | outputcsv threat_report.csv`, `outputcsv threat_report.csv`, "threat_report.csv", 2, false},
		{`index=threats | outputcsv append=true threat_report.csv`, `outputcsv append=true threat_report.csv`, "threat_report.csv", 1, false},
		{`index=threats | outputcsv`, `outputcsv`, "", 1, false},
		{`index=threats | outputcsv append=banana out.csv`, "", "", 1, true},
		{`index=threats | outputcsv bad/report.csv`, "", "", 1, true},
	} {
		for api, v := range statsAliasViews(t, tc.query) {
			if tc.invalid {
				if len(v.Errors) == 0 || !v.ExpressionIncomplete || len(v.Expression) != 0 {
					t.Fatalf("%s %s: %+v", api, tc.query, v)
				}
			} else if len(v.Errors) != 0 || v.ExpressionIncomplete || v.Dataflow == nil || v.Dataflow.Complete || strings.TrimSpace(v.Dataflow.Stages[tc.stage].Source) != tc.source {
				t.Fatalf("%s %s: %+v", api, tc.query, v)
			}
			var event, resource int
			for _, c := range v.Conditions {
				switch c.Field {
				case "index":
					event++
				case "_spl.outputcsv":
					resource++
					if c.Value != tc.resource || c.PipeStage != tc.stage || c.FieldBinding != nil {
						t.Fatalf("%s bad resource %+v", api, c)
					}
				default:
					t.Fatalf("%s unwanted condition %+v", api, c)
				}
			}
			wantResource := 0
			if tc.resource != "" {
				wantResource = 1
			}
			if event != 1 || resource != wantResource {
				t.Fatalf("%s conditions %+v", api, v.Conditions)
			}
		}
	}
}

func TestOutputcsvLimits(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := ExtractConditionsContext(ctx, `| outputcsv append=true out.csv`)
	if len(r.Errors) == 0 || len(r.Conditions) != 0 || r.Dataflow != nil {
		t.Fatalf("canceled result: %+v", r)
	}
	limits := defaultParseLimits()
	limits.maxWork = 10
	r = extractConditionsContext(context.Background(), `| outputcsv append=true out.csv`, limits)
	if len(r.Errors) == 0 || len(r.Conditions) != 0 || r.Dataflow != nil {
		t.Fatalf("limited result: %+v", r)
	}
}

func TestOutputcsvMalformedSiblingRecovery(t *testing.T) {
	for _, query := range []string{`index=x | outputcsv append=banana out.csv | where y >`, `index=x | outputcsv out.csv extra.csv | where y >`, `index=x | outputcsv [search child=yes | eval search="out.csv"] | where y >`} {
		r := ExtractConditions(query)
		for _, c := range r.Conditions {
			if c.Field == "append" || c.Field == "child" || c.Field == "_raw" || c.Field == "_spl.outputcsv" {
				t.Fatalf("recovery promoted command argument %s: %+v", query, c)
			}
		}
	}
}

func TestOutputcsvDynamicChildIndependent(t *testing.T) {
	for _, tc := range []struct {
		query      string
		incomplete bool
	}{
		{`| outputcsv [search child=yes | eval search="out.csv"]`, false},
		{`| outputcsv [search child=yes | mystery x=y]`, true},
	} {
		for api, v := range statsAliasViews(t, tc.query) {
			if len(v.Errors) != 0 || v.ExpressionIncomplete || len(v.Subsearches) != 1 || v.Subsearches[0].ExpressionIncomplete != tc.incomplete {
				t.Fatalf("%s %s: %+v", api, tc.query, v)
			}
			if v.Dataflow == nil || len(v.Dataflow.Stages[0].Inputs) != 2 || v.Dataflow.Stages[0].Inputs[1].QueryPath != "subsearches/0" {
				t.Fatalf("%s lost child input: %+v", api, v.Dataflow)
			}
			if len(v.Conditions) != 0 || len(v.Subsearches[0].Conditions) != 1 || v.Subsearches[0].Conditions[0].Field != "child" {
				t.Fatalf("%s lost ownership: %+v", api, v)
			}
		}
	}
}

func TestOutputcsvChildEmbeddedSearchStaysChildOwned(t *testing.T) {
	query := `| outputcsv [search child=yes | eval search="search hidden=yes"]`
	r := ExtractConditions(query)
	if len(r.Errors) != 0 || len(r.Conditions) != 0 || len(r.Subsearches) != 1 {
		t.Fatalf("child leaked into parent: %+v", r)
	}
}

func TestOutputcsvBooleanTreeExcludesResource(t *testing.T) {
	for _, query := range []string{`index=threats (host=a OR host=b) | outputcsv out.csv`, `| where x=1 OR y=2 | outputcsv out.csv | where z=3`} {
		r := ExtractConditions(query)
		if len(r.Errors) != 0 || r.ExpressionIncomplete || r.Expression == nil {
			t.Fatalf("missing tree %s: %+v", query, r)
		}
		var walk func(*ConditionExpression)
		leaves := 0
		walk = func(e *ConditionExpression) {
			if e == nil {
				return
			}
			if e.Operator == BooleanCondition {
				if e.ConditionIndex < 0 || e.ConditionIndex >= len(r.Conditions) || r.Conditions[e.ConditionIndex].Context == PredicateResource {
					t.Fatalf("resource in expression: %+v", r)
				}
				leaves++
			}
			for _, c := range e.Children {
				walk(c)
			}
		}
		walk(r.Expression)
		if leaves < 2 {
			t.Fatalf("missing Boolean leaves: %+v", r.Expression)
		}
	}
}

func TestOutputcsvAuthoredFixture(t *testing.T) {
	var fixture struct {
		Cases []struct {
			ID, Query string
			Expected  struct {
				Mode       string
				ChildCount int `json:"child_count"`
				Resource   *struct {
					Field, Value string
					Stage        int
				} `json:"resource"`
			} `json:"source_derived_before_probe"`
		}
	}
	data, err := os.ReadFile("testdata/outputcsv-role-expectations.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 8 {
		t.Fatalf("fixture cases: %d", len(fixture.Cases))
	}
	for _, tc := range fixture.Cases {
		t.Run(tc.ID, func(t *testing.T) {
			native := &errorListener{}
			p := NewSPLParser(antlr.NewCommonTokenStream(NewSPLLexer(antlr.NewInputStream(tc.Query)), antlr.TokenDefaultChannel))
			p.RemoveErrorListeners()
			p.AddErrorListener(native)
			p.Root()
			if (len(native.errors) > 0) != (tc.Expected.Mode == "invalid") {
				t.Fatalf("native errors: %v", native.errors)
			}
			if tc.Expected.Mode == "invalid" {
				assertClassifierSyntaxFailure(t, tc.Query)
			} else if len(ClassifyPipelineStages(tc.Query)) == 0 {
				t.Fatal("classifier omitted valid stages")
			}
			for api, v := range statsAliasViews(t, tc.Query) {
				if (len(v.Errors) > 0) != (tc.Expected.Mode == "invalid") || v.ExpressionIncomplete != (tc.Expected.Mode == "invalid") || len(v.Subsearches) != tc.Expected.ChildCount {
					t.Fatalf("%s: %+v", api, v)
				}
				events, resources := 0, 0
				for _, c := range v.Conditions {
					if c.Field == "index" && c.Value == "threats" {
						events++
						continue
					}
					if tc.Expected.Resource != nil && c.Field == tc.Expected.Resource.Field && c.Value == tc.Expected.Resource.Value && c.PipeStage == tc.Expected.Resource.Stage && c.Context == PredicateResource {
						resources++
						continue
					}
					t.Fatalf("%s unexpected leaf %+v", api, c)
				}
				wantResource := 0
				if tc.Expected.Resource != nil {
					wantResource = 1
				}
				if events != 1 || resources != wantResource {
					t.Fatalf("%s wrong leaves %+v", api, v.Conditions)
				}
				if tc.ID == "original" && (len(v.Aggregations) != 1 || len(v.Dataflow.Stages) != 3) {
					t.Fatalf("%s lost stats: %+v", api, v)
				}
			}
		})
	}
}

func TestOutputcsvInvalidBeforeChildRecovery(t *testing.T) {
	query := `| outputcsv append=banana [search child=yes] | where z >`
	r := ExtractConditions(query)
	if len(r.Errors) == 0 || !r.ExpressionIncomplete {
		t.Fatalf("missing error: %+v", r)
	}
	for _, c := range r.Conditions {
		if c.Field == "child" || c.Field == "append" || c.Field == "_raw" || c.Field == "_spl.outputcsv" {
			t.Fatalf("invalid stage promoted argument: %+v", c)
		}
	}
}

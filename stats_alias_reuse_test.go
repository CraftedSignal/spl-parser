package spl

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

// Splunk explicitly rejects renaming the same stats calculation twice.
// Removing native validation would restore fabricated complete output bindings.
// https://help.splunk.com/en/splunk-enterprise/search/spl-search-reference/9.4/search-commands/stats#renaming-fields
func TestStatsAliasReuseWithholdsAuthoritativeOutput(t *testing.T) {
	query := `index=x | stats first(host) AS site, first(host) AS report | where report="x"`
	result := ExtractConditions(query)
	if len(result.Errors) != 1 || !result.ExpressionIncomplete || result.Expression != nil || result.Dataflow != nil {
		t.Fatalf("prohibited stats aliases remained authoritative: errors=%v incomplete=%t expression=%+v dataflow=%+v", result.Errors, result.ExpressionIncomplete, result.Expression, result.Dataflow)
	}
	if len(result.Aggregations) != 2 {
		t.Fatalf("authored calculations lost: %+v", result.Aggregations)
	}
	for i, alias := range []string{"site", "report"} {
		aggregation := result.Aggregations[i]
		if aggregation.AuthoredAlias != alias || aggregation.Column != "" || aggregation.BindingID != "" || aggregation.StageID != "" {
			t.Errorf("invalid output asserted: %+v", aggregation)
		}
		if _, ok := result.ComputedFields[alias]; ok {
			t.Errorf("invalid alias %q registered as computed", alias)
		}
	}
}

type statsAliasView struct {
	Errors               []string
	Warnings             []string
	ExpressionIncomplete bool `json:"expression_incomplete"`
	Expression           json.RawMessage
	Dataflow             *QueryDataflow
	Aggregations         []Aggregation
	ComputedFields       map[string]string `json:"computed_fields"`
	Conditions           []Condition
	Subsearches          []*statsAliasView
	Joins                []struct{ Subquery *statsAliasView }
}

// Every view crosses the real public API and its own model's JSON round trip.
func statsAliasViews(t *testing.T, query string) map[string]statsAliasView {
	t.Helper()
	results := map[string]any{
		"extract": ExtractConditions(query), "extract context": ExtractConditionsContext(context.Background(), query),
		"analyze": AnalyzeQuery(query), "analyze context": AnalyzeQueryContext(context.Background(), query),
	}
	views := make(map[string]statsAliasView)
	for name, result := range results {
		data, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		var decoded any
		if _, ok := result.(*ParseResult); ok {
			decoded = &ParseResult{}
		} else {
			decoded = &SemanticQuery{}
		}
		if err = json.Unmarshal(data, decoded); err != nil {
			t.Fatal(err)
		}
		roundTrip, err := json.Marshal(decoded)
		if err != nil || string(data) != string(roundTrip) {
			t.Fatalf("%s JSON changed public metadata: %s -> %s (%v)", name, data, roundTrip, err)
		}
		var view statsAliasView
		if err = json.Unmarshal(roundTrip, &view); err != nil {
			t.Fatal(err)
		}
		views[name] = view
	}
	return views
}

func assertStatsAliasRejected(t *testing.T, view statsAliasView) {
	t.Helper()
	if len(view.Errors) == 0 || !view.ExpressionIncomplete || len(view.Expression) != 0 || view.Dataflow != nil || len(view.Warnings) == 0 {
		t.Fatalf("invalid aliases remained authoritative: %+v", view)
	}
	for _, err := range view.Errors {
		if strings.Contains(err, "parser panic:") {
			t.Fatalf("recovered parser panic: %s", err)
		}
	}
}

func TestStatsAliasReuseNativeAndPublicAPIs(t *testing.T) {
	for _, stage := range []string{
		`stats first(host) AS site, first(host) AS report`,
		"stats FIRST (host) AS site, first ```gap\n (host) AS report",
		`stats first(host) AS site, first(host) AS Site`,
		`stats first('field name') AS "site one", first('field name') AS "site two"`,
		`stats count(eval(status="GET")) AS site, count(eval(status="GET")) AS report`,
		`stats count AS site, count AS report`,
		`stats count() AS site, count() AS report`,
		`stats first(host) AS "a\"b", first(host) AS report`,
	} {
		t.Run(stage, func(t *testing.T) {
			query := `index=x | ` + stage + ` | where report="x"`
			listener := &errorListener{}
			parser := NewSPLParser(antlr.NewCommonTokenStream(NewSPLLexer(antlr.NewInputStream(query)), antlr.TokenDefaultChannel))
			parser.RemoveErrorListeners()
			parser.AddErrorListener(listener)
			parser.Root()
			if len(listener.errors) != 1 || !strings.Contains(listener.errors[0], "multiple distinct aliases") {
				t.Fatalf("native parser missed prohibited aliases: %v", listener.errors)
			}
			assertClassifierSyntaxFailure(t, query)
			for api, view := range statsAliasViews(t, query) {
				t.Run(api, func(t *testing.T) {
					assertStatsAliasRejected(t, view)
					if len(view.Errors) != 1 || len(view.Aggregations) != 2 || len(view.Conditions) == 0 {
						t.Fatalf("diagnostic/authored metadata or best-effort predicates lost: %+v", view)
					}
					for _, aggregation := range view.Aggregations {
						if aggregation.AuthoredAlias == "" || aggregation.Column != "" || aggregation.StageID != "" || aggregation.BindingID != "" {
							t.Errorf("invalid stage output asserted: %+v", aggregation)
						}
						if _, exists := view.ComputedFields[aggregation.AuthoredAlias]; exists {
							t.Errorf("invalid alias registered as computed: %+v", view.ComputedFields)
						}
					}
				})
			}
		})
	}
}

func TestStatsAliasReuseIncludesEmptyExplicitAliases(t *testing.T) {
	// Alias presence comes from AS syntax, not the decoded alias's length.
	for _, tc := range []struct {
		stage   string
		aliases []string
	}{
		{`stats first(host) AS "", first(host) AS b`, []string{"", "b"}},
		{`stats first(host) AS b, first(host) AS ""`, []string{"b", ""}},
		{`stats count AS "", count AS b`, []string{"", "b"}},
		{`stats count AS b, count AS ""`, []string{"b", ""}},
	} {
		t.Run(tc.stage, func(t *testing.T) {
			query := `index=x | ` + tc.stage + ` | where b>0`
			listener := &errorListener{}
			parser := NewSPLParser(antlr.NewCommonTokenStream(NewSPLLexer(antlr.NewInputStream(query)), antlr.TokenDefaultChannel))
			parser.RemoveErrorListeners()
			parser.AddErrorListener(listener)
			parser.Root()
			if len(listener.errors) != 1 || !strings.Contains(listener.errors[0], "multiple distinct aliases") {
				t.Fatalf("native parser ignored an empty explicit alias: %v", listener.errors)
			}
			assertClassifierSyntaxFailure(t, query)
			for api, view := range statsAliasViews(t, query) {
				assertStatsAliasRejected(t, view)
				if len(view.Errors) != 1 || len(view.Aggregations) != 2 {
					t.Fatalf("%s lost diagnostic/authored records: %+v", api, view)
				}
				for i, aggregation := range view.Aggregations {
					if aggregation.AuthoredAlias != tc.aliases[i] || aggregation.Column != "" || aggregation.BindingID != "" || aggregation.StageID != "" {
						t.Errorf("%s invalid empty/named alias output asserted: %+v", api, aggregation)
					}
					if _, exists := view.ComputedFields[tc.aliases[i]]; exists {
						t.Errorf("%s invalid alias registered as computed: %+v", api, view.ComputedFields)
					}
				}
			}
		})
	}
	// Two empty aliases are the same decoded identity, outside this distinct-
	// alias restriction. This asserts neither backend validity nor complete scope.
	query := `index=x | stats first(host) AS "", first(host) AS ""`
	for api, view := range statsAliasViews(t, query) {
		for _, diagnostic := range view.Errors {
			if strings.Contains(diagnostic, "multiple distinct aliases") {
				t.Errorf("%s treated equal empty aliases as distinct: %+v", api, view)
			}
		}
	}
}

func TestStatsAliasReusePreservesDistinctCalculations(t *testing.T) {
	for _, tc := range []struct {
		stage   string
		columns []string
	}{
		{`stats first(host) AS a, last(host) AS b`, []string{"a", "b"}},
		{`stats first(host) AS a, first(source) AS b`, []string{"a", "b"}},
		{`stats count(eval(status="GET")) AS a, count(eval(status="get")) AS b`, []string{"a", "b"}},
		{`stats first('Host') AS a, first('host') AS b`, []string{"a", "b"}},
		{`stats first('host') AS a, first("host") AS b`, []string{"a", "b"}},
		{`stats sum(eval(x+1)) AS a, sum(eval(x-1)) AS b`, []string{"a", "b"}},
		{`stats first(host) AS "a", first(host) AS a`, []string{"a", "a"}},
		{`stats first(host) AS "a\"b", first(host) AS 'a\"b'`, []string{`a"b`, `a"b`}},
		{`stats count AS a, count() AS b`, []string{"a", "b"}},
		{`stats c(host) AS a, count(host) AS b`, []string{"a", "b"}},
		{`stats first(host) AS a | stats first(host) AS b`, []string{"a", "b"}},
		{`eventstats first(host) AS a, first(host) AS b`, []string{"a", "b"}},
		{`streamstats first(host) AS a, first(host) AS b`, []string{"a", "b"}},
	} {
		t.Run(tc.stage, func(t *testing.T) {
			field := tc.columns[len(tc.columns)-1]
			query := `index=x | ` + tc.stage + ` | where '` + field + `'="x"`
			if stages := ClassifyPipelineStages(query); len(stages) < 3 {
				t.Fatalf("classifier rejected independent calculation: %+v", stages)
			}
			if stages, err := ClassifyPipelineStagesContext(context.Background(), query); len(stages) < 3 || err != nil {
				t.Fatalf("context classifier rejected calculation: %+v, %v", stages, err)
			}
			for api, view := range statsAliasViews(t, query) {
				if len(view.Errors) != 0 || view.ExpressionIncomplete || len(view.Expression) == 0 || view.Dataflow == nil || !view.Dataflow.Complete {
					t.Fatalf("%s changed valid calculation: %+v", api, view)
				}
				var columns []string
				for _, aggregation := range view.Aggregations {
					columns = append(columns, aggregation.Column)
					if aggregation.BindingID == "" || aggregation.AuthoredAlias != "" {
						t.Errorf("%s valid output lost binding: %+v", api, aggregation)
					}
				}
				if !reflect.DeepEqual(columns, tc.columns) {
					t.Errorf("%s columns=%v, want %v", api, columns, tc.columns)
				}
				last := view.Conditions[len(view.Conditions)-1]
				if last.Field != field || last.FieldBinding == nil || last.FieldBinding.BindingID != view.Aggregations[len(view.Aggregations)-1].BindingID {
					t.Errorf("%s later reference lost output identity: %+v", api, last)
				}
			}
		})
	}
}

func TestStatsAliasReuseKeepsLaterValidStageMetadata(t *testing.T) {
	query := `index=x | stats first(host) AS site, first(host) AS report | stats count AS n | where n>0`
	for api, view := range statsAliasViews(t, query) {
		assertStatsAliasRejected(t, view)
		if len(view.Aggregations) != 3 || view.Aggregations[0].Column != "" || view.Aggregations[1].Column != "" ||
			view.Aggregations[2].Column != "n" || view.Aggregations[2].AuthoredAlias != "" || view.ComputedFields["n"] != "count" {
			t.Errorf("%s invalid outcome leaked into later valid stage: %+v", api, view)
		}
	}
}

func TestStatsAliasReuseChildOwnership(t *testing.T) {
	for _, query := range []string{
		`index=x [search index=y | stats first(host) AS a, first(host) AS b]`,
		`index=x | join key [search index=y | stats first(host) AS a, first(host) AS b]`,
		`index=x | append [search index=y | stats first(host) AS a, first(host) AS b]`,
	} {
		assertClassifierSyntaxFailure(t, query)
		for api, view := range statsAliasViews(t, query) {
			assertStatsAliasRejected(t, view)
			var child *statsAliasView
			if len(view.Subsearches) != 0 {
				child = view.Subsearches[0]
			} else if len(view.Joins) != 0 {
				child = view.Joins[0].Subquery
			}
			if child == nil || len(view.Aggregations) != 0 {
				t.Fatalf("%s invalid child ownership lost: %+v", api, view)
			}
			assertStatsAliasRejected(t, *child)
			if len(child.Aggregations) != 2 || child.Aggregations[0].Column != "" || child.Aggregations[1].Column != "" {
				t.Errorf("%s invalid child asserted outputs: %+v", api, child)
			}
		}
	}
	query := `index=x | stats first(host) AS a | append [search index=y | stats first(host) AS b]`
	for api, view := range statsAliasViews(t, query) {
		var child *statsAliasView
		if len(view.Subsearches) != 0 {
			child = view.Subsearches[0]
		} else if len(view.Joins) != 0 {
			child = view.Joins[0].Subquery
		}
		if len(view.Errors) != 0 || view.ExpressionIncomplete || len(view.Aggregations) != 1 || child == nil ||
			len(child.Aggregations) != 1 || view.Aggregations[0].Column != "a" || child.Aggregations[0].Column != "b" {
			t.Errorf("%s aliases from independent owners conflicted: %+v", api, view)
		}
	}
}

func TestStatsAliasReuseRecoveryAndLimits(t *testing.T) {
	for _, query := range []string{
		`index=x | stats first(host) AS , first(host) AS b`,
		`index=x | stats first(host) AS a, first( AS b`,
		`index=x | stats first(host) AS a, first(host) AS`,
	} {
		result := ExtractConditions(query)
		if fuzzResultHasRecoveredParserPanic(result) {
			t.Fatalf("malformed alias triggered panic: %+v", result)
		}
	}
	query := `index=x | stats first(host) AS a, first(host) AS b`
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if result := ExtractConditionsContext(ctx, query); len(result.Conditions) != 0 || len(result.Errors) != 1 || !strings.Contains(result.Errors[0], "context canceled") {
		t.Fatalf("canceled validation exposed partial results: %+v", result)
	}
	limits := defaultParseLimits()
	limits.maxWork = 100
	if result := extractConditionsContext(context.Background(), query, limits); len(result.Conditions) != 0 || len(result.Errors) != 1 || !strings.Contains(result.Errors[0], "work budget") {
		t.Fatalf("limited validation exposed partial results: %+v", result)
	}
}

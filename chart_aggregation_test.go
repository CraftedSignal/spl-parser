package spl

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

// Basic examples and syntax classes from the SPL1 chart reference:
// https://help.splunk.com/en/splunk-enterprise/search/spl-search-reference/10.0/search-commands/chart
func TestChartDocumentedAggregations(t *testing.T) {
	for _, tc := range []struct {
		command                    string
		functions, columns, groups []string
	}{
		{`chart max(delay) OVER site`, []string{"max"}, []string{"max(delay)"}, []string{"site"}},
		{`chart max(delay) OVER site BY org`, []string{"max"}, []string{"max(delay)"}, []string{"site", "org"}},
		{`chart eval(avg(size)/max(delay)) AS ratio BY host user`, []string{"eval"}, []string{"ratio"}, []string{"host", "user"}},
		{`chart max(delay) BY size bins=10`, []string{"max"}, []string{"max(delay)"}, []string{"size"}},
		{`chart avg(size) BY host`, []string{"avg"}, []string{"avg(size)"}, []string{"host"}},
		{`chart count BY date_mday span=3 date_hour span=12`, []string{"count"}, []string{"count"}, []string{"date_mday", "date_hour"}},
		{`chart count BY _time span=12h aligntime=@d+5h`, []string{"count"}, []string{"count"}, []string{"_time"}},
		{`chart avg(field) BY mvfield dedup_splitvals=true`, []string{"avg"}, []string{"avg(field)"}, []string{"mvfield"}},
		{`chart (avg(size)/max(delay)) AS "size ratio" BY host user`, []string{"eval"}, []string{"size ratio"}, []string{"host", "user"}},
		{`chart eval(avg(size)/max(delay)) AS ratio`, []string{"eval"}, []string{"ratio"}, nil},
		{`chart eval(avg(size)/max(delay)) BY host user`, []string{"eval"}, []string{""}, []string{"host", "user"}},
		{`chart count eval(sum(eval(status=200))/count) AS ratio BY host user`, []string{"count", "eval"}, []string{"count", "ratio"}, []string{"host", "user"}},
		{`chart sparkline(sum(bytes),1h) AS trend BY host`, []string{"sparkline"}, []string{"trend"}, []string{"host"}},
		{`chart eval(avg(size)>max(delay)) AS comparison BY host user`, []string{"eval"}, []string{"comparison"}, []string{"host", "user"}},
		{`chart eval(avg(size)>max(delay) AND count>10) AS qualified BY host user`, []string{"eval"}, []string{"qualified"}, []string{"host", "user"}},
		{`chart eval("size=".avg(size)) AS label BY host user`, []string{"eval"}, []string{"label"}, []string{"host", "user"}},
		{`chart eval(if(count>10,avg(size),max(delay))) AS result BY host user`, []string{"eval"}, []string{"result"}, []string{"host", "user"}},
		{`chart sparkline(count) AS trend BY host`, []string{"sparkline"}, []string{"trend"}, []string{"host"}},
		{`chart sparkline(count(),1h) AS "hourly trend", count BY host`, []string{"sparkline", "count"}, []string{"hourly trend", "count"}, []string{"host"}},
		{`chart count OVER host BY status WHERE sum(eval(bytes>100)) in top5`, []string{"count"}, []string{"count"}, []string{"host", "status"}},
		{`chart eval(sum(eval(status=200))/count) AS 'response ratio' OVER host BY status WHERE avg(eval(if(status=200,bytes,0))) > 10`, []string{"eval"}, []string{"response ratio"}, []string{"host", "status"}},
	} {
		t.Run(tc.command, func(t *testing.T) {
			q := `index=web | ` + tc.command + ` | where marker=1`
			chartAggregationNative(t, q)
			a, b := ExtractConditions(q), AnalyzeQuery(q)
			check := func(name string, errs []string, incomplete bool, groups []string, aggs []Aggregation, conditions []Condition, flow *QueryDataflow) {
				t.Helper()
				if len(errs) != 0 || incomplete || !reflect.DeepEqual(groups, tc.groups) || len(aggs) != len(tc.functions) {
					t.Fatalf("%s: errors=%v incomplete=%v groups=%v aggregates=%+v", name, errs, incomplete, groups, aggs)
				}
				for i, agg := range aggs {
					if agg.Command != "chart" || agg.Function != tc.functions[i] || agg.Column != tc.columns[i] {
						t.Fatalf("%s aggregate %d: %+v", name, i, agg)
					}
					if agg.Function == "eval" || agg.Function == "sparkline" {
						if agg.Field != "" {
							t.Fatalf("invented source field: %+v", agg)
						}
					}
				}
				if len(conditions) != 2 || conditions[0].Field != "index" || conditions[1].Field != "marker" || conditions[1].PipeStage != 2 {
					t.Fatalf("%s phantom/lost predicates: %+v", name, conditions)
				}
				if flow == nil || flow.Complete {
					t.Fatalf("%s chart must retain opaque dataflow: %+v", name, flow)
				}
			}
			check("extract", a.Errors, a.ExpressionIncomplete, a.GroupByFields, a.Aggregations, a.Conditions, a.Dataflow)
			check("analyze", b.Errors, b.ExpressionIncomplete, b.GroupByFields, b.Aggregations, b.Conditions, b.Dataflow)
		})
	}
}

func chartAggregationNative(t *testing.T, q string) {
	t.Helper()
	lexer := NewSPLLexer(antlr.NewInputStream(q))
	listener := &chartErrorListener{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(listener)
	parser := NewSPLParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
	parser.RemoveErrorListeners()
	parser.AddErrorListener(listener)
	parser.Root()
	if listener.errors != 0 || parser.GetTokenStream().LA(1) != antlr.TokenEOF {
		t.Fatalf("native parse: errors=%d, EOF=%v", listener.errors, parser.GetTokenStream().LA(1) == antlr.TokenEOF)
	}
}

func TestChartAggregationMalformedAndLimits(t *testing.T) {
	for _, command := range []string{`chart eval() AS ratio`, `chart eval(avg(size)/) AS ratio BY host user`, `chart eval(avg(size))`, `chart sparkline() BY host`, `chart sparkline(sum(""),1h) BY host`, `chart sparkline(sum(bytes),0) BY host`, `chart sparkline(sum(bytes),1d@d) BY host`, `chart sparkline(sum(bytes),) BY host`, `chart sparkline(sum(bytes),bogus) BY host`, `chart sparkline(bogus(bytes),1h) BY host`, `chart count OVER host BY status WHERE sum() in top5`, `chart count OVER host BY status WHERE sum(eval()) in top5`, `chart count OVER host BY status WHERE sum(bytes*) in top5`, `chart count OVER host BY status WHERE avg in top5`} {
		t.Run(command, func(t *testing.T) {
			q := `index=web | ` + command + ` | where marker=1`
			lexer := NewSPLLexer(antlr.NewInputStream(q))
			listener := &chartErrorListener{DefaultErrorListener: antlr.NewDefaultErrorListener()}
			lexer.RemoveErrorListeners()
			lexer.AddErrorListener(listener)
			parser := NewSPLParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
			parser.RemoveErrorListeners()
			parser.AddErrorListener(listener)
			parser.Root()
			if listener.errors == 0 || parser.GetTokenStream().LA(1) != antlr.TokenEOF {
				t.Fatalf("malformed native recovery: errors=%d EOF=%v", listener.errors, parser.GetTokenStream().LA(1) == antlr.TokenEOF)
			}
			a, b := ExtractConditions(q), AnalyzeQuery(q)
			if !a.ExpressionIncomplete && len(a.Errors) == 0 || !b.ExpressionIncomplete && len(b.Errors) == 0 {
				t.Fatalf("malformed certified: %+v / %+v", a, b)
			}
			for _, conditions := range [][]Condition{a.Conditions, b.Conditions} {
				marker := false
				for _, c := range conditions {
					if c.Field != "index" && c.Field != "marker" {
						t.Fatalf("phantom condition %+v", c)
					}
					marker = marker || c.Field == "marker" && c.PipeStage == 2
				}
				if !marker {
					t.Fatalf("lost trailing predicate: %+v", conditions)
				}
			}
		})
	}
	q := `index=web | chart eval(sum(eval(status=200))/count) AS ratio, sparkline(sum(bytes),1h) AS trend OVER host BY status WHERE sum(eval(bytes>100)) in top5 | where marker=1`
	for _, configure := range []func(*parseLimits){func(l *parseLimits) { l.maxTokens = 2 }, func(l *parseLimits) { l.maxWork = 1 }, func(l *parseLimits) { l.maxOutputItems = 0 }} {
		l := defaultParseLimits()
		configure(&l)
		a, b := extractConditionsContext(context.Background(), q, l), analyzeQueryContext(context.Background(), q, l)
		if len(a.Errors) == 0 || len(b.Errors) == 0 || len(a.Conditions)+len(b.Conditions) != 0 || a.Dataflow != nil || b.Dataflow != nil {
			t.Fatal("limit returned partial results")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if a := ExtractConditionsContext(ctx, q); len(a.Errors) == 0 || len(a.Aggregations) != 0 {
		t.Fatal("cancellation returned partial results")
	}
	// Large expression bodies must remain subject to the parser's shared budget.
	q = `index=web | chart eval(sum(bytes)` + strings.Repeat(`+sum(bytes)`, 1000) + `) AS ratio BY host`
	l := defaultParseLimits()
	l.maxWork = 100
	a := extractConditionsContext(context.Background(), q, l)
	if len(a.Errors) == 0 || len(a.Aggregations) != 0 {
		t.Fatal("expression escaped work budget")
	}
}

func TestChartSparklineWildcardOutput(t *testing.T) {
	for _, term := range []string{`sum(*)`, `count(*)`, `sum(bytes*)`} {
		q := `index=web | chart sparkline(` + term + `,1h) AS trend BY host | where marker=1`
		chartAggregationNative(t, q)
		a, b := ExtractConditions(q), AnalyzeQuery(q)
		for _, aggs := range [][]Aggregation{a.Aggregations, b.Aggregations} {
			if len(aggs) != 1 || aggs[0].Function != "sparkline" || aggs[0].Column != "" || aggs[0].AuthoredAlias != "trend" || aggs[0].Field != "" {
				t.Fatalf("wildcard sparkline does not prove a single output: %+v", aggs)
			}
		}
		if _, ok := a.ComputedFields["trend"]; ok {
			t.Fatalf("wildcard output alias treated as one proven field: %v", a.ComputedFields)
		}
	}
}

func TestChartAggregationNestedOwnershipAndJSON(t *testing.T) {
	// The alias is one output with no invented single-field provenance. Unicode,
	// escaped quotes, and nested computed predicates must survive JSON conversion.
	child := `search index=child | chart eval(sum(eval(status=200))/count) AS "réponse \"ratio\"", sparkline(sum(bytes),1h) AS trend OVER host BY user WHERE sum(eval(bytes*2>100)) in top5 | where marker=1`
	q := `index=parent | append [` + child + `] | where outer=2`
	chartAggregationNative(t, q)
	a, b := ExtractConditions(q), AnalyzeQuery(q)
	if a.ExpressionIncomplete || b.ExpressionIncomplete || len(a.Errors)+len(b.Errors) != 0 || len(a.Aggregations)+len(b.Aggregations) != 0 || len(a.Joins) != 1 || len(b.Joins) != 1 {
		t.Fatalf("nested chart ownership: %+v / %+v", a, b)
	}
	ca, cb := a.Joins[0].Subsearch, b.Joins[0].Subquery
	if ca == nil || cb == nil {
		t.Fatal("missing child")
	}
	for _, aggregates := range [][]Aggregation{ca.Aggregations, cb.Aggregations} {
		if len(aggregates) != 2 || aggregates[0].Function != "eval" || aggregates[0].Column != "réponse \"ratio\"" || aggregates[1].Function != "sparkline" || aggregates[1].Column != "trend" {
			t.Fatalf("nested output metadata: %+v", aggregates)
		}
	}
	for _, fields := range []map[string]string{ca.ComputedFields, cb.ComputedFields} {
		for _, name := range []string{"réponse \"ratio\"", "trend"} {
			if source, ok := fields[name]; !ok || source != "" {
				t.Fatalf("alias lost or invented lineage: %v", fields)
			}
		}
	}
	for _, conditions := range [][]Condition{ca.Conditions, cb.Conditions} {
		if len(conditions) != 2 || conditions[1].Field != "marker" || conditions[1].PipeStage != 2 {
			t.Fatalf("child predicate ownership: %+v", conditions)
		}
	}
	raw, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	var decoded ParseResult
	if err = json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(decoded.Joins[0].Subsearch.Aggregations, ca.Aggregations) {
		t.Fatal("extract JSON lost chart output metadata")
	}
	raw, err = json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	var semantic SemanticQuery
	if err = json.Unmarshal(raw, &semantic); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(semantic.Joins[0].Subquery.Aggregations, cb.Aggregations) {
		t.Fatal("analyze JSON lost chart output metadata")
	}
}

// Ordinary output getters remain source-compatible; compound outputs have
// dedicated rule contexts so native listeners cannot confuse their ingredients.
var _ func(*ChartCommandContext) []IStatsFunctionContext = (*ChartCommandContext).AllStatsFunction

func TestChartAggregationGeneratedAccessors(t *testing.T) {
	q := `chart count, eval(sum(bytes)/count) AS ratio, sparkline(sum(bytes),1h) AS trend OVER host BY status WHERE sum(eval(bytes>100)) in top5`
	chartAggregationNative(t, q)
	lexer := NewSPLLexer(antlr.NewInputStream(q))
	parser := NewSPLParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
	command := parser.ChartCommand()
	if len(command.AllStatsFunction()) != 1 || len(command.AllChartEval()) != 1 || len(command.AllChartSparkline()) != 1 || command.ChartColumnSplit().ChartSeriesWhere().ChartSeriesReducer().ChartEvaluatedField() == nil {
		t.Fatalf("chart rule context roles changed: %s", command.GetText())
	}
}

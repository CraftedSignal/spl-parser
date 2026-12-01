package spl

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

// agg is the series selector, including its optional AS name, rather than a
// chart output: https://help.splunk.com/en/splunk-enterprise/spl-search-reference/9.4/search-commands/chart
func TestChartAggregatorOwnsCompleteTerm(t *testing.T) {
	for _, selector := range []string{`sum(bytes) AS total`, `sum(bytes) AS "total bytes"`, `sum(bytes) AS 'total bytes'`, `sum(bytes)`, `count`, `count() AS selected`, `sum(eval(status=200)) AS selected`, `sum(eval(if(status=200,bytes,0)))`, `sum(bytes*) AS selected*`, `sum(*) AS selected*`} {
		t.Run(selector, func(t *testing.T) {
			command := `chart agg=` + selector + ` count AS events, eval(sum(bytes)/count) AS ratio OVER host BY status`
			chartAggregationNative(t, `index=web | `+command+` | where marker=1`)
			parser := NewSPLParser(antlr.NewCommonTokenStream(NewSPLLexer(antlr.NewInputStream(command)), antlr.TokenDefaultChannel))
			chart := parser.ChartCommand()
			if len(chart.AllChartEval()) != 1 || chart.AllChartEval()[0].GetText() != `eval(sum(bytes)/count)ASratio` || len(chart.AllStatsFunction()) != 1 {
				t.Fatalf("selector became output: %s", chart.ToStringTree(parser.RuleNames, parser))
			}
			if !chart.ChartAggregator().GetComplete() {
				t.Fatal("selector did not complete")
			}
			if got := chart.ChartAggregator().GetText(); got != `agg=`+removeChartTrivia(selector) {
				t.Fatalf("selector truncated: %q", got)
			}
			q := `index=web | ` + command + ` | where marker=1`
			a, b := ExtractConditions(q), AnalyzeQuery(q)
			for _, result := range []struct {
				errors     []string
				incomplete bool
				aggs       []Aggregation
				conditions []Condition
				computed   map[string]string
			}{{a.Errors, a.ExpressionIncomplete, a.Aggregations, a.Conditions, a.ComputedFields}, {b.Errors, b.ExpressionIncomplete, b.Aggregations, b.Conditions, b.ComputedFields}} {
				if len(result.errors) != 0 || result.incomplete || len(result.aggs) != 2 || result.aggs[0].Function != "count" || result.aggs[0].Column != "events" || result.aggs[1].Function != "eval" || result.aggs[1].Column != "ratio" {
					t.Fatalf("selector polluted outputs: %+v", result)
				}
				if len(result.conditions) != 2 || result.conditions[0].Field != "index" || result.conditions[1].Field != "marker" || result.conditions[1].PipeStage != 2 {
					t.Fatalf("selector leaked predicates: %+v", result.conditions)
				}
				if len(result.computed) != 2 {
					t.Fatalf("selector registered computed alias: %v", result.computed)
				}
			}
		})
	}
}

// Token text preserves spaces inside quoted aliases, while skipping trivia.
func removeChartTrivia(s string) string {
	l := NewSPLLexer(antlr.NewInputStream(s))
	stream := antlr.NewCommonTokenStream(l, antlr.TokenDefaultChannel)
	stream.Fill()
	out := ""
	for _, token := range stream.GetAllTokens() {
		if token.GetTokenType() != antlr.TokenEOF && token.GetChannel() == antlr.TokenDefaultChannel {
			out += token.GetText()
		}
	}
	return out
}

func TestChartAggregatorMalformedCannotBecomeOutput(t *testing.T) {
	for _, command := range []string{`chart agg=count(eval()) count BY host`, `chart agg=count(eval(status=200)) AS selected`, `chart agg=count(bytes) AS total BY host`, `chart agg=count() AS selected`, `chart agg=sum(bytes) AS total BY host`, `chart agg=sum(bytes) BY host`, `chart agg=sum(bytes) AS count BY host`, `chart agg=sum(bytes) AS count`, `chart agg=sum() count BY host`, `chart agg=sum count BY host`, `chart agg=sum(eval()) count BY host`, `chart agg=sum(bytes) AS , count BY host`} {
		t.Run(command, func(t *testing.T) {
			q := `index=web | ` + command + ` | where marker=1`
			listener := &chartErrorListener{DefaultErrorListener: antlr.NewDefaultErrorListener()}
			lexer := NewSPLLexer(antlr.NewInputStream(q))
			lexer.RemoveErrorListeners()
			lexer.AddErrorListener(listener)
			parser := NewSPLParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
			parser.RemoveErrorListeners()
			parser.AddErrorListener(listener)
			parser.Root()
			if listener.errors == 0 || parser.GetTokenStream().LA(1) != antlr.TokenEOF {
				t.Fatalf("malformed native: errors=%d EOF=%v", listener.errors, parser.GetTokenStream().LA(1) == antlr.TokenEOF)
			}
			a, b := ExtractConditions(q), AnalyzeQuery(q)
			if len(a.Errors) == 0 && !a.ExpressionIncomplete || len(b.Errors) == 0 && !b.ExpressionIncomplete {
				t.Fatal("malformed selector certified")
			}
			for _, aggs := range [][]Aggregation{a.Aggregations, b.Aggregations} {
				for _, agg := range aggs {
					if agg.Function == "eval" {
						t.Fatalf("invalid selector body became eval output: %+v", agg)
					}
				}
			}
			if strings.Contains(command, "AS total BY host") || strings.Contains(command, "AS selected") {
				if len(a.Aggregations)+len(b.Aggregations)+len(a.ComputedFields)+len(b.ComputedFields) != 0 {
					t.Fatalf("recovered selector became output: %+v / %+v", a.Aggregations, b.Aggregations)
				}
			}
			for _, conditions := range [][]Condition{a.Conditions, b.Conditions} {
				marker := false
				for _, c := range conditions {
					if c.Field != "index" && c.Field != "marker" {
						t.Fatalf("selector leaked predicate: %+v", c)
					}
					marker = marker || c.Field == "marker" && c.PipeStage == 2
				}
				if !marker {
					t.Fatalf("lost trailing predicate: %+v", conditions)
				}
			}
		})
	}
}

func TestChartAggregatorNestedOwnershipAndLimits(t *testing.T) {
	child := `search index=child | chart agg=sum(eval(status=200)) AS selected count AS events OVER host BY user | where marker=1`
	q := `index=parent | append [` + child + `] | where outer=2`
	chartAggregationNative(t, q)
	a, b := ExtractConditions(q), AnalyzeQuery(q)
	if len(a.Errors)+len(b.Errors) != 0 || a.ExpressionIncomplete || b.ExpressionIncomplete || len(a.Joins) != 1 || len(b.Joins) != 1 || len(a.Aggregations)+len(b.Aggregations) != 0 {
		t.Fatalf("nested ownership: %+v / %+v", a, b)
	}
	ca, cb := a.Joins[0].Subsearch, b.Joins[0].Subquery
	if ca == nil || cb == nil {
		t.Fatal("missing child")
	}
	for _, aggs := range [][]Aggregation{ca.Aggregations, cb.Aggregations} {
		if len(aggs) != 1 || aggs[0].Function != "count" || aggs[0].Column != "events" {
			t.Fatalf("selector became nested output: %+v", aggs)
		}
	}
	for _, conditions := range [][]Condition{ca.Conditions, cb.Conditions} {
		if len(conditions) != 2 || conditions[1].Field != "marker" || conditions[1].PipeStage != 2 {
			t.Fatalf("selector leaked nested predicate: %+v", conditions)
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
		t.Fatal("JSON changed child outputs")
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
		t.Fatal("JSON changed semantic child outputs")
	}
	for _, configure := range []func(*parseLimits){func(l *parseLimits) { l.maxTokens = 2 }, func(l *parseLimits) { l.maxWork = 1 }, func(l *parseLimits) { l.maxOutputItems = 0 }} {
		limits := defaultParseLimits()
		configure(&limits)
		ea, eb := extractConditionsContext(context.Background(), q, limits), analyzeQueryContext(context.Background(), q, limits)
		if len(ea.Errors) == 0 || len(eb.Errors) == 0 || len(ea.Conditions)+len(eb.Conditions)+len(ea.Aggregations)+len(eb.Aggregations) != 0 || ea.Dataflow != nil || eb.Dataflow != nil {
			t.Fatal("limit returned partial result")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if ea, eb := ExtractConditionsContext(ctx, q), AnalyzeQueryContext(ctx, q); len(ea.Errors) == 0 || len(eb.Errors) == 0 || len(ea.Aggregations)+len(eb.Aggregations) != 0 {
		t.Fatal("cancellation returned partial result")
	}
	q = `index=web | chart agg=sum(eval(bytes` + strings.Repeat(`+bytes`, 1000) + `)) AS selected count OVER host BY user`
	limits := defaultParseLimits()
	limits.maxWork = 100
	if ea, eb := extractConditionsContext(context.Background(), q, limits), analyzeQueryContext(context.Background(), q, limits); len(ea.Errors) == 0 || len(eb.Errors) == 0 || len(ea.Aggregations)+len(eb.Aggregations) != 0 {
		t.Fatal("large selector escaped work budget")
	}
}

func TestChartAggregatorKeepsAdjacentRealOutputs(t *testing.T) {
	for _, command := range []string{`chart agg=count eval(sum(bytes)/count) AS ratio BY host`, `chart agg=count AS selected (sum(bytes)/count) AS ratio BY host`, `chart agg=count() (sum(bytes)/count) AS ratio BY host`, `chart agg=sum(bytes) AS selected (sum(bytes)/count) AS ratio BY host`, `chart agg=sum(bytes) AS selected sparkline(sum(bytes),1h) AS ratio BY host`} {
		t.Run(command, func(t *testing.T) {
			q := `index=web | ` + command + ` | where marker=1`
			chartAggregationNative(t, q)
			a, b := ExtractConditions(q), AnalyzeQuery(q)
			if len(a.Errors)+len(b.Errors) != 0 || a.ExpressionIncomplete || b.ExpressionIncomplete || len(a.Aggregations) != 1 || len(b.Aggregations) != 1 || a.Aggregations[0].Column != "ratio" || b.Aggregations[0].Column != "ratio" {
				t.Fatalf("lost real output: %+v / %+v", a.Aggregations, b.Aggregations)
			}
		})
	}
}

func TestChartDirectOutputsRequireExplicitFields(t *testing.T) {
	for _, command := range []string{`chart sum BY host`, `chart sum() BY host`, `chart sum AS total BY host`, `chart avg BY host`, `chart count, sum AS total BY host`, `chart sum() AS total`} {
		t.Run(command, func(t *testing.T) {
			q := `index=web | ` + command + ` | where marker=1`
			listener := &chartErrorListener{DefaultErrorListener: antlr.NewDefaultErrorListener()}
			lexer := NewSPLLexer(antlr.NewInputStream(q))
			lexer.RemoveErrorListeners()
			lexer.AddErrorListener(listener)
			parser := NewSPLParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
			parser.RemoveErrorListeners()
			parser.AddErrorListener(listener)
			parser.Root()
			if listener.errors == 0 || parser.GetTokenStream().LA(1) != antlr.TokenEOF {
				t.Fatalf("invalid direct output accepted: errors=%d", listener.errors)
			}
			a, b := ExtractConditions(q), AnalyzeQuery(q)
			if len(a.Errors) == 0 && !a.ExpressionIncomplete || len(b.Errors) == 0 && !b.ExpressionIncomplete {
				t.Fatal("fieldless non-count output certified")
			}
		})
	}
	for _, command := range []string{`chart count BY host`, `chart c AS events BY host`, `chart count() AS events`, `chart sum(*) AS total BY host`, `chart sum(bytes) BY host`, `chart sum(eval(status=200)) BY host`, `chart count, sum(bytes) AS total BY host`, `stats sum BY host`, `eventstats sum BY host`, `streamstats sum BY host`} {
		t.Run(command, func(t *testing.T) {
			q := `index=web | ` + command + ` | where marker=1`
			chartAggregationNative(t, q)
			a, b := ExtractConditions(q), AnalyzeQuery(q)
			if len(a.Errors)+len(b.Errors) != 0 || a.ExpressionIncomplete || b.ExpressionIncomplete {
				t.Fatalf("valid explicit/count/shared stats output rejected: %+v / %+v", a.Errors, b.Errors)
			}
		})
	}
}

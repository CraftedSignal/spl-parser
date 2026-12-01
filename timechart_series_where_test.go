package spl

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

// SPL1's timechart where-clause selects series, independently of the where
// command: https://help.splunk.com/en/splunk-enterprise/spl-search-reference/10.4/search-commands/timechart
func TestTimechartSeriesWherePublicAPIs(t *testing.T) {
	for _, selector := range []string{`count > 100`, `sum>100`, `min < -1.5`, `max < .5`, `max in top5`, `min notin bottom5`, `SuM NoTiN BoTtOm10`, `max(bytes) in top5`, `max('π field') > 10`, `count(bytes) > +1`, `count() > 100`} {
		t.Run(selector, func(t *testing.T) {
			stage := `timechart span=1h count BY source useother=f WHERE ` + selector
			q := `index=main | ` + stage + ` | where count > 2`
			a, b := ExtractConditionsContext(context.Background(), q), AnalyzeQueryContext(context.Background(), q)
			baseline := `index=main | timechart span=1h count BY source useother=f | where count > 2`
			plain, semanticPlain := ExtractConditions(baseline), AnalyzeQuery(baseline)
			if !reflect.DeepEqual(a.Expression, plain.Expression) || !reflect.DeepEqual(b.Expression, semanticPlain.Expression) {
				t.Fatal("series selector changed the row-predicate expression")
			}
			check := func(api string, errors []string, incomplete bool, flow *QueryDataflow, conditions []Condition, aggregations []Aggregation) {
				t.Helper()
				if len(errors) != 0 || incomplete || flow == nil || flow.Complete || len(flow.Stages) != 3 || len(conditions) != 2 || len(aggregations) != 1 {
					t.Fatalf("%s errors=%v incomplete=%v flow=%+v conditions=%+v aggregations=%+v", api, errors, incomplete, flow, conditions, aggregations)
				}
				if strings.TrimSpace(flow.Stages[1].Source) != stage || flow.Stages[1].Command != "timechart" || flow.Stages[1].Effect != "opaque" || conditions[1].Field != "count" || conditions[1].Value != "2" || conditions[1].StageID != flow.Stages[2].ID || conditions[1].FieldBinding == nil || conditions[1].FieldBinding.Kind != "unknown" || aggregations[0].Function != "count" {
					t.Fatalf("%s selector escaped its stage: %+v %+v %+v", api, flow.Stages, conditions, aggregations)
				}
			}
			check("extract", a.Errors, a.ExpressionIncomplete, a.Dataflow, a.Conditions, a.Aggregations)
			check("analyze", b.Errors, b.ExpressionIncomplete, b.Dataflow, b.Conditions, b.Aggregations)
			raw, err := json.Marshal(a)
			if err != nil {
				t.Fatal(err)
			}
			var aj ParseResult
			if err = json.Unmarshal(raw, &aj); err != nil {
				t.Fatal(err)
			}
			check("extract JSON", aj.Errors, aj.ExpressionIncomplete, aj.Dataflow, aj.Conditions, aj.Aggregations)
			raw, err = json.Marshal(b)
			if err != nil {
				t.Fatal(err)
			}
			var bj SemanticQuery
			if err = json.Unmarshal(raw, &bj); err != nil {
				t.Fatal(err)
			}
			check("analyze JSON", bj.Errors, bj.ExpressionIncomplete, bj.Dataflow, bj.Conditions, bj.Aggregations)
		})
	}
}

func TestTimechartSeriesWhereNestedAndControls(t *testing.T) {
	q := `index=main | append [search index=child | timechart count BY source WHERE max in top5 | where count>2] | where status="ok"`
	a, b := ExtractConditions(q), AnalyzeQuery(q)
	if len(a.Errors)+len(b.Errors) != 0 || len(a.Joins) != 1 || a.Joins[0].Subsearch == nil || len(b.Joins) != 1 || b.Joins[0].Subquery == nil {
		t.Fatalf("nested errors: %+v %+v", a, b)
	}
	c, d := a.Joins[0].Subsearch, b.Joins[0].Subquery
	if c.ExpressionIncomplete || d.ExpressionIncomplete || c.Dataflow == nil || d.Dataflow == nil || c.Dataflow.Complete || d.Dataflow.Complete || len(c.Conditions) != 2 || len(d.Conditions) != 2 || len(c.Aggregations) != 1 || len(d.Aggregations) != 1 || c.Conditions[1].StageID != c.Dataflow.Stages[2].ID {
		t.Fatalf("child ownership: %+v %+v", c, d)
	}
	for _, q := range []string{`index=main | timechart count BY source | where count>100`, `index=main | timechart span=w@w1 count BY source WHERE count>100 | where marker>1`, `index=main | timechart sum(eval(if(log_level=="INFO",1,0))) BY source WHERE sum>100 | where _time>1`} {
		a, b := ExtractConditions(q), AnalyzeQuery(q)
		if len(a.Errors)+len(b.Errors) != 0 || a.ExpressionIncomplete || b.ExpressionIncomplete || len(a.Conditions) != 2 || len(b.Conditions) != 2 {
			t.Fatalf("control: %s %+v %+v", q, a, b)
		}
	}
	q = `index=main | search message="WHERE max in top5" | where status=1`
	a, b = ExtractConditions(q), AnalyzeQuery(q)
	if len(a.Errors)+len(b.Errors) != 0 || a.ExpressionIncomplete || b.ExpressionIncomplete || len(a.Conditions) != 3 || len(b.Conditions) != 3 {
		t.Fatal("literal control changed")
	}
}

func TestTimechartSeriesWhereUnsupportedAndMalformed(t *testing.T) {
	for _, stage := range []string{`timechart count WHERE count>1`, `timechart count BY source WHERE count >= 1`, `timechart count BY source WHERE count >`, `timechart count BY source WHERE count > 1 AND host="x"`, `timechart count BY source WHERE max in top`, `timechart count BY source WHERE max in top5junk`, `timechart count BY source WHERE max in top 5`, `timechart count BY source WHERE max not in top5`, `timechart count BY source WHERE bogus>1`, `timechart count BY source WHERE max("") >1`, `timechart count BY source WHERE max(bytes*) in top5`, `timechart count BY source WHERE avg(bytes)>1`, `timechart count BY source WHERE min()>1`, `timechart count BY source WHERE max AS fake >1`, `timechart count BY source WHERE max in "top5"`, `timechart count BY source WHERE max in top5*`, `timechart count BY source WHERE count > 1e3`} {
		q := `index=main | ` + stage + ` | where count>2`
		a, b := ExtractConditions(q), AnalyzeQuery(q)
		if len(a.Errors) == 0 && !a.ExpressionIncomplete || len(b.Errors) == 0 && !b.ExpressionIncomplete {
			t.Fatalf("unsupported certified: %s %+v %+v", stage, a, b)
		}
	}
}

func TestTimechartSeriesWhereJoinAndTrivia(t *testing.T) {
	stage := "timechart count BY source WHERE max\n in top5"
	q := `index=main | join key [search index=child | ` + stage + ` | where count>2] | where status="ok"`
	a, b := ExtractConditions(q), AnalyzeQuery(q)
	if len(a.Errors)+len(b.Errors) != 0 || len(a.Joins) != 1 || a.Joins[0].Subsearch == nil || len(b.Joins) != 1 || b.Joins[0].Subquery == nil {
		t.Fatalf("join: %+v %+v", a, b)
	}
	c, d := a.Joins[0].Subsearch, b.Joins[0].Subquery
	if c.ExpressionIncomplete || d.ExpressionIncomplete || c.Dataflow == nil || d.Dataflow == nil || strings.TrimSpace(c.Dataflow.Stages[1].Source) != stage || strings.TrimSpace(d.Dataflow.Stages[1].Source) != stage || len(c.Conditions) != 2 || len(d.Conditions) != 2 || len(c.Aggregations) != 1 || len(d.Aggregations) != 1 {
		t.Fatalf("child selector source/ownership: %+v %+v", c, d)
	}
}

func TestTimechartSeriesRankChargesWork(t *testing.T) {
	lexer := NewSPLLexer(antlr.NewInputStream("top" + strings.Repeat("9", 100)))
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	stream.Fill()
	limits := defaultParseLimits()
	limits.maxWork = 3
	budget, cancel := newParseBudget(context.Background(), limits)
	defer cancel()
	parser := NewSPLParser(&budgetTokenStream{CommonTokenStream: stream, budget: budget})
	var recovered any
	func() { defer func() { recovered = recover() }(); isTimechartSeriesRank(parser) }()
	if _, ok := recovered.(budgetAbort); !ok {
		t.Fatalf("rank recognition escaped work budget: %v", recovered)
	}
}

// Existing generated getters retain their signatures and output-function role.
var _ func(*TimechartCommandContext) []IStatsFunctionContext = (*TimechartCommandContext).AllStatsFunction
var _ func(*TimechartCommandContext) IFieldNameContext = (*TimechartCommandContext).FieldName

func TestTimechartSeriesWhereGeneratedAccessors(t *testing.T) {
	lexer := NewSPLLexer(antlr.NewInputStream(`timechart count BY source WHERE max(bytes) in top5`))
	parser := NewSPLParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
	stage := parser.TimechartCommand()
	if len(stage.AllStatsFunction()) != 1 || stage.FieldName() == nil || stage.FieldName().GetText() != "source" || stage.TimechartSeriesWhere() == nil {
		t.Fatalf("generated accessor roles changed: %+v", stage)
	}
}

func TestTimechartSeriesWhereLimits(t *testing.T) {
	q := `index=main | timechart count BY source WHERE max in top5 | where count>2`
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	a, b := ExtractConditionsContext(ctx, q), AnalyzeQueryContext(ctx, q)
	if len(a.Errors) == 0 || len(b.Errors) == 0 || len(a.Conditions)+len(b.Conditions) != 0 || a.Dataflow != nil || b.Dataflow != nil {
		t.Fatal("cancellation returned partial results")
	}
	for _, configure := range []func(*parseLimits){func(l *parseLimits) { l.maxTokens = 2 }, func(l *parseLimits) { l.maxWork = 1 }, func(l *parseLimits) { l.maxOutputItems = 0 }} {
		l := defaultParseLimits()
		configure(&l)
		a, b := extractConditionsContext(context.Background(), q, l), analyzeQueryContext(context.Background(), q, l)
		if len(a.Errors) == 0 || len(b.Errors) == 0 || len(a.Conditions)+len(b.Conditions) != 0 || a.Dataflow != nil || b.Dataflow != nil {
			t.Fatal("limit returned partial results")
		}
	}
}

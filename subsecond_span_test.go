package spl

import (
	"context"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

// The chart, timechart and bin references explicitly prohibit span=1000ms:
// https://help.splunk.com/en/splunk-enterprise/search/spl-search-reference/9.4/search-commands/chart#Subsecond_bin_time_spans
// https://help.splunk.com/en/splunk-enterprise/search/spl-search-reference/9.4/search-commands/timechart#Subsecond_bin_time_spans
// https://help.splunk.com/en/splunk-enterprise/search/spl-search-reference/9.4/search-commands/bin#Subsecond_bin_time_spans
// Sparkline's span-length references chart's span options. Divisibility wording
// is not used to invent a broader rejection policy here.
func TestSubsecondSpanRejectsDocumentedOneSecondMilliseconds(t *testing.T) {
	for _, command := range []string{
		`chart sparkline(count,1000ms) BY host`,
		`chart count BY _time span=1000ms`,
		`chart count OVER host BY _time span=1000ms`,
		`timechart span=1000ms count`,
		`timechart count BY _time span=1000ms`,
		`bin _time span=1000ms`,
		`bucket span=1000ms _time`,
		`bin _time span=0001000ms`,
	} {
		t.Run(command, func(t *testing.T) {
			query := `index=web | ` + command + ` | where marker=1`
			listener := &chartErrorListener{DefaultErrorListener: antlr.NewDefaultErrorListener()}
			lexer := NewSPLLexer(antlr.NewInputStream(query))
			lexer.RemoveErrorListeners()
			lexer.AddErrorListener(listener)
			parser := NewSPLParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
			parser.RemoveErrorListeners()
			parser.AddErrorListener(listener)
			parser.Root()
			if listener.errors == 0 || parser.GetTokenStream().LA(1) != antlr.TokenEOF {
				t.Fatalf("invalid span accepted: errors=%d", listener.errors)
			}
			a, b := ExtractConditions(query), AnalyzeQuery(query)
			if len(a.Errors) == 0 && !a.ExpressionIncomplete || len(b.Errors) == 0 && !b.ExpressionIncomplete {
				t.Fatal("invalid span certified")
			}
			for _, conditions := range [][]Condition{a.Conditions, b.Conditions} {
				marker := false
				for _, c := range conditions {
					if c.Field == "marker" && c.PipeStage == 2 {
						marker = true
					}
				}
				if !marker {
					t.Fatalf("lost trailing predicate: %+v", conditions)
				}
			}
		})
	}
}

func TestSubsecondSpanNestedOwnershipAndLimits(t *testing.T) {
	query := `index=parent | append [search index=child | timechart span=1000ms count | where marker=1] | where outer=2`
	a, b := ExtractConditions(query), AnalyzeQuery(query)
	if len(a.Joins) != 1 || len(b.Joins) != 1 || a.Joins[0].Subsearch == nil || b.Joins[0].Subquery == nil {
		t.Fatal("lost nested query")
	}
	childA, childB := a.Joins[0].Subsearch, b.Joins[0].Subquery
	if len(childA.Errors) == 0 && !childA.ExpressionIncomplete || len(childB.Errors) == 0 && !childB.ExpressionIncomplete {
		t.Fatal("nested invalid span certified")
	}
	query = `index=web | timechart span=` + strings.Repeat("0", 4096) + `1000ms count`
	limits := defaultParseLimits()
	limits.maxWork = 100
	ea, eb := extractConditionsContext(context.Background(), query, limits), analyzeQueryContext(context.Background(), query, limits)
	if len(ea.Errors) == 0 || len(eb.Errors) == 0 || len(ea.Conditions)+len(eb.Conditions)+len(ea.Aggregations)+len(eb.Aggregations) != 0 || ea.Dataflow != nil || eb.Dataflow != nil {
		t.Fatal("bounded parse published partial metadata")
	}
}

func TestSubsecondSpanPreservesValidAndUnrelatedContexts(t *testing.T) {
	for _, command := range []string{
		`chart sparkline(count,500ms) BY host`, `chart sparkline(count,1s) BY host`,
		`chart count BY _time span=500ms`, `chart count BY _time span=1s`,
		`timechart span=500ms count`, `timechart span=1s count`,
		`bin _time span=500ms`, `bucket _time span=1s`,
		`bin size span=1000`, `chart count BY size span=2log10`,
		`timechart span=+1w@w1 count`,
		`bin _time aligntime=1000ms`, `timechart minspan=1000ms count`,
		`search span=1000ms`, `where duration=1000ms`,
	} {
		t.Run(command, func(t *testing.T) {
			query := `index=web | ` + command + ` | where marker=1`
			chartAggregationNative(t, query)
			a, b := ExtractConditions(query), AnalyzeQuery(query)
			if len(a.Errors)+len(b.Errors) > 0 || a.ExpressionIncomplete || b.ExpressionIncomplete {
				t.Fatalf("control rejected: %v / %v", a.Errors, b.Errors)
			}
		})
	}
	// Lexical TIME_SPAN identity remains available outside bin-span validation.
	lexer := NewSPLLexer(antlr.NewInputStream(`1000ms`))
	token := lexer.NextToken()
	if token.GetTokenType() != SPLLexerTIME_SPAN || !strings.EqualFold(token.GetText(), `1000ms`) {
		t.Fatal("changed span tokenization")
	}
}

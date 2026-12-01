package spl

import (
	"reflect"
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

func TestChartOptionsStructural(t *testing.T) {
	for _, command := range []string{
		`chart limit=0 count OVER host BY status`,
		`chart cont=false format="$AGG$:$VAL$" sep=":" limit=bottom 5 agg=avg(bytes) count OVER host BY status`,
		`chart count BY host span=10`,
		`chart count BY host bins=10 span=log2 start=-10 end=100 status usenull=f useother=true nullstr=0 otherstr="rest" WHERE max(bytes) in top5 dedup_splitvals=true`,
		`chart count OVER host span=1h aligntime=@d+3h BY status span=2log10`,
		`chart count AS limit BY "host" "status"`,
		`chart count OVER host BY status WHERE avg(bytes)>1`,
	} {
		t.Run(command, func(t *testing.T) {
			query := `index=web | ` + command
			lexer := NewSPLLexer(antlr.NewInputStream(query))
			parser := NewSPLParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
			listener := &chartErrorListener{DefaultErrorListener: antlr.NewDefaultErrorListener()}
			parser.RemoveErrorListeners()
			parser.AddErrorListener(listener)
			parser.Root()
			if listener.errors != 0 || parser.GetTokenStream().LA(1) != antlr.TokenEOF {
				t.Fatalf("native chart parse failed")
			}
			a, b := ExtractConditions(query), AnalyzeQuery(query)
			if len(a.Errors)+len(b.Errors) != 0 || a.ExpressionIncomplete || b.ExpressionIncomplete {
				t.Fatalf("incomplete: %+v / %+v", a.Errors, b.Errors)
			}
			want := []string{"host", "status"}
			if command == `chart count BY host span=10` {
				want = []string{"host"}
			}
			if !reflect.DeepEqual(a.GroupByFields, want) || !reflect.DeepEqual(b.GroupByFields, want) {
				t.Fatalf("groups %v / %v", a.GroupByFields, b.GroupByFields)
			}
			if len(a.Aggregations) != 1 || len(b.Aggregations) != 1 || a.Aggregations[0].Function != "count" || b.Aggregations[0].Function != "count" {
				t.Fatalf("aggregations %+v / %+v", a.Aggregations, b.Aggregations)
			}
			if len(a.Conditions) != 1 || len(b.Conditions) != 1 || a.Conditions[0].Field != "index" {
				t.Fatalf("phantom predicates %+v / %+v", a.Conditions, b.Conditions)
			}
		})
	}
}

type chartErrorListener struct {
	*antlr.DefaultErrorListener
	errors int
}

func (l *chartErrorListener) SyntaxError(_ antlr.Recognizer, _ interface{}, _, _ int, _ string, _ antlr.RecognitionException) {
	l.errors++
}

func TestChartOptionsMalformed(t *testing.T) {
	for _, command := range []string{`chart limit=nope count BY host`, `chart limit=topbottom5 count BY host`, `chart cont=maybe count BY host`, `chart foo=1 count BY host`, `chart count BY host bins=bogus`, `chart count BY host bins=1.5`, `chart count OVER host BY status useother=maybe`, `chart count OVER host BY status limit=`, `chart count BY host OVER status`, `chart sep=count 2 count OVER host BY status`, `chart count BY host span=bogus`, `chart count BY host aligntime=bogus`} {
		t.Run(command, func(t *testing.T) {
			q := `index=web | ` + command
			a, b := ExtractConditions(q), AnalyzeQuery(q)
			if !a.ExpressionIncomplete || !b.ExpressionIncomplete {
				t.Fatalf("malformed certified complete: %+v / %+v", a, b)
			}
			for _, stage := range ClassifyPipelineStages(q) {
				if stage.CommandType == "chart" {
					t.Fatalf("malformed chart classified: %+v", stage)
				}
			}
		})
	}
}

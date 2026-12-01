package spl

import (
	"context"
	"reflect"
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

func TestTransactionOptionalGroupingFields(t *testing.T) {
	for _, tc := range []struct {
		stage  string
		groups []string
	}{
		{`transaction endswith=eval(first!=last)`, nil},
		{`transaction startswith=(username=foobar)`, nil},
		{`transaction startswith=(name="foo bar")`, nil},
		{`transaction startswith=((username=foobar OR username=baz) AND NOT action=logout) endswith=(action=logout)`, nil},
		{`transaction maxspan=-1 maxpause=-1 maxevents=-1`, nil},
		{`transaction maxspan=-30s maxpause=-1m`, nil},
		{`transaction startswith=("login failed" OR NOT action=logout)`, nil},
		{`transaction startswith=EventCode=4624 endswith=EventCode=4634`, nil},
		{`transaction startswith=foo OR bar endswith=logout maxspan=-1`, nil},
		{`transaction startswith=user=x OR user=y endswith=action=logout maxevents=-1`, nil},
		{`transaction startswith=NOT action=logout AND user=x endswith=eval(first!=last)`, nil},
		{`transaction user maxspan=30m maxpause=5m maxevents=100 keepevicted=true`, []string{"user"}},
		{`transaction "maxspan" "endswith" startswith=(username=foobar)`, []string{"maxspan", "endswith"}},
		{`transaction maxspan startswith=(username=foobar)`, []string{"maxspan"}},
		{`transaction maxspan=30s`, nil},
		{`transaction name=web_purchase`, nil},
		{`transaction name=web_purchase match=closest`, nil},
		{`transaction mvlist=field1,field2 maxspan=-1 endswith=(action=logout)`, nil},
		{`transaction user mvlist=field1 field2 maxspan=-1 endswith=(action=logout)`, []string{"user"}},
		{`transaction mvlist="field one",maxspan endswith=(action=logout)`, nil},
		{`transaction user delim="," mvraw=true startswith=(action=login) maxspan=-30s`, []string{"user"}},
		{`transaction connected=false keepevicted=true keeporphans=false maxopenevents=100 maxopentxn=50 mvlist=true nullstr=NULL unifyends=true`, nil},
		{`transaction startswith="login"`, nil},
		{`transaction startswith=(action IN ("login", "start")) endswith=eval(first!=last)`, nil},
		{`transaction startswith=(match(action,"login"))`, nil},
		{`transaction`, nil},
		{`transaction maxspan`, []string{"maxspan"}},
		{`transaction endswith`, []string{"endswith"}},
		{`transaction maxspan endswith=eval(first!=last)`, []string{"maxspan"}},
		{`transaction session_id maxspan=30s`, []string{"session_id"}},
		{`transaction maxspan, endswith maxspan=30s`, []string{"maxspan", "endswith"}},
	} {
		t.Run(tc.stage, func(t *testing.T) {
			query := `index=main | ` + tc.stage + ` | where duration>10 | reverse`
			if errs := transactionNativeErrors(query); len(errs) != 0 {
				t.Fatalf("native Root parse failed: %v", errs)
			}
			stages, err := ClassifyPipelineStagesContext(context.Background(), query)
			if err != nil || len(stages) != 4 {
				t.Fatalf("lost pipeline: stages=%+v err=%v", stages, err)
			}
			if stages[1].OriginalText != tc.stage || stages[1].CommandType != "transaction" {
				t.Fatalf("authored transaction lost: %+v", stages[1])
			}
			parsed, analyzed := ExtractConditions(query), AnalyzeQuery(query)
			if len(parsed.Errors) != 0 || len(analyzed.Errors) != 0 || parsed.ExpressionIncomplete || analyzed.ExpressionIncomplete {
				t.Fatalf("parse incomplete: extract errors=%v incomplete=%v; analyze errors=%v incomplete=%v", parsed.Errors, parsed.ExpressionIncomplete, analyzed.Errors, analyzed.ExpressionIncomplete)
			}
			if !reflect.DeepEqual(analyzed.GroupByFields, tc.groups) {
				t.Errorf("analyzer grouping fields=%v want %v", analyzed.GroupByFields, tc.groups)
			}
			if !reflect.DeepEqual(parsed.GroupByFields, tc.groups) {
				t.Errorf("grouping fields=%v want %v", parsed.GroupByFields, tc.groups)
			}
			for name, result := range map[string]struct {
				conditions []Condition
				flow       *QueryDataflow
			}{"extract": {parsed.Conditions, parsed.Dataflow}, "analyze": {analyzed.Conditions, analyzed.Dataflow}} {
				if len(result.conditions) != 2 || !hasConditionField(result.conditions, "index") || !hasConditionField(result.conditions, "duration") {
					t.Errorf("%s lost downstream filter or invented option predicate: %+v", name, result.conditions)
				}
				for _, condition := range result.conditions {
					if condition.Field == "duration" && condition.LogicalOp != "AND" {
						t.Errorf("%s transaction option leaked logical state: %+v", name, condition)
					}
				}
				if result.flow == nil || result.flow.Complete || len(result.flow.Stages) != 4 || result.flow.Stages[1].Effect != "opaque" || len(result.flow.Stages[1].BindingIDs) != 0 {
					t.Errorf("%s transaction must remain opaque: %+v", name, result.flow)
				}
			}
		})
	}
}

func TestTransactionMalformedOrUnsupportedOptionValuesRemainIncomplete(t *testing.T) {
	for _, option := range []string{
		`startswith=`,
		`startswith=()`,
		`startswith=(username=)`,
		`startswith=(username=foobar`,
		`startswith=(username=foobar OR)`,
		`maxevents=-`,
		`startswith=user=x action=login maxspan=30s`,
		`startswith=user=x action=login futureoption=1`,
		`futureoption=1`,
		`mvlist=field1 field2 futureoption=1`,
		`mvlist=field1, maxspan=30s`,
	} {
		t.Run(option, func(t *testing.T) {
			query := `index=main | transaction user ` + option + ` | where duration>10 | reverse`
			if errs := transactionNativeErrors(query); len(errs) == 0 {
				t.Fatal("malformed or unsupported option accepted by native Root")
			}
			parsed, analyzed := ExtractConditions(query), AnalyzeQuery(query)
			if !parsed.ExpressionIncomplete || !analyzed.ExpressionIncomplete {
				t.Fatalf("malformed or unsupported options reported complete: extract=%+v analyze=%+v", parsed, analyzed)
			}
			if parsed.Dataflow != nil || analyzed.Dataflow != nil {
				t.Fatal("malformed option created dataflow")
			}
		})
	}
}

// Exercise the authored input directly, without portable normalization/recovery.
func transactionNativeErrors(query string) []string {
	listener := &errorListener{}
	lexer := NewSPLLexer(antlr.NewInputStream(query))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(listener)
	tokens := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	parser := NewSPLParser(tokens)
	parser.RemoveErrorListeners()
	parser.AddErrorListener(listener)
	root := parser.Root()
	if root.EOF() == nil || tokens.LA(1) != antlr.TokenEOF {
		return append(listener.errors, "native Root did not reach EOF")
	}
	return listener.errors
}

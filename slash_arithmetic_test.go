package spl

import (
	"context"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

// Eval division is arithmetic regardless of whether operands have spaces.
// https://help.splunk.com/en/splunk-enterprise/spl-search-reference/10.6/search-commands/eval
func TestDivisionChainIsNotRestPath(t *testing.T) {
	for _, expression := range []string{`x=a/b/c`, `x=a/b/c-d`, `x=a/b/c/d`, `a/b/c>x`, `x=a /b/c`, `x=a/b /c`, `x=a/b/c*2`, `x=a/b/-c`, `x=pow(a/b/c,2)`, `x=a/from/where`, `x=a/foo/bar-2`, `x=a/foo/bar%20`, `x=a/foo/--bar`, `x=a/foo/bar*2`, `x=a/foo/bar(1)`, `x=a/foo/bar(c=1)`, `x=a/foo/bar(c+d)`, `x=a/foo/bar (1)`, `x=a/foo/abs(1)`, `x=a/foo/bar(1)/d/e`, `x=a/foo/bar(1)/d/e(2)`} {
		t.Run(expression, func(t *testing.T) {
			query := "| where " + expression
			for name, r := range map[string]*ParseResult{"extract": ExtractConditions(query), "extract-context": ExtractConditionsContext(context.Background(), query)} {
				if len(r.Errors) > 0 || r.ExpressionIncomplete || len(r.Conditions) != 0 || r.Expression == nil || r.Expression.Scalar == nil || r.Expression.Scalar.Expression != expression {
					t.Errorf("%s split division: %+v", name, r)
				}
			}
			for name, r := range map[string]*SemanticQuery{"analyze": AnalyzeQuery(query), "analyze-context": AnalyzeQueryContext(context.Background(), query)} {
				if len(r.Errors) > 0 || r.ExpressionIncomplete || len(r.Conditions) != 0 || r.Expression == nil || r.Expression.Scalar == nil || r.Expression.Scalar.Expression != expression {
					t.Errorf("%s split division: %+v", name, r)
				}
			}
		})
	}
}

func TestContextualRestPathsPreserveNativeBoundaries(t *testing.T) {
	for _, path := range []string{`/services/search/jobs`, `/servicesNS/-/-/saved/searches`, `/services/admin/inputstatus/ModularInputs:modular%20input%20commands`, `/services/by/and/or`} {
		query := "```é```\n| rest " + path + " count=0 splunk_server=local | where marker=1"
		lexer := NewSPLLexer(antlr.NewInputStream(query))
		listener := &errorListener{}
		lexer.RemoveErrorListeners()
		lexer.AddErrorListener(listener)
		parser := NewSPLParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
		parser.RemoveErrorListeners()
		parser.AddErrorListener(listener)
		root := parser.Root()
		if len(listener.errors) > 0 {
			t.Fatalf("native path %q: %v", path, listener.errors)
		}
		rest := root.Query().AllPipelineStage()[0].RestCommand()
		if rest == nil || len(rest.AllRestArg()) != 3 || rest.RestArg(0).REST_PATH() == nil || rest.RestArg(0).REST_PATH().GetText() != path {
			t.Fatalf("path/options boundary %q: %+v", path, rest)
		}
		native := rest.RestArg(0).REST_PATH()
		runes := []rune(query)
		if string(runes[native.GetSymbol().GetStart():native.GetSymbol().GetStop()+1]) != path {
			t.Fatalf("Unicode source offsets lost: %q", path)
		}
		stages := ClassifyPipelineStages(query)
		if len(stages) != 2 || stages[0].OriginalText != "rest "+path+" count=0 splunk_server=local" {
			t.Fatalf("stage path source lost: %+v", stages)
		}
	}
}

func TestSearchPathWhitespaceAndQuotesRemainDistinct(t *testing.T) {
	for _, query := range []string{`search /var/log/* /etc/syslog/* marker=1`, `search /var/log/* ` + "```gap\n" + ` /etc/syslog/* marker=1`, `search "/var/log/*" marker=1`} {
		assertNativeParse(t, query, "search")
		r := ExtractConditions(query)
		if len(r.Errors) > 0 || r.ExpressionIncomplete {
			t.Fatalf("path separation: %+v", r)
		}
		assertHasCondition(t, r.Conditions, ExpectedCondition{Field: "marker", Value: "1"})
	}
	for _, query := range []string{`search /var/ log`, `search /var/ ` + "```gap\n" + ` log`} {
		if ClassifyPipelineStages(query) != nil {
			t.Fatalf("joined path across whitespace/comment: %q", query)
		}
	}
}

func TestDivisionPathsAcrossPipelineContexts(t *testing.T) {
	for _, query := range []string{
		`search index=x | eval ratio=a/b/c | where marker=1`,
		`search index=x | stats max(eval(a/b/c)) AS ratio | where marker=1`,
		`search index=x | head a/b/c<5 keeplast=true | where marker=1`,
		`search index=x | append [search index=y | where x=a/b/c] | where marker=1`,
	} {
		r := ExtractConditions(query)
		if len(r.Errors) > 0 || r.ExpressionIncomplete {
			t.Fatalf("division pipeline: %q %+v", query, r)
		}
		assertHasCondition(t, r.Conditions, ExpectedCondition{Field: "marker", Value: "1"})
	}
}

func TestContextualPathsUseTokenBudget(t *testing.T) {
	limits := defaultParseLimits()
	limits.maxTokens = 3
	r := extractConditionsContext(context.Background(), `search /services/search/jobs marker=1`, limits)
	if len(r.Conditions) != 0 || len(r.Errors) == 0 || !strings.Contains(r.Errors[0], "token") {
		t.Fatalf("path token budget emitted partial output: %+v", r)
	}
}

// Keep the previous generated context accessors available to downstream code.
var _ interface{ REST_PATH() antlr.TerminalNode } = (*RestArgContext)(nil)
var _ interface{ REST_PATH() antlr.TerminalNode } = (*BareWordContext)(nil)

func TestLegacyPathLexerOffsets(t *testing.T) {
	const query = `x=a/b/c`
	lexer := NewSPLLexer(antlr.NewInputStream(query))
	paths := 0
	for token := lexer.NextToken(); token.GetTokenType() != antlr.TokenEOF; token = lexer.NextToken() {
		if token.GetTokenType() == SPLLexerREST_PATH {
			paths++
			if token.GetText() != `/b/c` {
				t.Fatalf("legacy path token changed: %s", token.GetText())
			}
		}
		if string([]rune(query)[token.GetStart():token.GetStop()+1]) != token.GetText() {
			t.Fatalf("token source positions lost: %+v", token)
		}
	}
	if paths != 1 {
		t.Fatalf("legacy lexer path behavior changed: %d", paths)
	}
}

func TestArithmeticPathSuffixRejectsNonExpressions(t *testing.T) {
	for _, expression := range []string{`x=a/foo/*`, `x=a/foo/bar*`, `x=a/foo/bar:thing`, `x=a/foo/AND`, `x=a/foo/1d`, `x=a/foo/0x10`, `x=a/foo/3(1)`, `x=a/foo/where(1)`, `x=a/foo/match()`} {
		query := "| where " + expression
		r := ExtractConditions(query)
		if r.Expression != nil || (len(r.Errors) == 0 && !r.ExpressionIncomplete) {
			t.Fatalf("non-arithmetic path certified %q: %+v", expression, r)
		}
		s := AnalyzeQuery(query)
		if s.Expression != nil || (len(s.Errors) == 0 && !s.ExpressionIncomplete) {
			t.Fatalf("semantic non-arithmetic path certified %q: %+v", expression, s)
		}
	}
}

func TestArithmeticPathValidationCachesAndSharesBudget(t *testing.T) {
	limits := defaultParseLimits()
	budget, cancel := newParseBudget(context.Background(), limits)
	defer cancel()
	stream := preflight(strings.Repeat("/field", 64), budget, true, &errorListener{})
	bounded := &budgetTokenStream{CommonTokenStream: stream, budget: budget}
	before := budget.work
	if !validArithmeticPathSuffix(bounded) {
		t.Fatal("valid chain rejected")
	}
	first := budget.work - before
	before = budget.work
	if !validArithmeticPathSuffix(bounded) {
		t.Fatal("cached valid chain rejected")
	}
	if repeated := budget.work - before; repeated >= first/4 {
		t.Fatalf("repeated prediction rescanned suffix: first=%d repeated=%d", first, repeated)
	}
	limits.maxWork = 20
	boundedBudget, stop := newParseBudget(context.Background(), limits)
	defer stop()
	defer func() {
		failure := recover()
		if failure == nil || !strings.Contains(parseFailure(failure).Error(), "work budget") {
			t.Errorf("suffix scan did not share work limit: %v", failure)
		}
	}()
	validateArithmeticPathText(strings.Repeat("/field", 64), boundedBudget, false, false)
}

func TestArithmeticSuffixCannotCertifyGluedOperands(t *testing.T) {
	for _, prefix := range []string{`x=a/foo/bar(1)`, `x=a/foo/2`} {
		for _, tail := range []string{`(2)`, `"z"`, `'z'`, `next`, `2`, `[0]`, `[search a=1]`, `(c=1)`, `(x+y)`, `(abs(c))`, `(2)(3)`, `"z"(2)`, `'z'"q"`} {
			if prefix == `x=a/foo/2` && tail == `2` {
				continue
			}
			query := "| where " + prefix + tail
			r := ExtractConditions(query)
			if r.Expression != nil || (len(r.Errors) == 0 && !r.ExpressionIncomplete) {
				t.Errorf("glued suffix certified %q: %+v", query, r)
			}
			s := AnalyzeQuery(query)
			if s.Expression != nil || (len(s.Errors) == 0 && !s.ExpressionIncomplete) {
				t.Errorf("semantic glued suffix certified %q: %+v", query, s)
			}
		}
	}
	for _, tail := range []string{`"z"`, `'z'`, `[0]`} {
		query := `| where x=a/foo/bar` + tail
		r := ExtractConditions(query)
		if r.Expression != nil || (len(r.Errors) == 0 && !r.ExpressionIncomplete) {
			t.Errorf("glued field suffix certified %q: %+v", query, r)
		}
	}
}

func TestArithmeticSuffixPreservesSeparatedOperandsAndOperators(t *testing.T) {
	for _, query := range []string{
		`| where x=a/foo/bar(1) (2)`, `| where x=a/foo/bar(1) "z"`, `| where x=a/foo/bar(1) AND c=1`,
		`| where x=a/foo/bar(1)AND c=1`, "| where x=a/foo/bar(1)```gap\n(2)",
	} {
		r := ExtractConditions(query)
		if len(r.Errors) > 0 || r.ExpressionIncomplete || r.Expression == nil {
			t.Errorf("valid boundary rejected %q: %+v", query, r)
		}
	}
	for _, tail := range []string{`+2`, `-2`, `*2`, `/c`, `%2`} {
		expression := `x=a/foo/bar(1)` + tail
		r := ExtractConditions("| where " + expression)
		if len(r.Errors) > 0 || r.ExpressionIncomplete || r.Expression == nil || r.Expression.Scalar == nil || r.Expression.Scalar.Expression != expression {
			t.Errorf("operator suffix split %q: %+v", expression, r)
		}
	}
}

func TestArithmeticPathCertificationIsScopedToContainingExpression(t *testing.T) {
	for _, expression := range []string{
		`x=abs(a/foo/bar(1))(2)`, `(x=a/foo/bar(1))(2)`, `"z"x=a/foo/bar`,
		`x=if(a=1(b=2),a/foo/bar,0)`, `x=if(a/foo/bar,1,0)(2)`,
	} {
		query := "| where " + expression
		for name, r := range map[string]*ParseResult{"extract": ExtractConditions(query), "context": ExtractConditionsContext(context.Background(), query)} {
			if r.Expression != nil || (len(r.Errors) == 0 && !r.ExpressionIncomplete) {
				t.Errorf("%s certified glued expression %q: %+v", name, expression, r)
			}
		}
		if r := AnalyzeQuery(query); r.Expression != nil || (len(r.Errors) == 0 && !r.ExpressionIncomplete) {
			t.Errorf("analyze certified %q: %+v", expression, r)
		}
	}
	// Preserve legacy implicit conjunction syntax when no new suffix occurs.
	for _, expression := range []string{`x=bar(1)(2)`, `(x=1)(y=2)`, `x="a""b"`, `x=if(a=1 b=2,1,0)`, `(x=1)AND(y=2)`} {
		if r := ExtractConditions("| where " + expression); len(r.Errors) != 0 || r.ExpressionIncomplete || r.Expression == nil {
			t.Errorf("legacy expression changed %q: %+v", expression, r)
		}
	}
}

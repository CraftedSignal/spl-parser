package spl

import (
	"context"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

// Splunk documents wildcard characters inside unquoted field values, even
// though punctuation/index segmentation can make some such searches expensive.
// https://help.splunk.com/en/splunk-cloud-platform/search/search-manual/10.4.2604/search-primer/wildcards
func TestMiddleWildcardIsOneSearchPredicate(t *testing.T) {
	for _, pattern := range []string{`foo*bar`, `*foo*bar*`, `foo*bar*baz`, `foo*bar.exe`, `prod-*server*`, `12*34`, `foo**bar`} {
		query := "search field=" + pattern
		for name, r := range map[string]*ParseResult{"extract": ExtractConditions(query), "context": ExtractConditionsContext(context.Background(), query)} {
			if len(r.Errors) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 1 || r.Conditions[0].Field != "field" || r.Conditions[0].Value != pattern || r.Conditions[0].RHS == nil || r.Conditions[0].RHS.Source != pattern {
				t.Fatalf("%s split wildcard %q: %+v", name, pattern, r)
			}
		}
		for name, r := range map[string]*SemanticQuery{"analyze": AnalyzeQuery(query), "context": AnalyzeQueryContext(context.Background(), query)} {
			if len(r.Errors) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 1 || r.Conditions[0].Field != "field" || r.Conditions[0].Value != pattern || r.Expression == nil {
				t.Fatalf("%s semantic wildcard loss %q: %+v", name, pattern, r)
			}
		}
	}
}

func TestWildcardValuesRespectSeparateSearchTerms(t *testing.T) {
	for _, query := range []string{`search field=* foo`, `search field=foo* bar`, `search field=*foo* bar`, `search field=foo*bar marker=1`, "search field=* ```gap\nfoo"} {
		r := AnalyzeQuery(query)
		if len(r.Errors) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 2 || r.Expression == nil || r.Expression.Operator != BooleanAnd {
			t.Fatalf("joined separate terms %q: %+v", query, r)
		}
		if r.Conditions[1].Field != "_raw" && r.Conditions[1].Field != "marker" {
			t.Fatalf("lost following predicate %q: %+v", query, r)
		}
	}
	for _, query := range []string{`search field=foo*bar OR marker=1`, `search NOT (field=foo*bar OR marker=1)`} {
		r := AnalyzeQuery(query)
		if len(r.Errors) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 2 || r.Expression == nil || r.Conditions[0].Value != "foo*bar" {
			t.Fatalf("wildcard Boolean branch lost %q: %+v", query, r)
		}
	}
}

func TestWildcardSearchFixPreservesEvalArithmetic(t *testing.T) {
	for _, expression := range []string{`x=a*b*2`, `x=2*3`, `x=a/b/c`, `x=a-2*b`, `x=pow(a*b,2)`} {
		r := ExtractConditions("| where " + expression)
		if len(r.Errors) != 0 || r.ExpressionIncomplete || r.Expression == nil || r.Expression.Scalar == nil || r.Expression.Scalar.Expression != expression {
			t.Fatalf("arithmetic changed %q: %+v", expression, r)
		}
	}
	for _, query := range []string{`search field="foo*bar"`, `index=main | append [search field=foo*bar] | search marker=1`} {
		r := AnalyzeQuery(query)
		if len(r.Errors) != 0 || r.ExpressionIncomplete {
			t.Fatalf("quoted/nested wildcard failed: %+v", r)
		}
	}
}

func TestWildcardLegacyNativeGettersAndLimits(t *testing.T) {
	for _, pattern := range []string{`foo*`, `*foo*`, `*.log`, `foo*$`, `*$`, `*`} {
		lexer := NewSPLLexer(antlr.NewInputStream("search field=" + pattern))
		parser := NewSPLParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
		listener := &errorListener{}
		parser.RemoveErrorListeners()
		parser.AddErrorListener(listener)
		value := parser.Root().Query().PipelineStage(0).SearchCommand().SearchExpression().SearchTerm(0).Condition().Value().WildcardValue()
		if len(listener.errors) != 0 || value == nil || value.GetText() != pattern {
			t.Fatalf("native wildcard %q: %+v %v", pattern, value, listener.errors)
		}
		if (pattern == `foo*` || pattern == `*foo*` || pattern == `foo*$`) && (value.IDENTIFIER() == nil || value.IDENTIFIER().GetText() != "foo") {
			t.Fatalf("native identifier getter changed %q", pattern)
		}
		if pattern == `*.log` && value.DOT() == nil {
			t.Fatal("native DOT getter changed")
		}
		if (pattern == `foo*$` || pattern == `*$`) && value.DOLLAR() == nil {
			t.Fatal("native DOLLAR getter changed")
		}
	}
	pattern := strings.Repeat("a*", 128) + "z"
	r := ExtractConditions("search field=" + pattern)
	if len(r.Errors) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 1 || r.Conditions[0].Value != pattern {
		t.Fatalf("long wildcard: %+v", r)
	}
	limits := defaultParseLimits()
	limits.maxTokens = 8
	bounded := extractConditionsContext(context.Background(), "search field="+pattern, limits)
	if len(bounded.Errors) == 0 || len(bounded.Conditions) != 0 {
		t.Fatalf("token limit ignored: %+v", bounded)
	}
}

func TestWildcardSpanNegationAndUnicodeSource(t *testing.T) {
	for _, query := range []string{`search NOT field=* foo`, `search NOT (field=* foo)`} {
		r := AnalyzeQuery(query)
		if len(r.Errors) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 2 || !r.Conditions[0].Negated || r.Conditions[1].Negated != (query == `search NOT (field=* foo)`) {
			t.Fatalf("wrong whitespace/NOT scope %q: %+v", query, r)
		}
	}
	r := AnalyzeQuery(`search "é" field=foo*bar`)
	if len(r.Errors) != 0 || r.ExpressionIncomplete || len(r.Conditions) != 2 || r.Conditions[1].Field != "field" || r.Conditions[1].RHS == nil || r.Conditions[1].RHS.Source != "foo*bar" {
		t.Fatalf("Unicode source span: %+v", r)
	}
	// These native syntax forms remain explicitly incomplete; span joining must
	// not certify an otherwise unparsed expression.
	for _, query := range []string{`search field=*foo-bar*`, `| where x=a-access*`} {
		r := ExtractConditions(query)
		if r.Expression != nil || (len(r.Errors) == 0 && !r.ExpressionIncomplete) {
			t.Fatalf("unsupported syntax certified %q: %+v", query, r)
		}
	}
}

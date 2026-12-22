package spl

import (
	"reflect"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

const formatDelimiters = `"(" "(" "AND" ")" "OR" ")"`

// Use the generated lexer/parser directly: normalization and extraction fallback
// must not be needed to accept the documented command.
func TestFormatPositionalRawParser(t *testing.T) {
	query := `index=x | format mvsep="OR" maxresults=10 ` + formatDelimiters + ` emptystr="none" | where marker=1`
	listener := &errorListener{}
	lexer := NewSPLLexer(antlr.NewInputStream(query))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(listener)
	parser := NewSPLParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
	parser.RemoveErrorListeners()
	parser.AddErrorListener(listener)
	root := parser.Root()
	if len(listener.errors) != 0 {
		t.Fatal(listener.errors)
	}
	var command *FormatCommandContext
	var walk func(antlr.Tree)
	walk = func(node antlr.Tree) {
		if ctx, ok := node.(*FormatCommandContext); ok {
			command = ctx
		}
		for _, child := range node.GetChildren() {
			walk(child)
		}
	}
	walk(root)
	if command == nil || command.FormatDelimiters() == nil || len(command.FormatDelimiters().AllQUOTED_STRING()) != 6 || len(command.AllFormatOption()) != 3 {
		t.Fatalf("format tuple/options not owned by format command: %v", command)
	}
}

func TestFormatPositionalNativeParse(t *testing.T) {
	for _, args := range []string{
		``, formatDelimiters,
		`mvsep="OR" maxresults=10 ` + formatDelimiters + ` emptystr="NOT( )"`,
		`mvsep="mvseparator" "{" "[" "AND" "]" "AND" "}"`,
		`"[" "[" "&&" "]" "||" "]"`,
		`"a\"b" "[" "marker=999" "]" "|" "]"`,
		`"" "" "" "" "" "" emptystr="Error Found"`,
	} {
		t.Run(args, func(t *testing.T) {
			query := `index=x | format ` + args + ` | where marker=1`
			assertNativeParse(t, query, "search", "format", "where")
			r, a := ExtractConditions(query), AnalyzeQuery(query)
			if len(a.Errors) != 0 || a.ExpressionIncomplete || r.Expression == nil || a.Expression == nil {
				t.Fatalf("format lost expression: extract=%+v analyze=%+v", r, a)
			}
			baseline := ExtractConditions(`index=x | format | where marker=1`)
			if !reflect.DeepEqual(r.Expression, baseline.Expression) || !reflect.DeepEqual(a.Expression, AnalyzeQuery(`index=x | format | where marker=1`).Expression) {
				t.Fatalf("delimiters changed predicate expression: extract=%+v analyze=%+v", r.Expression, a.Expression)
			}
			if len(r.Conditions) != 2 || len(a.Conditions) != 2 {
				t.Fatalf("format fabricated conditions: extract=%+v analyze=%+v", r.Conditions, a.Conditions)
			}
			if !reflect.DeepEqual(r.Dataflow, a.Dataflow) || r.Dataflow == nil || len(r.Dataflow.Stages) != 3 {
				t.Fatalf("caller stages differ: extract=%+v analyze=%+v", r.Dataflow, a.Dataflow)
			}
			stage := r.Dataflow.Stages[1]
			if stage.Command != "format" || stage.Source != " format "+args+" " || stage.Effect != "opaque" {
				t.Fatalf("format stage changed: %+v", stage)
			}
			for _, c := range r.Conditions {
				if c.Field == "marker" && c.PipeStage != 2 {
					t.Fatalf("sentinel stage: %+v", c)
				}
			}
		})
	}
}

func TestFormatPositionalSentinelOperators(t *testing.T) {
	for _, op := range []string{"=", "!=", "<", ">", "<=", ">="} {
		query := `index=x | format ` + formatDelimiters + ` | where marker` + op + `1`
		if errs := syntaxErrors(query); len(errs) != 0 {
			t.Fatal(errs)
		}
		r := ExtractConditions(query)
		if len(r.Errors) != 0 || r.ExpressionIncomplete || !hasCondition(r.Conditions, "marker", op, "1") {
			t.Fatalf("sentinel %s lost: %+v", op, r)
		}
	}
}

func TestFormatPositionalSubsearch(t *testing.T) {
	query := `index=x | append [search index=y | format ` + formatDelimiters + `] | where marker=1`
	if errs := syntaxErrors(query); len(errs) != 0 {
		t.Fatal(errs)
	}
	r, a := ExtractConditions(query), AnalyzeQuery(query)
	if len(r.Errors) != 0 || len(a.Errors) != 0 || len(r.Joins) != 1 || r.Joins[0].Subsearch == nil || len(a.Joins) != 1 || a.Joins[0].Subquery == nil {
		t.Fatalf("subsearch parse failed: extract=%+v analyze=%+v", r, a)
	}
	child := r.Joins[0].Subsearch
	if child.ExpressionIncomplete || len(child.Conditions) != 1 || child.Dataflow == nil || len(child.Dataflow.Stages) != 2 || child.Dataflow.Stages[1].Command != "format" {
		t.Fatalf("subsearch format stages/conditions changed: %+v", child)
	}
	if !hasCondition(r.Conditions, "marker", "=", "1") {
		t.Fatal("outer sentinel lost")
	}
}

func TestFormatPositionalRejectsInvalidTuples(t *testing.T) {
	for n := 1; n <= 7; n++ {
		if n == 6 {
			continue
		}
		query := `index=x | format ` + strings.Repeat(`"x" `, n) + `| where marker=1`
		if errs := syntaxErrors(query); len(errs) == 0 {
			t.Errorf("accepted %d positional values", n)
		}
	}
	for _, args := range []string{
		`"(" "(" "AND" ")" "OR" 1`,
		`"(" "(" AND ")" "OR" ")"`,
		formatDelimiters + ` emptystr="none" "extra"`,
		`"(" "(" "AND" ")" "OR"`,
		`"(" "(" "AND" maxresults=1 ")" "OR" ")"`,
	} {
		if errs := syntaxErrors(`index=x | format ` + args); len(errs) == 0 {
			t.Errorf("accepted malformed format: %s", args)
		}
	}
}

func TestFormatPositionalSearchFilterSubsearch(t *testing.T) {
	query := `index=x [search index=y | format ` + formatDelimiters + `] | where marker=1`
	if errs := syntaxErrors(query); len(errs) != 0 {
		t.Fatal(errs)
	}
	r, a := ExtractConditions(query), AnalyzeQuery(query)
	if len(r.Errors) != 0 || len(a.Errors) != 0 {
		t.Fatalf("search-filter subsearch parse failed: extract=%+v analyze=%+v", r, a)
	}
	if len(r.Subsearches) != 1 || len(a.Subsearches) != 1 {
		t.Fatalf("search-filter subsearch missing: extract=%+v analyze=%+v", r, a)
	}
	child, semanticChild := r.Subsearches[0], a.Subsearches[0]
	if len(child.Errors) != 0 || child.ExpressionIncomplete || len(semanticChild.Errors) != 0 || semanticChild.ExpressionIncomplete || len(child.Conditions) != 1 || len(semanticChild.Conditions) != 1 || child.Dataflow == nil || semanticChild.Dataflow == nil || len(child.Dataflow.Stages) != 2 || child.Dataflow.Stages[1].Command != "format" || !reflect.DeepEqual(child.Dataflow, semanticChild.Dataflow) {
		t.Fatalf("search-filter child changed: extract=%+v analyze=%+v", child, semanticChild)
	}
	baseline := ExtractConditions(`index=x [search index=y | format] | where marker=1`)
	semanticBaseline := AnalyzeQuery(`index=x [search index=y | format] | where marker=1`)
	// The parent source expression remains complete even when the nested
	// search-filter query has dynamic dataflow.
	if r.ExpressionIncomplete || a.ExpressionIncomplete || baseline.ExpressionIncomplete || semanticBaseline.ExpressionIncomplete || r.Expression == nil || a.Expression == nil || r.Expression.Operator != baseline.Expression.Operator || a.Expression.Operator != semanticBaseline.Expression.Operator || len(r.Conditions) != len(baseline.Conditions) || !hasCondition(r.Conditions, "marker", "=", "1") {
		t.Fatalf("search-filter expression or sentinel changed: %+v", r)
	}
}

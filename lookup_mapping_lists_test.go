package spl

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

// Concrete instantiation of the comma-separated mappings in the SPL1 syntax
// note: https://help.splunk.com/en/splunk-enterprise/spl-search-reference/10.2/search-commands/lookup
func TestLookupMappingListsReference(t *testing.T) {
	for _, separator := range []string{", ", " "} {
		q := "index=main | lookup products code AS product_code" + separator + "vendor AS vendor_id OUTPUTNEW price AS unit_price" + separator + "name AS product_name | where unit_price>10"
		p, pc := ExtractConditions(q), ExtractConditionsContext(context.Background(), q)
		s, sc := AnalyzeQuery(q), AnalyzeQueryContext(context.Background(), q)
		if len(p.Errors)+len(s.Errors) != 0 || p.Dataflow == nil || s.Dataflow == nil {
			t.Fatalf("mapping list lost graph: %v / %v / %+v", p.Errors, s.Errors, p.Dataflow)
		}
		if !reflect.DeepEqual(p, pc) || !reflect.DeepEqual(s, sc) {
			t.Fatal("context API mismatch")
		}
		if p.Dataflow.Complete || len(p.Dataflow.Stages) != 3 || p.Dataflow.Stages[1].Command != "lookup" || p.Dataflow.Stages[1].Effect != "opaque" {
			t.Fatalf("lookup must remain opaque: %+v", p.Dataflow)
		}
		if len(p.Conditions) != 2 || p.Conditions[1].Field != "unit_price" || p.Conditions[1].FieldBinding == nil || p.Conditions[1].FieldBinding.Kind != "unknown" {
			t.Fatalf("lookup predicate scope: %+v", p.Conditions)
		}
		stages, err := ClassifyPipelineStagesContext(context.Background(), q)
		if err != nil || len(stages) != 3 || stages[1].CommandType != "lookup" || !reflect.DeepEqual(stages, ClassifyPipelineStages(q)) {
			t.Fatalf("stage API: %+v %v", stages, err)
		}
		lexer := NewSPLLexer(antlr.NewInputStream(q))
		parser := NewSPLParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
		errors := &errorListener{}
		parser.RemoveErrorListeners()
		parser.AddErrorListener(errors)
		root := parser.Root()
		if len(errors.errors) != 0 {
			t.Fatal(errors.errors)
		}
		l := root.Query().AllPipelineStage()[1].LookupCommand()
		if l == nil || len(l.AllLookupField()) != 4 || l.LookupOutput() == nil || l.LookupOutput().GetText() != "OUTPUTNEW" {
			t.Fatalf("native mappings: %s", root.ToStringTree(parser.GetRuleNames(), parser))
		}
	}
}

func TestLookupMappingListsRolesAndNestedOwnership(t *testing.T) {
	for _, command := range []string{
		`lookup local=true products code AS product_code, vendor AS vendor_id OUTPUT price AS unit_price name AS product_name`,
		`lookup products "OUTPUT" AS input_marker OUTPUT "OUTPUTNEW" AS output_marker`,
		`lookup products output AS input_marker OUTPUTNEW price`,
		`lookup products OUTPUT-code AS input_marker OUTPUTNEW price`,
		`lookup products OUTPUT{}.code AS input_marker OUTPUTNEW price`,
		"lookup products code,```mapping comment```vendor OUTPUTNEW price, name",
	} {
		q := "index=main | join id [search index=child | " + command + " | where child=1] | where outer=1"
		p, s := ExtractConditions(q), AnalyzeQuery(q)
		if len(p.Errors)+len(s.Errors) != 0 || len(p.Joins) != 1 || len(s.Joins) != 1 || p.Joins[0].Subsearch == nil || s.Joins[0].Subquery == nil || p.Joins[0].Subsearch.Dataflow == nil || s.Joins[0].Subquery.Dataflow == nil {
			t.Fatalf("nested mapping lost owner: %+v / %+v", p, s)
		}
		child := p.Joins[0].Subsearch
		if len(child.Conditions) != 2 || child.Conditions[1].Field != "child" || len(p.Conditions) != 2 || p.Conditions[1].Field != "outer" {
			t.Fatalf("child leakage: %+v / %+v", p.Conditions, child.Conditions)
		}
	}
}

func TestLookupMappingListsMalformed(t *testing.T) {
	for _, command := range []string{
		`lookup products ,code`, `lookup products code,`, `lookup products code,,vendor`,
		`lookup products OUTPUT price`, `lookup products code OUTPUT`, `lookup products code OUTPUTNEW`,
		`lookup products code, OUTPUT price`, `lookup products code OUTPUT price,`,
		`lookup products code OUTPUT price,,name`, `lookup products code OUTPUT price OUTPUTNEW name`,
		`lookup products code AS`, `lookup products code OUTPUT price AS`,
	} {
		q := "index=main | " + command + " | where enabled=1"
		lexer := NewSPLLexer(antlr.NewInputStream(q))
		parser := NewSPLParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
		errors := &errorListener{}
		parser.RemoveErrorListeners()
		parser.AddErrorListener(errors)
		parser.Root()
		if len(errors.errors) == 0 {
			t.Fatalf("native silently accepted %q", command)
		}
		p, s := ExtractConditions(q), AnalyzeQuery(q)
		if p.Dataflow != nil || s.Dataflow != nil || p.Expression != nil || s.Expression != nil || !p.ExpressionIncomplete || !s.ExpressionIncomplete || ClassifyPipelineStages(q) != nil {
			t.Fatalf("certified malformed %q: %+v / %+v", command, p, s)
		}
	}
}

func TestLookupMappingListsBudgetsAndCancellation(t *testing.T) {
	q := `index=main | lookup products code AS product_code, vendor AS vendor_id OUTPUTNEW price AS unit_price, name AS product_name | where unit_price>10`
	for _, semantic := range []bool{false, true} {
		b, cancel := newParseBudget(context.Background(), defaultParseLimits())
		p := extractConditionsInternal(q, b)
		if len(p.Errors) != 0 || p.Dataflow == nil {
			cancel()
			t.Fatalf("baseline: %+v", p)
		}
		if semantic {
			_ = semanticFromExtraction(p, b)
		}
		work, output := b.work, b.output
		cancel()
		for _, resource := range []string{"work", "output"} {
			limits := defaultParseLimits()
			if resource == "work" {
				limits.maxWork = work - 1
			} else {
				limits.maxOutputItems = output - 1
			}
			var errors []string
			var partial bool
			if semantic {
				s := analyzeQueryContext(context.Background(), q, limits)
				errors = s.Errors
				partial = s.Dataflow != nil || len(s.Conditions) > 0
			} else {
				p := extractConditionsContext(context.Background(), q, limits)
				errors = p.Errors
				partial = p.Dataflow != nil || len(p.Conditions) > 0
			}
			if len(errors) != 1 || partial || !strings.Contains(errors[0], "budget") && !strings.Contains(errors[0], "output items") {
				t.Fatalf("non-atomic rejection: %v partial=%v", errors, partial)
			}
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p, s := ExtractConditionsContext(ctx, q), AnalyzeQueryContext(ctx, q)
	stages, err := ClassifyPipelineStagesContext(ctx, q)
	if len(p.Errors) != 1 || len(s.Errors) != 1 || p.Dataflow != nil || s.Dataflow != nil || len(p.Conditions)+len(s.Conditions) > 0 || stages != nil || err == nil {
		t.Fatal("canceled partial model")
	}
}

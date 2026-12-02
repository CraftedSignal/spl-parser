package spl

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

// Official SPL1 join reference: https://help.splunk.com/en/splunk-enterprise/search/spl-search-reference/10.4/search-commands/join
func TestJoinNamedDatasetReference(t *testing.T) {
	for _, kind := range []string{"datamodel", "savedsearch", "inputlookup"} {
		q := "index=main | join max=0 left=L right=R where L.vendor_id=R.vid " + kind + ":products | where enabled=1"
		p, s := ExtractConditions(q), AnalyzeQuery(q)
		if len(p.Errors)+len(s.Errors) != 0 || len(p.Joins) != 1 || len(s.Joins) != 1 {
			t.Fatalf("%s: %v / %v", kind, p.Errors, s.Errors)
		}
		for _, j := range []any{p.Joins[0], s.Joins[0]} {
			b, _ := json.Marshal(j)
			var v struct {
				Dataset *struct{ Type, Name, Source string }
				Alias   *JoinAliasInfo
			}
			if err := json.Unmarshal(b, &v); err != nil {
				t.Fatal(err)
			}
			if v.Dataset == nil || v.Dataset.Type != kind || v.Dataset.Name != "products" || v.Dataset.Source != kind+":products" || v.Alias == nil || len(v.Alias.Pairs) != 1 {
				t.Fatalf("dataset metadata: %s", b)
			}
		}
		if p.Joins[0].Subsearch != nil || s.Joins[0].Subquery != nil || len(p.Subsearches) != 0 || len(p.Joins[0].ExposedFields) != 0 {
			t.Fatal("fabricated child/schema")
		}
		if p.Dataflow.Complete || len(p.Dataflow.Stages[1].Inputs) != 1 || p.Joins[0].Alias.RightInput.ScopeID != "" {
			t.Fatalf("fabricated lineage: %+v", p.Dataflow)
		}
		found := false
		for _, c := range p.Conditions {
			if c.Field != "index" && c.Field != "enabled" {
				t.Fatalf("resource/alias leaked into event predicates: %+v", c)
			}
			if c.Field == "enabled" {
				found = true
			}
		}
		if !found {
			t.Fatal("lost downstream predicate")
		}
	}
}

func TestJoinNamedDatasetStructure(t *testing.T) {
	for _, operand := range []string{`savedsearch:products`, `datamodel:Endpoint.Processes`, `inputlookup:products.csv`, `savedsearch:"product names"`} {
		q := "index=main | join vendor_id " + operand + " | where enabled=1"
		p := ExtractConditions(q)
		if len(p.Errors) != 0 || len(p.Joins) != 1 || p.Joins[0].Dataset == nil || !reflect.DeepEqual(p.Joins[0].JoinFields, []string{"vendor_id"}) {
			t.Fatalf("%s: %+v", q, p)
		}
		if ClassifyFieldProvenance(p, "index") != ProvenanceAmbiguous || ClassifyFieldProvenance(p, "vendor_id") != ProvenanceJoinKey {
			t.Fatal("invented provenance")
		}
		pc := ExtractConditionsContext(context.Background(), q)
		s, sc := AnalyzeQuery(q), AnalyzeQueryContext(context.Background(), q)
		if !reflect.DeepEqual(p, pc) || !reflect.DeepEqual(s, sc) || !reflect.DeepEqual(p.Joins[0].Dataset, s.Joins[0].Dataset) {
			t.Fatal("public API disparity")
		}
		stages, err := ClassifyPipelineStagesContext(context.Background(), q)
		if err != nil || len(stages) != 3 || !reflect.DeepEqual(stages, ClassifyPipelineStages(q)) || FirstJoinOrSubsearchStage(q) != 1 {
			t.Fatalf("stage API: %v %v", stages, err)
		}
	}
	q := `index=main | join id [search index=child | join id inputlookup:products.csv | where inner=1] | join savedsearch:more | where outer=1`
	p := ExtractConditions(q)
	if len(p.Errors) != 0 || len(p.Joins) != 2 || p.Joins[0].Subsearch == nil || len(p.Joins[0].Subsearch.Joins) != 1 || p.Joins[0].Subsearch.Joins[0].Dataset == nil || p.Joins[1].Dataset == nil {
		t.Fatalf("nested owners: %+v", p)
	}
	b, cancel := newParseBudget(context.Background(), defaultParseLimits())
	defer cancel()
	s := semanticFromExtraction(p, b)
	s.Joins[1].Dataset.Name = "changed"
	if p.Joins[1].Dataset.Name != "more" {
		t.Fatal("shared semantic pointer")
	}
}

func TestJoinNamedDatasetInvalid(t *testing.T) {
	for _, operand := range []string{`lookup:products`, `savedsearch:`, `savedsearch:""`, `savedsearch:products [search index=other]`, `savedsearch:products extra`, `savedsearch:foo - bar`, `savedsearch products`, `[search index=other] savedsearch:products`, `[search index=other] lookup:products`, `savedsearch:products]`} {
		p := ExtractConditions("index=main | join " + operand + " | where enabled=1")
		s := AnalyzeQuery("index=main | join " + operand + " | where enabled=1")
		if len(p.Errors) == 0 || len(s.Errors) == 0 {
			t.Fatalf("silently accepted %q: %+v / %+v", operand, p, s)
		}
		for _, j := range s.Joins {
			if j.Dataset != nil {
				t.Fatalf("certified invalid semantic %q: %+v", operand, j)
			}
		}
		for _, j := range p.Joins {
			if j.Dataset != nil {
				t.Fatalf("certified invalid %q: %+v", operand, j)
			}
		}
	}
}

func TestJoinNamedDatasetBudgetsAndCancellation(t *testing.T) {
	q := `index=main | join left=L right=R where L.id=R.id savedsearch:products | where enabled=1`
	for _, semantic := range []bool{false, true} {
		b, cancel := newParseBudget(context.Background(), defaultParseLimits())
		p := extractConditionsInternal(q, b)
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
				partial = len(s.Joins) > 0 || s.Dataflow != nil
			} else {
				p := extractConditionsContext(context.Background(), q, limits)
				errors = p.Errors
				partial = len(p.Joins) > 0 || p.Dataflow != nil
			}
			if len(errors) != 1 || partial || !strings.Contains(errors[0], "budget") && !strings.Contains(errors[0], "output items") {
				t.Fatalf("non-atomic rejection: %v %v", errors, partial)
			}
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p, s := ExtractConditionsContext(ctx, q), AnalyzeQueryContext(ctx, q)
	if len(p.Errors) != 1 || len(s.Errors) != 1 || len(p.Joins)+len(s.Joins) != 0 {
		t.Fatal("canceled partial metadata")
	}
}

func TestJoinNamedDatasetNativeGrammar(t *testing.T) {
	for _, kind := range []string{"datamodel", "savedsearch", "inputlookup"} {
		lexer := NewSPLLexer(antlr.NewInputStream("index=main | join id " + kind + ":products"))
		tokens := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
		parser := NewSPLParser(tokens)
		errors := &errorListener{}
		parser.RemoveErrorListeners()
		parser.AddErrorListener(errors)
		root := parser.Root()
		if len(errors.errors) != 0 {
			t.Fatal(errors.errors)
		}
		q := root.Query()
		stages := q.AllPipelineStage()
		j := stages[len(stages)-1].JoinCommand()
		if j == nil || j.Subsearch() != nil || j.JoinDataset() == nil || j.FieldList() == nil || j.JoinDataset().FromDatasetName().GetText() != "products" {
			t.Fatalf("native operand: %s", root.ToStringTree(parser.GetRuleNames(), parser))
		}
	}
}

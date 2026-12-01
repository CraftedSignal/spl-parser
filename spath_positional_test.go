package spl

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

// SPL1 permits the first unlabeled argument as a path:
// https://help.splunk.com/en/splunk-enterprise/spl-search-reference/10.4/search-commands/spath
func TestSpathPositionalPathPublicAPIs(t *testing.T) {
	for _, stage := range []string{
		`spath person.name`,
		`spath input=payload person.name`,
		`spath output=user person.name`,
		`spath person.name input=payload output=user`,
		`spath output=user input=payload person.name`,
		`spath person.name output=user input=payload`,
		`spath output=user person.name input=payload`,
		`spath person.name input="payload" output="user"`,
		`spath input=payload items{}.name output=user`,
		`spath output=user category.boardgames.cooperative{1}`,
		`spath output=user purchases.book.title{@yearPublished}`,
		`spath output=user "person.name"`,
		`spath input=payload path=person.name output=user`,
		`spath input=payload path=items{0}.name output=user`,
		`spath output=user path=purchases.book.title{@yearPublished}`,
		`spath input=payload path="items{0}.name" output=user`,
		`spath input=payload`,
	} {
		t.Run(stage, func(t *testing.T) {
			query := `index=main | ` + stage + ` | where user="alice"`
			p, s := ExtractConditionsContext(context.Background(), query), AnalyzeQueryContext(context.Background(), query)
			check := func(api string, errors []string, incomplete bool, flow *QueryDataflow, conditions []Condition) {
				t.Helper()
				if len(errors) != 0 || incomplete || flow == nil || flow.Complete || len(flow.Stages) != 3 || len(conditions) != 2 {
					t.Fatalf("%s: errors=%v incomplete=%v flow=%+v conditions=%+v", api, errors, incomplete, flow, conditions)
				}
				sp := flow.Stages[1]
				if sp.Command != "spath" || strings.TrimSpace(sp.Source) != stage || sp.Effect != "opaque" || conditions[1].Field != "user" || conditions[1].StageID != flow.Stages[2].ID || conditions[1].FieldBinding == nil || conditions[1].FieldBinding.Kind != "unknown" {
					t.Fatalf("%s: spath/filter source or scope: %+v / %+v", api, flow.Stages, conditions)
				}
			}
			check("extract", p.Errors, p.ExpressionIncomplete, p.Dataflow, p.Conditions)
			check("analyze", s.Errors, s.ExpressionIncomplete, s.Dataflow, s.Conditions)
			b, err := json.Marshal(p)
			if err != nil {
				t.Fatal(err)
			}
			var pp ParseResult
			if err = json.Unmarshal(b, &pp); err != nil {
				t.Fatal(err)
			}
			check("extract JSON", pp.Errors, pp.ExpressionIncomplete, pp.Dataflow, pp.Conditions)
			b, err = json.Marshal(s)
			if err != nil {
				t.Fatal(err)
			}
			var ss SemanticQuery
			if err = json.Unmarshal(b, &ss); err != nil {
				t.Fatal(err)
			}
			check("analyze JSON", ss.Errors, ss.ExpressionIncomplete, ss.Dataflow, ss.Conditions)
		})
	}
}

func TestSpathPositionalNestedAndMalformed(t *testing.T) {
	query := `index=main | append [ search index=child | spath output=user person.name | where user="alice" ] | where status="ok"`
	p, s := ExtractConditions(query), AnalyzeQuery(query)
	if len(p.Errors)+len(s.Errors) != 0 || len(p.Joins) != 1 || p.Joins[0].Subsearch == nil || len(s.Joins) != 1 || s.Joins[0].Subquery == nil {
		t.Fatalf("nested errors: %+v / %+v", p, s)
	}
	c := p.Joins[0].Subsearch
	sc := s.Joins[0].Subquery
	if c.ExpressionIncomplete || sc.ExpressionIncomplete || c.Dataflow == nil || sc.Dataflow == nil || c.Dataflow.Complete || sc.Dataflow.Complete || len(c.Conditions) != 2 || len(sc.Conditions) != 2 || c.Dataflow.Stages[1].Command != "spath" || strings.TrimSpace(c.Dataflow.Stages[1].Source) != `spath output=user person.name` || c.Conditions[1].StageID != c.Dataflow.Stages[2].ID {
		t.Fatalf("child stage lost: %+v / %+v", c, sc)
	}
	for _, q := range []string{`index=main | spath person.name extra.path | where user="x"`, `index=main | spath items{1 | where user="x"`, `index=main | spath items{1.5}.name | where user="x"`, `index=main | spath output= | where user="x"`, `index=main | spath path=foo person.name | where user="x"`, `index=main | spath person.name output=user PATH=foo | where user="x"`, `index=main | spath person . name | where user="x"`, `index=main | spath path=person { 1 } . name | where user="x"`} {
		p, s := ExtractConditions(q), AnalyzeQuery(q)
		if len(p.Errors) == 0 && !p.ExpressionIncomplete || len(s.Errors) == 0 && !s.ExpressionIncomplete {
			t.Fatalf("malformed certified: %s %+v / %+v", q, p, s)
		}
	}
}

func TestSpathMalformedPathsInSubsearch(t *testing.T) {
	for _, bad := range []string{`spath path=foo person.name`, `spath person.name path=foo`, `spath person . name`} {
		for _, wrapper := range []string{`index=main | append [ search index=child | %s | where user="x" ] | where status="ok"`, `index=main | join user [ search index=child | %s | where user="x" ] | where status="ok"`} {
			q := fmt.Sprintf(wrapper, bad)
			p, s := ExtractConditions(q), AnalyzeQuery(q)
			if len(p.Errors) == 0 && !p.ExpressionIncomplete && (len(p.Joins) == 0 || p.Joins[0].Subsearch == nil || !p.Joins[0].Subsearch.ExpressionIncomplete && len(p.Joins[0].Subsearch.Errors) == 0) {
				t.Fatalf("extract falsely complete: %s %+v", q, p)
			}
			if len(s.Errors) == 0 && !s.ExpressionIncomplete && (len(s.Joins) == 0 || s.Joins[0].Subquery == nil || !s.Joins[0].Subquery.ExpressionIncomplete && len(s.Joins[0].Subquery.Errors) == 0) {
				t.Fatalf("analyze falsely complete: %s %+v", q, s)
			}
		}
	}
}

func TestSpathPositionalLimitsAndCancellation(t *testing.T) {
	query := `index=main | spath output=user person.name | where user="alice"`
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p, s := ExtractConditionsContext(ctx, query), AnalyzeQueryContext(ctx, query)
	if len(p.Errors) == 0 || len(s.Errors) == 0 || len(p.Conditions) != 0 || len(s.Conditions) != 0 || p.Dataflow != nil || s.Dataflow != nil {
		t.Fatalf("cancellation returned partial results: %+v / %+v", p, s)
	}
	for _, configure := range []func(*parseLimits){func(l *parseLimits) { l.maxTokens = 2 }, func(l *parseLimits) { l.maxWork = 1 }, func(l *parseLimits) { l.maxOutputItems = 0 }} {
		l := defaultParseLimits()
		configure(&l)
		p, s := extractConditionsContext(context.Background(), query, l), analyzeQueryContext(context.Background(), query, l)
		if len(p.Errors) == 0 || len(s.Errors) == 0 || len(p.Conditions) != 0 || len(s.Conditions) != 0 || p.Dataflow != nil || s.Dataflow != nil {
			t.Fatalf("limit returned partial results: %+v / %+v", p, s)
		}
	}
}

// Existing generated getters remain available for named options.
var _ = (*SpathCommandContext).AllSpathOption
var _ = (*SpathOptionContext).FieldName
var _ = (*SpathOptionContext).QUOTED_STRING

func TestSpathNamedOptionExistingAccessors(t *testing.T) {
	for _, tc := range []struct {
		input  string
		quoted bool
	}{{`spath input=payload`, false}, {`spath path=person.name`, false}, {`spath path=items{}.name`, false}, {`spath path="person.name"`, true}} {
		lexer := NewSPLLexer(antlr.NewInputStream(tc.input))
		parser := NewSPLParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
		command := parser.SpathCommand()
		options := command.AllSpathOption()
		if len(options) != 1 || (options[0].QUOTED_STRING() != nil) != tc.quoted || (options[0].FieldName() == nil) != tc.quoted {
			t.Fatalf("%q: existing option accessors changed: %+v", tc.input, options)
		}
	}
}

package spl

import (
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

// Splunk SPL head accepts a Boolean stopping expression; keeplast=true may
// retain the first row for which it is false, so it is not a global filter.
// https://help.splunk.com/en/splunk-enterprise/spl-search-reference/10.6/search-commands/head
func TestHeadStoppingExpression(t *testing.T) {
	for _, command := range []string{
		`head (timerange<100)`,
		`head timerange<100`,
		`head count<5 keeplast=true null=true`,
		`head limit=10 count<5 keeplast=true`,
		`head keeplast=true null=true count<5`,
		`head count<5 AND null=true keeplast=false`,
		`head (count<5 AND null=true) keeplast=false`,
		`head status="ok" keeplast=true`,
		`head status=200 keeplast=true`,
		`head 10 count<5 keeplast=true`,
		`head limit=10 (1==1)`,
		`head limit=10 (0==1) keeplast=true`,
		`head 10 (status="ok")`,
		`head null=true (count<5) keeplast=true`,
		`head (count<5) keeplast=true null=true`,
		`head (isnull(status) OR count<5) keeplast=true`,
		`head (status="ok" AND count<5) null=false`,
	} {
		t.Run(command, func(t *testing.T) {
			query := `search index=main | ` + command + ` | where host="after"`
			stages := ClassifyPipelineStages(query)
			if len(stages) != 3 || stages[1].CommandType != "head" || stages[1].OriginalText != command {
				t.Fatalf("stopping expression not classified: %+v", stages)
			}
			parsed, semantic := ExtractConditions(query), AnalyzeQuery(query)
			for name, r := range map[string]struct {
				errors     []string
				conditions []Condition
				flow       *QueryDataflow
			}{"extract": {parsed.Errors, parsed.Conditions, parsed.Dataflow}, "analyze": {semantic.Errors, semantic.Conditions, semantic.Dataflow}} {
				if len(r.errors) != 0 || len(r.conditions) != 2 {
					t.Fatalf("%s leaked stop expression or rejected syntax: errors=%v conditions=%+v", name, r.errors, r.conditions)
				}
				assertHasCondition(t, r.conditions, ExpectedCondition{Field: "index", Value: "main"})
				assertHasCondition(t, r.conditions, ExpectedCondition{Field: "host", Value: "after"})
				if r.flow == nil || len(r.flow.Stages) != 3 || r.flow.Stages[1].Command != "head" || r.flow.Stages[1].Effect != "retain" || r.flow.Stages[1].Source != " "+command+" " {
					t.Fatalf("%s lost head field scope: %+v", name, r.flow)
				}
			}
		})
	}
}

func TestHeadStoppingExpressionSubsearchOwnership(t *testing.T) {
	const query = `search index=outer | append [search index=inner | head (status="ok") keeplast=true | where child="after"] | where outer="after"`
	parsed, semantic := ExtractConditions(query), AnalyzeQuery(query)
	if len(parsed.Errors)+len(semantic.Errors) != 0 || len(parsed.Joins) != 1 || parsed.Joins[0].Subsearch == nil {
		t.Fatalf("subsearch: %+v / %+v", parsed, semantic)
	}
	child := parsed.Joins[0].Subsearch
	if len(parsed.Conditions) != 2 || len(child.Conditions) != 2 {
		t.Fatalf("head or child predicates leaked: outer=%+v child=%+v", parsed.Conditions, child.Conditions)
	}
	assertHasCondition(t, child.Conditions, ExpectedCondition{Field: "child", Value: "after"})
	if child.Dataflow == nil || len(child.Dataflow.Stages) != 3 || child.Dataflow.Stages[1].Source != ` head (status="ok") keeplast=true ` {
		t.Fatalf("stopping expression source lost: %+v", child.Dataflow)
	}
}

func TestHeadNumericCompatibilityAndMalformedExpression(t *testing.T) {
	for _, command := range []string{`head`, `head 10`, `head limit=10`, `head 10 null=true`} {
		if stages := ClassifyPipelineStages(`search index=main | ` + command); len(stages) != 2 || stages[1].CommandType != "head" {
			t.Fatalf("legacy head rejected: %q %+v", command, stages)
		}
	}
	for _, command := range []string{`head ()`, `head (count<)`, `head (count<5`, `head (count<5) keeplast=`} {
		if stages := ClassifyPipelineStages(`search index=main | ` + command); stages != nil {
			t.Fatalf("malformed stopping expression classified: %q %+v", command, stages)
		}
	}
}

func TestHeadOptionBoundariesInNativeTree(t *testing.T) {
	for _, tc := range []struct {
		command, expression string
		options             int
	}{
		{`head count<5 keeplast=true null=true`, `count<5`, 2},
		{`head limit=10 count=5 keeplast=true`, `count=5`, 2},
		{`head keeplast=true (count<5 AND null=true) null=false`, `(count<5ANDnull=true)`, 2},
		{`head count<5 AND null=true keeplast=false`, `count<5ANDnull=true`, 1},
		{`head if(null=true,1,0)<5 keeplast=false`, `if(null=true,1,0)<5`, 1},
	} {
		lexer := NewSPLLexer(antlr.NewInputStream(tc.command))
		parser := NewSPLParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
		head := parser.Root().Query().AllPipelineStage()[0].HeadCommand()
		if head == nil || head.Expression() == nil || head.Expression().GetText() != tc.expression || len(head.AllHeadOption()) != tc.options {
			t.Fatalf("head expression/options boundary %q: %+v", tc.command, head)
		}
	}
}

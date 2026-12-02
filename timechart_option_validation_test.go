package spl

import (
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

// Splunk documents usenull and useother as boolean timechart split-by options.
// https://help.splunk.com/en/splunk-enterprise/spl-search-reference/10.6/search-commands/timechart
func TestTimechartBooleanOptionsRejectInvalidValuesNatively(t *testing.T) {
	for _, stage := range []string{
		`timechart count by host usenull=maybe`,
		`timechart usenull=maybe count by host`,
		`timechart count by host useother=maybe`,
		`timechart count by host usenull=1.5`,
		`timechart count by host useother=true-f`,
		`timechart count by host useother=`,
	} {
		query := `search index=main | ` + stage
		listener := &errorListener{}
		parser := NewSPLParser(antlr.NewCommonTokenStream(NewSPLLexer(antlr.NewInputStream(query)), antlr.TokenDefaultChannel))
		parser.RemoveErrorListeners()
		parser.AddErrorListener(listener)
		parser.Root()
		if len(listener.errors) == 0 {
			t.Errorf("native parser accepted invalid documented option in %s", stage)
		}
		parsed, analyzed := ExtractConditions(query), AnalyzeQuery(query)
		if len(parsed.Errors) == 0 && !parsed.ExpressionIncomplete || len(analyzed.Errors) == 0 && !analyzed.ExpressionIncomplete {
			t.Errorf("public APIs certified invalid option in %s: extract=%+v analyze=%+v", stage, parsed, analyzed)
		}
	}
}

func TestTimechartBooleanOptionsKeepDocumentedForms(t *testing.T) {
	for _, option := range []string{
		"usenull=f", "usenull=true", "useother=0", "useother=YES", `usenull="false"`,
		`usenull=f useother=f nullstr="NULL" otherstr="OTHER"`,
		`useother=FALSE nullstr="Other"`,
	} {
		query := `search index=main | timechart count by host ` + option + ` | where marker=1`
		assertNativeParse(t, query, "search", "timechart", "where")
		parsed, analyzed := ExtractConditions(query), AnalyzeQuery(query)
		if len(parsed.Errors) != 0 || parsed.ExpressionIncomplete || len(analyzed.Errors) != 0 || analyzed.ExpressionIncomplete {
			t.Fatalf("valid option %s rejected: extract=%+v analyze=%+v", option, parsed, analyzed)
		}
	}
	query := `search index=main | timechart usenull=f useother=0 count by host | where marker=1`
	assertNativeParse(t, query, "search", "timechart", "where")
	if parsed, analyzed := ExtractConditions(query), AnalyzeQuery(query); len(parsed.Errors) != 0 || parsed.ExpressionIncomplete || len(analyzed.Errors) != 0 || analyzed.ExpressionIncomplete {
		t.Fatalf("valid prefix options rejected: extract=%+v analyze=%+v", parsed, analyzed)
	}
}

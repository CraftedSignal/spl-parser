package spl

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// https://help.splunk.com/en/splunk-enterprise/spl-search-reference/9.4/search-commands/streamstats
func TestStreamstatsInvalidOptionsFailClosed(t *testing.T) {
	for _, option := range []string{"current=banana", "global=banana", "allnum=banana", "reset_on_change=banana", "window=banana", "time_window=banana", "unknown=3", "reset_before=banana"} {
		query := `search index=main | streamstats ` + option + ` count as n by host | where n>1`
		p, s := ExtractConditions(query), AnalyzeQuery(query)
		if !strings.Contains(strings.Join(p.Errors, " "), "streamstats option") || !p.ExpressionIncomplete || p.Dataflow != nil && p.Dataflow.Complete {
			t.Errorf("extract %s: errors=%v incomplete=%t dataflow=%+v", option, p.Errors, p.ExpressionIncomplete, p.Dataflow)
		}
		if !strings.Contains(strings.Join(s.Errors, " "), "streamstats option") || !s.ExpressionIncomplete || s.Dataflow != nil && s.Dataflow.Complete {
			t.Errorf("analyze %s: errors=%v incomplete=%t dataflow=%+v", option, s.Errors, s.ExpressionIncomplete, s.Dataflow)
		}
	}
}

func TestStreamstatsRecognizedResetIsOpaque(t *testing.T) {
	query := `search index=main | streamstats count as n reset_after="(n>1)" | where n>1`
	p, s := ExtractConditions(query), AnalyzeQuery(query)
	for name, flow := range map[string]*QueryDataflow{"extract": p.Dataflow, "analyze": s.Dataflow} {
		if flow == nil || flow.Complete || len(flow.Stages) < 2 || flow.Stages[1].Effect != "opaque" || !strings.Contains(flow.Stages[1].Source, `reset_after="(n>1)"`) {
			t.Errorf("%s reset not opaque/source missing: %+v", name, flow)
		}
	}
}

func TestStreamstatsSupportedOptionPositionsAndNames(t *testing.T) {
	for _, stage := range []string{
		`streamstats window=5 current=f avg(bytes) as n by host`,
		`streamstats count as n reset_on_change=true by host`,
		`streamstats count as n by host reset_on_change=true`,
		`streamstats time_window=1mon window=5 global=f allnum=t sum(bytes) as n by host`,
		`streamstats sum(window) as current by time_window window=5`,
	} {
		query := `search index=main | ` + stage + ` | where host="current=banana"`
		p, s := ExtractConditionsContext(context.Background(), query), AnalyzeQueryContext(context.Background(), query)
		for name, flow := range map[string]*QueryDataflow{"extract": p.Dataflow, "analyze": s.Dataflow} {
			if flow == nil || !flow.Complete || len(flow.Stages) < 2 || flow.Stages[1].Effect != "aggregate" || !strings.Contains(flow.Stages[1].Source, stage) {
				t.Errorf("%s %s: %+v", name, stage, flow)
			}
		}
		if len(p.Errors)+len(s.Errors) != 0 || p.ExpressionIncomplete || s.ExpressionIncomplete {
			t.Errorf("%s: %v / %v", stage, p.Errors, s.Errors)
		}
	}
}

func TestStreamstatsResetOpacityJSONAndContext(t *testing.T) {
	for _, stage := range []string{
		`streamstats reset_before="(host=1)" count as n by host`,
		`streamstats count as n reset_after="(n>1)" by host`,
		`streamstats count as n by host reset_after="(n>1)"`,
		`streamstats reset_before="(host=1)" count as n reset_after="(n>1)" by host`,
	} {
		query := `search index=main | ` + stage + ` | where n>1`
		p, s := ExtractConditionsContext(context.Background(), query), AnalyzeQueryContext(context.Background(), query)
		if len(p.Errors)+len(s.Errors) != 0 || !p.ExpressionIncomplete || !s.ExpressionIncomplete || p.Expression != nil || s.Expression != nil {
			t.Errorf("%s: %v / %v", stage, p.Errors, s.Errors)
		}
		for name, conditions := range map[string][]Condition{"extract": p.Conditions, "analyze": s.Conditions} {
			if len(conditions) != 2 || conditions[1].Field != "n" || conditions[1].FieldBinding == nil || conditions[1].FieldBinding.Kind != "unknown" {
				t.Errorf("%s %s: reset or downstream binding misrepresented: %+v", name, stage, conditions)
			}
		}
		for name, flow := range map[string]*QueryDataflow{"extract": p.Dataflow, "analyze": s.Dataflow} {
			if flow == nil || flow.Complete || len(flow.Stages) < 2 || flow.Stages[1].Effect != "opaque" || !strings.Contains(flow.Stages[1].Source, stage) {
				t.Errorf("%s %s: %+v", name, stage, flow)
				continue
			}
			raw, err := json.Marshal(flow)
			if err != nil {
				t.Fatal(err)
			}
			var decoded QueryDataflow
			if err = json.Unmarshal(raw, &decoded); err != nil || decoded.Complete || decoded.Stages[1].Effect != "opaque" || !strings.Contains(decoded.Stages[1].Source, stage) {
				t.Errorf("%s JSON: %s (%v)", name, raw, err)
			}
		}
	}
}

func TestStreamstatsUnsupportedSplitResetRemainsIncomplete(t *testing.T) {
	for _, stage := range []string{
		`streamstats count as n reset_after="("match(test,\"yes\")")"`,
		`streamstats reset_before="("description==\"session is closed\"")" count as n`,
	} {
		q := `search index=main | ` + stage + ` | where n>1`
		p, s := ExtractConditions(q), AnalyzeQuery(q)
		if !p.ExpressionIncomplete || p.Dataflow != nil && p.Dataflow.Complete || !s.ExpressionIncomplete || s.Dataflow != nil && s.Dataflow.Complete {
			t.Errorf("unsupported reset reported complete: %s", stage)
		}
	}
}

func TestStreamstatsInvalidOptionNestedAndBudget(t *testing.T) {
	q := `search index=main | join host [search index=other | streamstats current=banana count as n by host | where n>1]`
	p, s := ExtractConditions(q), AnalyzeQuery(q)
	if !strings.Contains(strings.Join(p.Errors, " "), "streamstats option") || !p.ExpressionIncomplete || p.Dataflow != nil || !strings.Contains(strings.Join(s.Errors, " "), "streamstats option") || !s.ExpressionIncomplete || s.Dataflow != nil {
		t.Fatalf("nested diagnostics: %+v / %+v", p, s)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	valid := `search index=main | streamstats window=5 count as n by host | where n>1`
	if !strings.Contains(strings.Join(ExtractConditionsContext(ctx, valid).Errors, " "), "context canceled") || !strings.Contains(strings.Join(AnalyzeQueryContext(ctx, valid).Errors, " "), "context canceled") {
		t.Fatal("cancellation ignored")
	}
	limits := defaultParseLimits()
	limits.maxWork = 1
	if !strings.Contains(strings.Join(extractConditionsContext(context.Background(), valid, limits).Errors, " "), "work budget") || !strings.Contains(strings.Join(analyzeQueryContext(context.Background(), valid, limits).Errors, " "), "work budget") {
		t.Fatal("work limit ignored")
	}
}

func TestStreamstatsNestedResetOwner(t *testing.T) {
	query := `search index=main | join host [search index=other | streamstats count as n reset_after="(n>1)" | where n>1]`
	p, s := ExtractConditions(query), AnalyzeQuery(query)
	if len(p.Errors) > 0 || len(p.Joins) != 1 || p.Joins[0].Subsearch == nil || p.Joins[0].Subsearch.Dataflow == nil || p.Joins[0].Subsearch.Dataflow.Complete || len(p.Aggregations) != 0 {
		t.Fatalf("extract nested ownership: %+v", p)
	}
	if len(s.Errors) > 0 || len(s.Subsearches) != 1 || s.Subsearches[0].Dataflow == nil || s.Subsearches[0].Dataflow.Complete || len(s.Aggregations) != 0 {
		t.Fatalf("semantic nested ownership: %+v", s)
	}
}

func TestStreamstatsOptionSharedOutputLimit(t *testing.T) {
	q := `search index=main | streamstats time_window=5m window=10 count as n by host reset_on_change=true | where n>1`
	budget, cancel := newParseBudget(context.Background(), defaultParseLimits())
	p := extractConditionsInternal(q, budget)
	output := budget.output
	cancel()
	if len(p.Errors) > 0 || p.Dataflow == nil || !p.Dataflow.Complete || output < 2 {
		t.Fatalf("baseline %+v", p)
	}
	limits := defaultParseLimits()
	limits.maxOutputItems = output - 1
	p = extractConditionsContext(context.Background(), q, limits)
	if !strings.Contains(strings.Join(p.Errors, " "), "output items") || p.Dataflow != nil || p.Expression != nil {
		t.Fatalf("limit leaked partial data: %+v", p)
	}
}

func TestStreamstatsResetPayloadIsNotCertified(t *testing.T) {
	for _, reset := range []string{`reset_after="(n >)"`, `reset_after="(()"`, `reset_after="(n>1)"`} {
		q := `search index=main | streamstats count as n ` + reset + ` | where n>1`
		p, s := ExtractConditions(q), AnalyzeQuery(q)
		for name, x := range map[string]struct {
			incomplete bool
			warnings   []string
			flow       *QueryDataflow
		}{"extract": {p.ExpressionIncomplete, p.Warnings, p.Dataflow}, "analyze": {s.ExpressionIncomplete, s.Warnings, s.Dataflow}} {
			if !x.incomplete || !strings.Contains(strings.Join(x.warnings, " "), "reset") || x.flow == nil || x.flow.Complete || x.flow.Stages[1].Effect != "opaque" {
				t.Errorf("%s %s silently certified: %+v", name, reset, x)
			}
		}
	}
}

func TestStreamstatsTimeWindowCalendarValues(t *testing.T) {
	for _, value := range []string{"1mon", "2mon", "3mon", "4mon", "6mon", "12mon", "1q", "2q", "4q"} {
		q := `search index=main | streamstats time_window=` + value + ` count as n`
		p := ExtractConditions(q)
		if len(p.Errors) > 0 || p.Dataflow == nil || !p.Dataflow.Complete {
			t.Errorf("valid %s: %+v", value, p)
		}
	}
	for _, value := range []string{"0s", "5mon", "3q"} {
		q := `search index=main | streamstats time_window=` + value + ` count as n`
		p, s := ExtractConditions(q), AnalyzeQuery(q)
		if len(p.Errors) == 0 || !p.ExpressionIncomplete || len(s.Errors) == 0 || !s.ExpressionIncomplete {
			t.Errorf("invalid %s certified: %v / %v", value, p.Errors, s.Errors)
		}
	}
}

func TestStreamstatsOptionsDoNotClaimMacroOrQuotedText(t *testing.T) {
	quoted := `search index=main | streamstats count as n | where x="reset_after=bogus"`
	p, s := ExtractConditions(quoted), AnalyzeQuery(quoted)
	if len(p.Errors)+len(s.Errors) != 0 || p.ExpressionIncomplete || s.ExpressionIncomplete || p.Dataflow == nil || !p.Dataflow.Complete || s.Dataflow == nil || !s.Dataflow.Complete {
		t.Fatalf("quoted value misclassified: %+v / %+v", p, s)
	}
	macro := "search index=main | streamstats count as n | eval out=`macro()`"
	p, s = ExtractConditions(macro), AnalyzeQuery(macro)
	if !p.ExpressionIncomplete || !s.ExpressionIncomplete || strings.Contains(strings.Join(p.Errors, " "), "streamstats option") || strings.Contains(strings.Join(s.Errors, " "), "streamstats option") {
		t.Fatalf("macro scope misclassified: %+v / %+v", p, s)
	}
}

package spl

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// Splunk's documented weekly snap span uses a unit without an explicit count:
// https://help.splunk.com/en/splunk-enterprise/spl-search-reference/10.6/search-commands/timechart
func TestTimechartWeekSnapSpan(t *testing.T) {
	for _, stage := range []string{`timechart span=w@w1 count BY mag`, `timechart count BY mag span=w@w1`, `timechart span=+w@w1 count BY mag`, `timechart count BY mag span=-w@w1`, `timechart span=+1w@w1 count BY mag`, `timechart count BY mag span=+2w@w7`} {
		q := `index=main | ` + stage + ` | where marker=1`
		a, b := ExtractConditions(q), AnalyzeQuery(q)
		check := func(api string, errors []string, incomplete bool, flow *QueryDataflow, conditions []Condition) {
			t.Helper()
			if len(errors) > 0 || incomplete || flow == nil || flow.Complete || len(flow.Stages) != 3 || strings.TrimSpace(flow.Stages[1].Source) != stage || flow.Stages[1].Effect != "opaque" || len(conditions) != 2 || conditions[1].Field != "marker" || conditions[1].FieldBinding == nil || conditions[1].FieldBinding.Kind != "unknown" {
				t.Fatalf("%s errors=%v incomplete=%v flow=%+v conditions=%+v", api, errors, incomplete, flow, conditions)
			}
		}
		check("extract", a.Errors, a.ExpressionIncomplete, a.Dataflow, a.Conditions)
		check("analyze", b.Errors, b.ExpressionIncomplete, b.Dataflow, b.Conditions)
		raw, _ := json.Marshal(a)
		var aa ParseResult
		if err := json.Unmarshal(raw, &aa); err != nil {
			t.Fatal(err)
		}
		check("extract JSON", aa.Errors, aa.ExpressionIncomplete, aa.Dataflow, aa.Conditions)
		raw, _ = json.Marshal(b)
		var bb SemanticQuery
		if err := json.Unmarshal(raw, &bb); err != nil {
			t.Fatal(err)
		}
		check("analyze JSON", bb.Errors, bb.ExpressionIncomplete, bb.Dataflow, bb.Conditions)
	}
}

func TestTimechartWeekSnapControls(t *testing.T) {
	for _, value := range []string{"w@w0", "w@w7", "w@week", "week@w1", "weeks@w1", "1w@w1", "+w@w1", "-w@w1", "+week@week", "-weeks@w0", "+1w@w1", "+2w@w0", "+2w@w7", "+1w@week", "-2w@w7", "2w@w0"} {
		q := `index=main | timechart span=` + value + ` count by mag | where marker=1`
		a, b := ExtractConditions(q), AnalyzeQuery(q)
		if len(a.Errors) > 0 || len(b.Errors) > 0 || a.ExpressionIncomplete || b.ExpressionIncomplete || a.Dataflow == nil || b.Dataflow == nil || a.Dataflow.Complete || b.Dataflow.Complete || len(a.Conditions) != 2 || len(b.Conditions) != 2 {
			t.Errorf("valid %s: %+v %+v", value, a, b)
		}
	}
	for _, value := range []string{"w@w8", "w@w10", "w@w1x", "w@invalid", "x@w1", "w @w1", "w@w 1", "@w1", "w@w1.5", "+ w@w1", "- w@w1", "+x@w1", "-w@w8", "+ 1w@w1", "+1w @w1", "+1w@w9", "+1w@w10", "+1w@w1x", "+1x@w1", "+-1w@w1"} {
		q := `index=main | timechart span=` + value + ` count by mag | where marker=1`
		a, b := ExtractConditions(q), AnalyzeQuery(q)
		if len(a.Errors) == 0 && !a.ExpressionIncomplete || len(b.Errors) == 0 && !b.ExpressionIncomplete {
			t.Errorf("accepted malformed/unsupported %s: %+v %+v", value, a, b)
		}
	}
	for _, q := range []string{`index=main | search span="w@w1" | where marker=1`, `index=main | timechart span=1h count by mag | where marker=1`} {
		a, b := ExtractConditions(q), AnalyzeQuery(q)
		if len(a.Errors) > 0 || len(b.Errors) > 0 || a.ExpressionIncomplete || b.ExpressionIncomplete {
			t.Errorf("control %s: %+v %+v", q, a, b)
		}
	}
}

func TestTimechartWeekSnapNestedAndLimits(t *testing.T) {
	q := `index=main | append [ search index=child | timechart span=-w@w1 count by mag | where marker=1 ] | where ok=1`
	a, b := ExtractConditions(q), AnalyzeQuery(q)
	if len(a.Errors) > 0 || len(b.Errors) > 0 || len(a.Joins) != 1 || len(b.Joins) != 1 || a.Joins[0].Subsearch == nil || b.Joins[0].Subquery == nil {
		t.Fatalf("missing child %+v %+v", a, b)
	}
	c, d := a.Joins[0].Subsearch, b.Joins[0].Subquery
	if c.ExpressionIncomplete || d.ExpressionIncomplete || c.Dataflow == nil || d.Dataflow == nil || c.Dataflow.Complete || d.Dataflow.Complete || len(c.Dataflow.Stages) != 3 || strings.TrimSpace(c.Dataflow.Stages[1].Source) != `timechart span=-w@w1 count by mag` || len(c.Conditions) != 2 || len(d.Conditions) != 2 {
		t.Fatalf("bad child %+v %+v", c, d)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	x, y := ExtractConditionsContext(ctx, q), AnalyzeQueryContext(ctx, q)
	if len(x.Errors) == 0 || len(y.Errors) == 0 || len(x.Conditions) > 0 || len(y.Conditions) > 0 || x.Dataflow != nil || y.Dataflow != nil {
		t.Fatalf("partial cancellation %+v %+v", x, y)
	}
	for _, configure := range []func(*parseLimits){func(l *parseLimits) { l.maxTokens = 2 }, func(l *parseLimits) { l.maxWork = 1 }, func(l *parseLimits) { l.maxOutputItems = 0 }} {
		l := defaultParseLimits()
		configure(&l)
		x, y := extractConditionsContext(context.Background(), q, l), analyzeQueryContext(context.Background(), q, l)
		if len(x.Errors) == 0 || len(y.Errors) == 0 || len(x.Conditions) > 0 || len(y.Conditions) > 0 || x.Dataflow != nil || y.Dataflow != nil {
			t.Fatalf("partial budget failure %+v %+v", x, y)
		}
	}
}

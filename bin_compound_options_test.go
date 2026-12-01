package spl

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

// SPL1 permits logarithmic spans and relative alignment, including these
// forms: https://help.splunk.com/en/splunk-enterprise/spl-search-reference/10.2/search-commands/bin
func TestBinCompoundOptions(t *testing.T) {
	for _, stage := range []string{
		`bin _time span=12h aligntime=@d+3h`,
		`bin aligntime=@d-3h _time span=12h`,
		`bin _time aligntime=@d`,
		`bin size span=2log10`,
		`bin span=2.5log10 size as binned`,
		`bucket size span=1log1.5 as binned`,
	} {
		t.Run(stage, func(t *testing.T) {
			q := `index=main | ` + stage + ` | where size=20`
			a, b := ExtractConditions(q), AnalyzeQuery(q)
			check := func(api string, errors []string, incomplete bool, flow *QueryDataflow, conditions []Condition) {
				t.Helper()
				if len(errors) > 0 || incomplete || flow == nil || flow.Complete || len(flow.Stages) != 3 || strings.TrimSpace(flow.Stages[1].Source) != stage || flow.Stages[1].Effect != "opaque" || len(conditions) != 2 || conditions[1].Field != "size" || conditions[1].FieldBinding == nil || conditions[1].FieldBinding.Kind != "unknown" {
					t.Fatalf("%s: errors=%v incomplete=%v flow=%+v conditions=%+v", api, errors, incomplete, flow, conditions)
				}
			}
			check("extract", a.Errors, a.ExpressionIncomplete, a.Dataflow, a.Conditions)
			check("analyze", b.Errors, b.ExpressionIncomplete, b.Dataflow, b.Conditions)
			raw, err := json.Marshal(a)
			if err != nil {
				t.Fatal(err)
			}
			var aj ParseResult
			if err = json.Unmarshal(raw, &aj); err != nil {
				t.Fatal(err)
			}
			check("extract JSON", aj.Errors, aj.ExpressionIncomplete, aj.Dataflow, aj.Conditions)
			raw, err = json.Marshal(b)
			if err != nil {
				t.Fatal(err)
			}
			var bj SemanticQuery
			if err = json.Unmarshal(raw, &bj); err != nil {
				t.Fatal(err)
			}
			check("analyze JSON", bj.Errors, bj.ExpressionIncomplete, bj.Dataflow, bj.Conditions)
		})
	}
}

func TestBinCompoundUnsupportedOrMalformed(t *testing.T) {
	for _, stage := range []string{`bin size span=0log10`, `bin size span=2log2`, `bin size span=2log1.5`, `bin span=2.5log1`, `bin span=log1.0`, `bin size span=2.5 log10`, `bin _time aligntime=@d +3h`, `bin _time aligntime=@d+ 3h`, `bin _time aligntime=@invalid`, `bin _time aligntime=@w0`} {
		q := `index=main | ` + stage + ` | where size=20`
		a, b := ExtractConditions(q), AnalyzeQuery(q)
		if len(a.Errors) == 0 && !a.ExpressionIncomplete || len(b.Errors) == 0 && !b.ExpressionIncomplete {
			t.Errorf("unsupported or malformed certified: %s extract=%+v analyze=%+v", q, a, b)
		}
	}
}

func TestBinCompoundNestedAndControls(t *testing.T) {
	q := `index=main | append [ search index=child | bucket span=2log10 size | where size=20 ] | where ok=1`
	a, b := ExtractConditions(q), AnalyzeQuery(q)
	if len(a.Errors) > 0 || len(b.Errors) > 0 || len(a.Joins) != 1 || len(b.Joins) != 1 || a.Joins[0].Subsearch == nil || b.Joins[0].Subquery == nil {
		t.Fatalf("missing child: %+v %+v", a, b)
	}
	c, d := a.Joins[0].Subsearch, b.Joins[0].Subquery
	if c.ExpressionIncomplete || d.ExpressionIncomplete || c.Dataflow == nil || d.Dataflow == nil || c.Dataflow.Complete || d.Dataflow.Complete || strings.TrimSpace(c.Dataflow.Stages[1].Source) != `bucket span=2log10 size` || len(c.Conditions) != 2 || len(d.Conditions) != 2 {
		t.Fatalf("bad child: %+v %+v", c, d)
	}
	for _, q := range []string{`index=main | bin span=2 log10 | where log10=1`, `index=main | search span="2log10" | where aligntime="@d+3h"`, `index=main | bin size span=log10 | where size=20`, `index=main | bin _time aligntime=earliest | where size=20`} {
		a, b := ExtractConditions(q), AnalyzeQuery(q)
		if len(a.Errors) > 0 || len(b.Errors) > 0 || a.ExpressionIncomplete || b.ExpressionIncomplete {
			t.Fatalf("valid control: %s %+v %+v", q, a, b)
		}
	}
}

func TestBinCompoundLimits(t *testing.T) {
	q := `index=main | bin size span=2.5log10 | where size=20`
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	a, b := ExtractConditionsContext(ctx, q), AnalyzeQueryContext(ctx, q)
	if len(a.Errors) == 0 || len(b.Errors) == 0 || len(a.Conditions) > 0 || len(b.Conditions) > 0 || a.Dataflow != nil || b.Dataflow != nil {
		t.Fatalf("partial cancellation %+v %+v", a, b)
	}
	for _, configure := range []func(*parseLimits){func(l *parseLimits) { l.maxTokens = 2 }, func(l *parseLimits) { l.maxWork = 1 }, func(l *parseLimits) { l.maxOutputItems = 0 }} {
		l := defaultParseLimits()
		configure(&l)
		a, b := extractConditionsContext(context.Background(), q, l), analyzeQueryContext(context.Background(), q, l)
		if len(a.Errors) == 0 || len(b.Errors) == 0 || len(a.Conditions) > 0 || len(b.Conditions) > 0 || a.Dataflow != nil || b.Dataflow != nil {
			t.Fatalf("partial budget failure %+v %+v", a, b)
		}
	}
}

// Existing public generated accessors keep their signatures.
var _ func(*BucketOptionContext) antlr.TerminalNode = (*BucketOptionContext).NUMBER
var _ func(*BucketOptionContext) antlr.TerminalNode = (*BucketOptionContext).TIME_SPAN
var _ func(*BucketOptionContext, int) antlr.TerminalNode = (*BucketOptionContext).IDENTIFIER

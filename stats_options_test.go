package spl

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// https://help.splunk.com/en/splunk-enterprise/search/spl-search-reference/9.4/search-commands/stats
// https://help.splunk.com/en/splunk-enterprise/search/spl-search-reference/10.2/search-commands/eventstats
func TestStatsOptionsPreserveAggregateAndFieldScopes(t *testing.T) {
	for _, tc := range []struct{ name, stage, scope string }{
		{"partitions", `stats partitions=2 count AS n BY host`, "closed"},
		{"allnum", `stats allnum=true avg(bytes) AS n BY host`, "closed"},
		{"delimiter", `stats delim="," values(user) AS n BY host`, "closed"},
		{"dedup", `stats count AS n BY host dedup_splitvals=true`, "closed"},
		{"combined", `stats partitions=2 allnum=f delim="|" values(user) AS n BY host dedup_splitvals=t`, "closed"},
		{"eventstats allnum", `eventstats allnum=true avg(bytes) AS n BY host`, "inherit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			query := `search index=main | ` + tc.stage + ` | where n > 1`
			for name, result := range map[string]*ParseResult{"extract": ExtractConditions(query), "extract context": ExtractConditionsContext(context.Background(), query)} {
				if len(result.Errors) > 0 || result.ExpressionIncomplete || result.Expression == nil || result.Dataflow == nil || !result.Dataflow.Complete {
					t.Errorf("%s errors=%v warnings=%v incomplete=%t dataflow=%+v", name, result.Errors, result.Warnings, result.ExpressionIncomplete, result.Dataflow)
					continue
				}
				if len(result.Aggregations) != 1 || result.Aggregations[0].Column != "n" || result.Aggregations[0].BindingID == "" || len(result.GroupByFields) != 1 || result.GroupByFields[0] != "host" {
					t.Errorf("%s aggregations=%+v groups=%v", name, result.Aggregations, result.GroupByFields)
				}
				if result.Dataflow.Scopes[2].Mode != tc.scope || !strings.Contains(result.Dataflow.Stages[1].Source, tc.stage) {
					t.Errorf("%s scopes=%+v stage=%+v", name, result.Dataflow.Scopes, result.Dataflow.Stages[1])
				}
				data, err := json.Marshal(result)
				if err != nil {
					t.Fatal(err)
				}
				var decoded ParseResult
				if err = json.Unmarshal(data, &decoded); err != nil {
					t.Fatal(err)
				}
				if decoded.Dataflow == nil || !decoded.Dataflow.Complete || decoded.Expression == nil || len(decoded.Aggregations) != 1 || decoded.Aggregations[0].Column != "n" {
					t.Errorf("%s JSON=%s", name, data)
				}
			}
			for name, result := range map[string]*SemanticQuery{"analyze": AnalyzeQuery(query), "analyze context": AnalyzeQueryContext(context.Background(), query)} {
				if len(result.Errors) > 0 || result.ExpressionIncomplete || result.Expression == nil || result.Dataflow == nil || !result.Dataflow.Complete || len(result.Aggregations) != 1 || result.Aggregations[0].Column != "n" {
					t.Errorf("%s errors=%v warnings=%v incomplete=%t aggregations=%+v dataflow=%+v", name, result.Errors, result.Warnings, result.ExpressionIncomplete, result.Aggregations, result.Dataflow)
					continue
				}
				data, err := json.Marshal(result)
				if err != nil {
					t.Fatal(err)
				}
				var decoded SemanticQuery
				if err = json.Unmarshal(data, &decoded); err != nil {
					t.Fatal(err)
				}
				if decoded.Dataflow == nil || !decoded.Dataflow.Complete || decoded.Expression == nil || len(decoded.Aggregations) != 1 || decoded.Aggregations[0].Column != "n" {
					t.Errorf("%s JSON=%s", name, data)
				}
			}
		})
	}
}

func TestStatsOptionsRejectUnknownOrMalformed(t *testing.T) {
	for _, stage := range []string{`stats madeup=1 count by host`, `stats allnum=maybe avg(bytes) AS n by host`, `stats partitions=-1 count by host`, `stats count by host dedup_splitvals=maybe`, `eventstats partitions=2 count by host`} {
		q := `search index=main | ` + stage + ` | where host="x"`
		p, s := ExtractConditions(q), AnalyzeQuery(q)
		if (len(p.Errors) == 0 && !strings.Contains(stage, "partitions=-1")) || !p.ExpressionIncomplete || p.Expression != nil || p.Dataflow != nil && p.Dataflow.Complete {
			t.Errorf("extract accepted %s: %+v", stage, p)
		}
		if (len(s.Errors) == 0 && !strings.Contains(stage, "partitions=-1")) || !s.ExpressionIncomplete || s.Expression != nil || s.Dataflow != nil && s.Dataflow.Complete {
			t.Errorf("analyze accepted %s: %+v", stage, s)
		}
	}
}

func TestStatsOptionBooleanFormsAndFieldNameAmbiguity(t *testing.T) {
	for _, value := range []string{"true", "false", "t", "f", "TRUE", "False", "yes", "no", "1", "0"} {
		for _, stage := range []string{`stats allnum=` + value + ` avg(allnum) AS partitions BY dedup_splitvals`, `stats count AS allnum BY partitions dedup_splitvals=` + value, `eventstats allnum=` + value + ` avg(allnum) AS partitions BY dedup_splitvals`} {
			query := `search index=main | ` + stage + ` | where partitions > 1`
			p, s := ExtractConditions(query), AnalyzeQuery(query)
			if len(p.Errors) > 0 || p.ExpressionIncomplete || p.Dataflow == nil || !p.Dataflow.Complete || len(p.Aggregations) != 1 {
				t.Errorf("extract %s: errors=%v warnings=%v aggs=%+v", stage, p.Errors, p.Warnings, p.Aggregations)
			}
			if len(s.Errors) > 0 || s.ExpressionIncomplete || s.Dataflow == nil || !s.Dataflow.Complete || len(s.Aggregations) != 1 {
				t.Errorf("analyze %s: errors=%v warnings=%v aggs=%+v", stage, s.Errors, s.Warnings, s.Aggregations)
			}
		}
	}
	for _, stage := range []string{`stats count AS allnum BY dedup_splitvals`, `stats count AS partitions BY delim`, `stats count AS dedup_splitvals BY allnum`, `eventstats avg(allnum) AS delim BY partitions`} {
		q := `search index=main | ` + stage
		p := ExtractConditions(q)
		if len(p.Errors) > 0 || p.ExpressionIncomplete || p.Dataflow == nil || !p.Dataflow.Complete || len(p.Aggregations) != 1 {
			t.Errorf("%s: errors=%v warnings=%v aggs=%+v", stage, p.Errors, p.Warnings, p.Aggregations)
		}
	}
}

func TestStatsOptionsBudgetsAndCancellation(t *testing.T) {
	query := `search index=main | stats allnum=true avg(bytes) AS n BY host dedup_splitvals=true | where n > 1`
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for name, errors := range map[string][]string{"extract": ExtractConditionsContext(ctx, query).Errors, "analyze": AnalyzeQueryContext(ctx, query).Errors} {
		if !strings.Contains(strings.Join(errors, " "), "context canceled") {
			t.Errorf("%s errors=%v", name, errors)
		}
	}
	limits := defaultParseLimits()
	limits.maxWork = 1
	for name, errors := range map[string][]string{"extract": extractConditionsContext(context.Background(), query, limits).Errors, "analyze": analyzeQueryContext(context.Background(), query, limits).Errors} {
		if !strings.Contains(strings.Join(errors, " "), "work budget") {
			t.Errorf("%s errors=%v", name, errors)
		}
	}
}

func TestStatsOptionsNestedOwnerAndSource(t *testing.T) {
	query := `search index=main | join host [ search index=other | stats allnum=true avg(bytes) AS n BY host dedup_splitvals=true | where n>1 ]`
	parsed := ExtractConditions(query)
	if len(parsed.Errors) > 0 || len(parsed.Joins) != 1 || parsed.Joins[0].Subsearch == nil {
		t.Fatalf("parent: %+v", parsed)
	}
	child := parsed.Joins[0].Subsearch
	if len(child.Errors) > 0 || child.ExpressionIncomplete || child.Dataflow == nil || !child.Dataflow.Complete || len(child.Aggregations) != 1 || child.Aggregations[0].Column != "n" || !strings.Contains(child.Dataflow.Stages[1].Source, `stats allnum=true avg(bytes) AS n BY host dedup_splitvals=true`) {
		t.Fatalf("child: %+v", child)
	}
	if len(parsed.Aggregations) != 0 {
		t.Errorf("child aggregate leaked into parent: %+v", parsed.Aggregations)
	}
	semantic := AnalyzeQuery(query)
	if len(semantic.Errors) > 0 || len(semantic.Subsearches) != 1 || semantic.Subsearches[0] == nil {
		t.Fatalf("semantic parent: %+v", semantic)
	}
	if s := semantic.Subsearches[0]; len(s.Errors) > 0 || s.ExpressionIncomplete || s.Dataflow == nil || !s.Dataflow.Complete || len(s.Aggregations) != 1 || s.Aggregations[0].Column != "n" {
		t.Fatalf("semantic child: %+v", s)
	}
}

func TestStatsOptionUnicodeSourceAndEscapedDelimiter(t *testing.T) {
	query := `search index=main | eval label="é" | stats delim="\\|" values(user) AS n BY host | where n="x"`
	p, s := ExtractConditions(query), AnalyzeQuery(query)
	for name, flow := range map[string]*QueryDataflow{"extract": p.Dataflow, "analyze": s.Dataflow} {
		if flow == nil || !flow.Complete || len(flow.Stages) < 3 || !strings.Contains(flow.Stages[2].Source, `stats delim="\\|" values(user) AS n BY host`) {
			t.Errorf("%s: flow=%+v errors=%v/%v", name, flow, p.Errors, s.Errors)
		}
	}
}

func TestStatsOptionsShareWorkAndOutputBudgets(t *testing.T) {
	query := `search index=main | stats delim="long delimiter" allnum=yes values(user) AS n BY host dedup_splitvals=1 | where n="x"`
	budget, cancel := newParseBudget(context.Background(), defaultParseLimits())
	parsed := extractConditionsInternal(query, budget)
	work, output := budget.work, budget.output
	cancel()
	if len(parsed.Errors) > 0 || parsed.Dataflow == nil || !parsed.Dataflow.Complete {
		t.Fatalf("baseline: %+v", parsed)
	}
	for _, tc := range []struct {
		name  string
		limit func(*parseLimits)
	}{
		{"work budget", func(l *parseLimits) { l.maxWork = work - 1 }},
		{"output items", func(l *parseLimits) { l.maxOutputItems = output - 1 }},
	} {
		limits := defaultParseLimits()
		tc.limit(&limits)
		for name, errors := range map[string][]string{"extract": extractConditionsContext(context.Background(), query, limits).Errors, "analyze": analyzeQueryContext(context.Background(), query, limits).Errors} {
			if !strings.Contains(strings.Join(errors, " "), tc.name) {
				t.Errorf("%s %s: %v", name, tc.name, errors)
			}
		}
	}
}

func TestInvalidStatsOptionInSubsearchPreservesDiagnostic(t *testing.T) {
	for _, query := range []string{
		`search index=main | join host [search index=other | stats allnum=foo avg(bytes) as n by host | where n>1]`,
		`search index=main [search index=other | stats allnum=foo avg(bytes) as n by host | where n>1]`,
	} {
		parsed, semantic := ExtractConditions(query), AnalyzeQuery(query)
		if !strings.Contains(strings.Join(parsed.Errors, " "), "invalid or unsupported stats option") || !parsed.ExpressionIncomplete || parsed.Expression != nil || parsed.Dataflow != nil || len(parsed.Subsearches) == 0 || len(parsed.Subsearches[0].Errors) == 0 {
			t.Errorf("extract: errors=%v incomplete=%t subsearches=%+v", parsed.Errors, parsed.ExpressionIncomplete, parsed.Subsearches)
		}
		if !strings.Contains(strings.Join(semantic.Errors, " "), "invalid or unsupported stats option") || !semantic.ExpressionIncomplete || semantic.Expression != nil || semantic.Dataflow != nil || len(semantic.Subsearches) == 0 || len(semantic.Subsearches[0].Errors) == 0 {
			t.Errorf("analyze: errors=%v incomplete=%t subsearches=%+v", semantic.Errors, semantic.ExpressionIncomplete, semantic.Subsearches)
		}
	}
}

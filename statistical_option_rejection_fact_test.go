package spl

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// These finite expectations are authored from the native command option
// contract. The Boolean records this checker's option rejection only; it is
// not a general claim about vendor validity.
func TestStatisticalOptionsRejectedFactAcrossPublicModels(t *testing.T) {
	const nested = `search index=main | join host [ search index=other | stats allnum=maybe avg(bytes) AS n BY host ]`
	cases := []struct {
		name       string
		query      string
		rejected   bool
		incomplete bool
		errors     []string
		flow       bool
		nested     bool
	}{
		{"eventstats unknown window", `index=security | eventstats window=3 count by User`, true, true, []string{"invalid or unsupported eventstats option"}, false, false},
		{"valid eventstats allnum", `index=security | eventstats allnum=true avg(bytes) AS n BY host`, false, false, nil, true, false},
		{"valid streamstats window", `index=security | streamstats window=3 count by User`, false, false, nil, true, false},
		{"rejected stats option", `search index=main | stats allnum=maybe avg(bytes) AS n BY host | where n>1`, true, true, []string{"invalid or unsupported stats option"}, false, false},
		{"rejected streamstats option", `search index=main | streamstats window=maybe count | where host="after"`, true, true, []string{"invalid or unsupported streamstats option"}, false, false},
		{"nested rejected stats option", nested, true, true, []string{"invalid or unsupported stats option in subsearch"}, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parsed := ExtractConditions(tc.query)
			parsedContext := ExtractConditionsContext(context.Background(), tc.query)
			semantic := AnalyzeQuery(tc.query)
			semanticContext := AnalyzeQueryContext(context.Background(), tc.query)
			assertStatisticalOptionFact(t, "ExtractConditions", parsed.StatisticalOptionsRejected, parsed.ExpressionIncomplete, parsed.Expression != nil, parsed.Errors, parsed.Dataflow != nil && parsed.Dataflow.Complete, tc)
			assertStatisticalOptionFact(t, "ExtractConditionsContext", parsedContext.StatisticalOptionsRejected, parsedContext.ExpressionIncomplete, parsedContext.Expression != nil, parsedContext.Errors, parsedContext.Dataflow != nil && parsedContext.Dataflow.Complete, tc)
			assertStatisticalOptionFact(t, "AnalyzeQuery", semantic.StatisticalOptionsRejected, semantic.ExpressionIncomplete, semantic.Expression != nil, semantic.Errors, semantic.Dataflow != nil && semantic.Dataflow.Complete, tc)
			assertStatisticalOptionFact(t, "AnalyzeQueryContext", semanticContext.StatisticalOptionsRejected, semanticContext.ExpressionIncomplete, semanticContext.Expression != nil, semanticContext.Errors, semanticContext.Dataflow != nil && semanticContext.Dataflow.Complete, tc)

			if tc.nested {
				if len(parsed.Subsearches) != 1 || !parsed.Subsearches[0].StatisticalOptionsRejected {
					t.Errorf("parsed child did not preserve rejection fact: %+v", parsed.Subsearches)
				}
				if len(semantic.Subsearches) != 1 || !semantic.Subsearches[0].StatisticalOptionsRejected {
					t.Errorf("semantic child did not preserve rejection fact: %+v", semantic.Subsearches)
				}
			}
			assertStatisticalOptionJSON(t, parsed, &ParseResult{})
			assertStatisticalOptionJSON(t, parsedContext, &ParseResult{})
			assertStatisticalOptionJSON(t, semantic, &SemanticQuery{})
			assertStatisticalOptionJSON(t, semanticContext, &SemanticQuery{})
		})
	}
}

func TestStatisticalOptionsRejectedFactIgnoresFailuresOutsideOptionGate(t *testing.T) {
	query := `index=security | eventstats window=3 count by User`
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	parsed := ExtractConditionsContext(canceled, query)
	semantic := AnalyzeQueryContext(canceled, query)
	if parsed.StatisticalOptionsRejected || semantic.StatisticalOptionsRejected || !reflect.DeepEqual(parsed.Errors, []string{"context canceled"}) || !reflect.DeepEqual(semantic.Errors, []string{"context canceled"}) {
		t.Fatalf("cancellation synthesized option rejection: parsed=%+v semantic=%+v", parsed, semantic)
	}

	limits := defaultParseLimits()
	limits.maxWork = 1
	parsed = extractConditionsContext(context.Background(), query, limits)
	semantic = analyzeQueryContext(context.Background(), query, limits)
	if parsed.StatisticalOptionsRejected || semantic.StatisticalOptionsRejected || len(parsed.Errors) == 0 || !strings.Contains(strings.Join(parsed.Errors, " "), "work budget") || len(semantic.Errors) == 0 || !strings.Contains(strings.Join(semantic.Errors, " "), "work budget") {
		t.Fatalf("resource failure synthesized option rejection: parsed=%+v semantic=%+v", parsed, semantic)
	}

	for name, query := range map[string]string{
		"generic parser failure":    `search index=main | where host =`,
		"ordinary incomplete query": `search index=main | stats ???`,
	} {
		p, s := ExtractConditions(query), AnalyzeQuery(query)
		if p.StatisticalOptionsRejected || s.StatisticalOptionsRejected || !p.ExpressionIncomplete || !s.ExpressionIncomplete || p.Expression != nil || s.Expression != nil {
			t.Errorf("%s synthesized option rejection: parsed=%+v semantic=%+v", name, p, s)
		}
	}
	if got := ExtractConditions(`search index=main | where host =`).Errors; !reflect.DeepEqual(got, []string{"no viable alternative at input 'host='"}) {
		t.Errorf("generic syntax diagnostic changed: %q", got)
	}
}

func assertStatisticalOptionFact(t *testing.T, name string, gotRejected, gotIncomplete, gotExpression bool, gotErrors []string, gotFlow bool, tc struct {
	name       string
	query      string
	rejected   bool
	incomplete bool
	errors     []string
	flow       bool
	nested     bool
}) {
	t.Helper()
	if gotRejected != tc.rejected || gotIncomplete != tc.incomplete || tc.incomplete && gotExpression || !reflect.DeepEqual(gotErrors, tc.errors) || gotFlow != tc.flow {
		t.Errorf("%s: rejected=%t incomplete=%t expression=%t errors=%q flow=%t; want rejected=%t incomplete=%t incomplete implies expression nil errors=%q flow=%t", name, gotRejected, gotIncomplete, gotExpression, gotErrors, gotFlow, tc.rejected, tc.incomplete, tc.errors, tc.flow)
	}
}

func assertStatisticalOptionJSON[T interface {
	~*ParseResult | ~*SemanticQuery
}](t *testing.T, value T, out T) {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal typed JSON: %v", err)
	}
	if err := json.Unmarshal(data, out); err != nil {
		t.Fatalf("unmarshal typed JSON: %v", err)
	}
	var got, want bool
	switch decoded := any(out).(type) {
	case *ParseResult:
		got = decoded.StatisticalOptionsRejected
		want = any(value).(*ParseResult).StatisticalOptionsRejected
	case *SemanticQuery:
		got = decoded.StatisticalOptionsRejected
		want = any(value).(*SemanticQuery).StatisticalOptionsRejected
	}
	if got != want {
		t.Errorf("typed JSON lost rejection fact: json=%s got=%t want=%t", data, got, want)
	}
}

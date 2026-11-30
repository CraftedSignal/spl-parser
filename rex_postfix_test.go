package spl

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// https://help.splunk.com/en/splunk-enterprise/search/spl2-search-reference/rex-command/rex-command-overview-syntax-and-usage
func TestRexPostfixFieldAndOffset(t *testing.T) {
	stage := `rex "(?<user>[a-z]+)" field=message max_match=3 offset_field=off`
	q := `search index=main | ` + stage + ` | where user="bob"`
	p, s := ExtractConditions(q), AnalyzeQuery(q)
	if len(p.Errors)+len(s.Errors) != 0 || p.ExpressionIncomplete || s.ExpressionIncomplete {
		t.Fatalf("valid postfix rejected: %v / %v", p.Warnings, s.Warnings)
	}
	for name, result := range map[string]struct {
		fields map[string]string
		flow   *QueryDataflow
	}{"extract": {p.ComputedFields, p.Dataflow}, "analyze": {s.ComputedFields, s.Dataflow}} {
		if result.fields["user"] != "message" || result.fields["off"] != "message" {
			t.Errorf("%s wrong capture or offset source: %v", name, result.fields)
		}
		if result.flow == nil || result.flow.Complete || len(result.flow.Stages) < 2 || result.flow.Stages[1].Effect != "opaque" || !strings.Contains(result.flow.Stages[1].Source, stage) {
			t.Errorf("%s source/opacity lost: %+v", name, result.flow)
		}
	}
	for name, value := range map[string]any{"extract": p, "analyze": s} {
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		var decoded struct {
			ComputedFields map[string]string `json:"computed_fields"`
		}
		if err := json.Unmarshal(raw, &decoded); err != nil || decoded.ComputedFields["user"] != "message" || decoded.ComputedFields["off"] != "message" {
			t.Errorf("%s JSON lost postfix field mappings: %s (%v)", name, raw, err)
		}
	}
}

func TestRexPostfixVariantsAndControls(t *testing.T) {
	for _, tc := range []struct {
		name, stage string
		fields      map[string]string
	}{
		{"default field", `rex "(?<user>[a-z]+)" max_match=0`, map[string]string{"user": "_raw"}},
		{"field postfix", `rex "(?<user>[a-z]+)" field=message`, map[string]string{"user": "message"}},
		{"offset postfix", `rex field=message "(?<user>[a-z]+)" offset_field=off`, map[string]string{"user": "message", "off": "message"}},
		{"mixed positions", `rex max_match=0 "(?<user>[a-z]+)" field="méssage" offset_field=off`, map[string]string{"user": "méssage", "off": "méssage"}},
		{"option text in regex", `rex "(?<real>field=other)" field=message`, map[string]string{"real": "message"}},
		{"commented and escaped captures", `rex "[(?<decoy>)](?<real>ok)(?#(?<phantom>x)" field=message`, map[string]string{"real": "message"}},
		{"escaped capture syntax", `rex "\(?<phantom>x\)(?<real>ok)" field=message`, map[string]string{"real": "message"}},
		{"sed no capture", `rex mode=sed "s/(?<phantom>x)/y/g" field=message`, map[string]string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := `search index=main | ` + tc.stage + ` | where user="field=message"`
			p, s := ExtractConditionsContext(context.Background(), q), AnalyzeQueryContext(context.Background(), q)
			if len(p.Errors)+len(s.Errors) != 0 || p.ExpressionIncomplete || s.ExpressionIncomplete {
				t.Fatalf("errors %v / %v warnings %v / %v", p.Errors, s.Errors, p.Warnings, s.Warnings)
			}
			for name, result := range map[string]struct {
				fields map[string]string
				flow   *QueryDataflow
			}{"extract": {p.ComputedFields, p.Dataflow}, "analyze": {s.ComputedFields, s.Dataflow}} {
				for field, want := range tc.fields {
					if result.fields[field] != want {
						t.Errorf("%s field %s: %v", name, field, result.fields)
					}
				}
				for _, field := range []string{"decoy", "phantom"} {
					if _, ok := result.fields[field]; ok {
						t.Errorf("%s invented %s: %v", name, field, result.fields)
					}
				}
				if result.flow == nil || result.flow.Complete || len(result.flow.Stages) < 2 || result.flow.Stages[1].Effect != "opaque" || !strings.Contains(result.flow.Stages[1].Source, tc.stage) {
					t.Fatalf("%s flow %+v", name, result.flow)
				}
				b, err := json.Marshal(result.flow)
				if err != nil {
					t.Fatal(err)
				}
				var decoded QueryDataflow
				if err = json.Unmarshal(b, &decoded); err != nil || decoded.Complete || decoded.Stages[1].Source != result.flow.Stages[1].Source {
					t.Errorf("%s JSON %s (%v)", name, b, err)
				}
			}
		})
	}
}

func TestRexPostfixNestedOwner(t *testing.T) {
	q := `search index=main | join host [search index=other | rex "(?<user>[a-z]+)" field=message offset_field=off | where user="bob"]`
	p, s := ExtractConditions(q), AnalyzeQuery(q)
	if len(p.Errors) > 0 || len(p.Joins) != 1 || p.Joins[0].Subsearch == nil {
		t.Fatalf("extract parent %+v", p)
	}
	child := p.Joins[0].Subsearch
	if child.ExpressionIncomplete || child.ComputedFields["user"] != "message" || child.ComputedFields["off"] != "message" || child.Dataflow == nil || child.Dataflow.Complete || len(p.ComputedFields) != 0 {
		t.Fatalf("extract owner %+v parent %+v", child, p.ComputedFields)
	}
	if len(s.Errors) > 0 || len(s.Subsearches) != 1 || s.Subsearches[0].ExpressionIncomplete || s.Subsearches[0].ComputedFields["user"] != "message" || s.Subsearches[0].ComputedFields["off"] != "message" || len(s.ComputedFields) != 0 {
		t.Fatalf("semantic owner %+v", s)
	}
}

func TestRexPostfixBudgetsAndCancellation(t *testing.T) {
	q := `search index=main | rex "(?<user>[a-z]+)" field=message offset_field=off | where user="bob"`
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p, s := ExtractConditionsContext(ctx, q), AnalyzeQueryContext(ctx, q)
	if !strings.Contains(strings.Join(p.Errors, " "), "context canceled") || !strings.Contains(strings.Join(s.Errors, " "), "context canceled") || p.Dataflow != nil || s.Dataflow != nil {
		t.Fatal("cancellation returned partial state")
	}
	limits := defaultParseLimits()
	limits.maxWork = 1
	p, s = extractConditionsContext(context.Background(), q, limits), analyzeQueryContext(context.Background(), q, limits)
	if !strings.Contains(strings.Join(p.Errors, " "), "work budget") || !strings.Contains(strings.Join(s.Errors, " "), "work budget") || p.Dataflow != nil || s.Dataflow != nil {
		t.Fatal("work budget returned partial state")
	}
	budget, done := newParseBudget(context.Background(), defaultParseLimits())
	p = extractConditionsInternal(q, budget)
	output := budget.output
	done()
	if len(p.Errors) > 0 || output < 2 {
		t.Fatalf("baseline %+v", p)
	}
	limits = defaultParseLimits()
	limits.maxOutputItems = output - 1
	p = extractConditionsContext(context.Background(), q, limits)
	if !strings.Contains(strings.Join(p.Errors, " "), "output items") || p.Expression != nil || p.Dataflow != nil {
		t.Fatalf("output limit returned partial state: %+v", p)
	}
	budget, done = newParseBudget(context.Background(), defaultParseLimits())
	s = semanticFromExtraction(extractConditionsInternal(q, budget), budget)
	output = budget.output
	done()
	if len(s.Errors) > 0 || output < 2 {
		t.Fatalf("semantic baseline %+v", s)
	}
	limits = defaultParseLimits()
	limits.maxOutputItems = output - 1
	s = analyzeQueryContext(context.Background(), q, limits)
	if !strings.Contains(strings.Join(s.Errors, " "), "output items") || s.Expression != nil || s.Dataflow != nil {
		t.Fatalf("semantic output limit returned partial state: %+v", s)
	}
}

func TestRexOptionNamesRemainOrdinarySearchFields(t *testing.T) {
	q := `search field=message max_match=0 offset_field=off | where field="message"`
	p, s := ExtractConditions(q), AnalyzeQuery(q)
	if len(p.Errors)+len(s.Errors) != 0 || p.ExpressionIncomplete || s.ExpressionIncomplete || p.Dataflow == nil || !p.Dataflow.Complete || s.Dataflow == nil || !s.Dataflow.Complete {
		t.Fatalf("ordinary search fields misclassified: %+v / %+v", p, s)
	}
}

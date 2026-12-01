package spl

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestRexValidationRejectsInvalidStages(t *testing.T) {
	for _, stage := range []string{
		`rex`, `rex field="(?<fake>x)"`, `rex offset_field="(?<fake>x)"`, `rex "(?<fake>x)" mode=bad`,
		`rex "(?<fake>x)" max_match=banana`, `rex max_match=-1 "(?<fake>x)"`, `rex "(?<fake>x)" max_match=1.5`,
		`rex "(?<fake>x)" max_match=1+2`, `rex "(?<fake>x)" "extra"`,
		`rex "(?<fake>x)" mystery=1`, `rex field=a "(?<fake>x)" field=b`,
		`rex "(?<fake>x)" max_match=1 max_match=2`,
	} {
		t.Run(stage, func(t *testing.T) {
			q := `search index=main | ` + stage + ` | where fake="x"`
			p, s := ExtractConditionsContext(context.Background(), q), AnalyzeQueryContext(context.Background(), q)
			if len(p.Errors) == 0 || !p.ExpressionIncomplete || p.Expression != nil || p.Dataflow != nil || p.ComputedFields["fake"] != "" {
				t.Errorf("extract: errors=%v incomplete=%v expression=%+v flow=%+v fields=%v", p.Errors, p.ExpressionIncomplete, p.Expression, p.Dataflow, p.ComputedFields)
			}
			if len(s.Errors) == 0 || !s.ExpressionIncomplete || s.Expression != nil || s.Dataflow != nil || s.ComputedFields["fake"] != "" {
				t.Errorf("analyze: errors=%v incomplete=%v expression=%+v flow=%+v fields=%v", s.Errors, s.ExpressionIncomplete, s.Expression, s.Dataflow, s.ComputedFields)
			}
			for name, result := range map[string]any{"extract": p, "analyze": s} {
				data, err := json.Marshal(result)
				if err != nil || !strings.Contains(string(data), `"expression_incomplete":true`) || !strings.Contains(string(data), `"errors"`) || strings.Contains(string(data), `"dataflow"`) {
					t.Errorf("%s JSON: %s (%v)", name, data, err)
				}
			}
		})
	}
}

func TestRexValidationValidControls(t *testing.T) {
	for _, stage := range []string{`rex max_match=0 field=Message "(?<User>x)" offset_field=Offset`, `rex "(?<User>x)" field=Message max_match=1`, `rex mode=sed "s/a/b/g" field=Message`, `rex "mode=bad (?<User>x)" field=Message`} {
		q := `search index=main | ` + stage + ` | where host="x"`
		p, s := ExtractConditions(q), AnalyzeQuery(q)
		if len(p.Errors)+len(s.Errors) != 0 || p.ExpressionIncomplete || s.ExpressionIncomplete || p.Dataflow == nil || s.Dataflow == nil {
			t.Errorf("%s: %v / %v", stage, p.Errors, s.Errors)
		}
	}
}

func TestRexValidationNested(t *testing.T) {
	for _, q := range []string{
		`search index=main | join host [search index=other | rex "(?<fake>x)" mode=bad]`,
		`search index=main | append [search index=other | rex "(?<fake>x)" unknown=1]`,
		`search index=main [search index=other | rex "(?<fake>x)" mode=bad]`,
		`search index=main | join host [search index=other | append [search index=third | rex field=foo]]`,
		`search index=main | where x=[search index=other | rex "(?<fake>x)" mode=bad | return fake]`,
		`search index=main | append [search index=other | stats allnum=bad count] | append [search index=third | rex field=foo]`,
	} {
		p, s := ExtractConditions(q), AnalyzeQuery(q)
		if len(p.Errors) == 0 || !p.ExpressionIncomplete || p.Dataflow != nil || !strings.Contains(strings.Join(p.Errors, " "), "rex") {
			t.Errorf("extract %s: errors=%v incomplete=%v flow=%+v", q, p.Errors, p.ExpressionIncomplete, p.Dataflow)
		}
		if len(s.Errors) == 0 || !s.ExpressionIncomplete || s.Dataflow != nil || !strings.Contains(strings.Join(s.Errors, " "), "rex") {
			t.Errorf("analyze %s: errors=%v incomplete=%v flow=%+v", q, s.Errors, s.ExpressionIncomplete, s.Dataflow)
		}
	}
}

func TestRexValidationPreservesPriorMetadata(t *testing.T) {
	q := `search index=main | eval earlier=host | rex "(?<fake>x)" offset_field=off mode=bad | where earlier="x"`
	p, s := ExtractConditions(q), AnalyzeQuery(q)
	for name, fields := range map[string]map[string]string{"extract": p.ComputedFields, "analyze": s.ComputedFields} {
		if fields["earlier"] != "host" || fields["fake"] != "" || fields["off"] != "" {
			t.Errorf("%s: computed fields = %v", name, fields)
		}
	}
}

func TestRexValidationStopsAtPipelineBoundary(t *testing.T) {
	for _, tc := range []struct {
		query       string
		wantCapture bool
	}{
		{`search index=main | rex "(?<found>x)" | where x=`, false},
		{"search index=main | rex \"(?<found>x)\" ``` comment ``` | where x=1", true},
	} {
		for name, p := range map[string]*ParseResult{"extract": ExtractConditions(tc.query), "extract context": ExtractConditionsContext(context.Background(), tc.query)} {
			if strings.Contains(strings.Join(p.Errors, " "), "rex") || tc.wantCapture && p.ComputedFields["found"] != "_raw" {
				t.Errorf("%s query %s: errors=%v fields=%v", name, tc.query, p.Errors, p.ComputedFields)
			}
		}
	}
}

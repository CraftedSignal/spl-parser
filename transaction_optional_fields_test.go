package spl

import (
	"context"
	"reflect"
	"testing"
)

func TestTransactionOptionalGroupingFields(t *testing.T) {
	for _, tc := range []struct {
		stage  string
		groups []string
	}{
		{`transaction endswith=eval(first!=last)`, nil},
		{`transaction maxspan=30s`, nil},
		{`transaction name=web_purchase`, nil},
		{`transaction startswith="login"`, nil},
		{`transaction`, nil},
		{`transaction maxspan`, []string{"maxspan"}},
		{`transaction endswith`, []string{"endswith"}},
		{`transaction maxspan endswith=eval(first!=last)`, []string{"maxspan"}},
		{`transaction session_id maxspan=30s`, []string{"session_id"}},
		{`transaction maxspan, endswith maxspan=30s`, []string{"maxspan", "endswith"}},
	} {
		t.Run(tc.stage, func(t *testing.T) {
			query := `index=main | ` + tc.stage + ` | where duration>10 | reverse`
			stages, err := ClassifyPipelineStagesContext(context.Background(), query)
			if err != nil || len(stages) != 4 {
				t.Fatalf("lost pipeline: stages=%+v err=%v", stages, err)
			}
			if stages[1].OriginalText != tc.stage || stages[1].CommandType != "transaction" {
				t.Fatalf("authored transaction lost: %+v", stages[1])
			}
			parsed, analyzed := ExtractConditions(query), AnalyzeQuery(query)
			if len(parsed.Errors) != 0 || len(analyzed.Errors) != 0 {
				t.Fatalf("parse errors: extract=%v analyze=%v", parsed.Errors, analyzed.Errors)
			}
			if !reflect.DeepEqual(analyzed.GroupByFields, tc.groups) {
				t.Errorf("analyzer grouping fields=%v want %v", analyzed.GroupByFields, tc.groups)
			}
			if !reflect.DeepEqual(parsed.GroupByFields, tc.groups) {
				t.Errorf("grouping fields=%v want %v", parsed.GroupByFields, tc.groups)
			}
			for name, result := range map[string]struct {
				conditions []Condition
				flow       *QueryDataflow
			}{"extract": {parsed.Conditions, parsed.Dataflow}, "analyze": {analyzed.Conditions, analyzed.Dataflow}} {
				if len(result.conditions) != 2 || !hasConditionField(result.conditions, "index") || !hasConditionField(result.conditions, "duration") {
					t.Errorf("%s lost downstream filter or invented option predicate: %+v", name, result.conditions)
				}
				if result.flow == nil || result.flow.Complete || len(result.flow.Stages) != 4 || result.flow.Stages[1].Effect != "opaque" || len(result.flow.Stages[1].BindingIDs) != 0 {
					t.Errorf("%s transaction must remain opaque: %+v", name, result.flow)
				}
			}
		})
	}
}

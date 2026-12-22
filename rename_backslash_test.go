package spl

import (
	"context"
	"testing"
)

func TestRenameBackslash(t *testing.T) {
	for _, tc := range []struct {
		name  string
		query string
		valid bool
		stage string
	}{
		{name: "escaped pairs", query: `index=x | rename http\\:* AS localhost:*`, valid: true, stage: `rename http\\:* AS localhost:*`},
		{name: "four backslashes", query: `index=x | rename http\\\\:* AS localhost:*`, valid: true, stage: `rename http\\\\:* AS localhost:*`},
		{name: "three backslashes", query: `index=x | rename http\\\:* AS localhost:*`, valid: false},
		{name: "ordinary wildcard", query: `index=x | rename EU* AS EMEA*`, valid: true, stage: `rename EU* AS EMEA*`},
		{name: "colon wildcard outside rename", query: `index=x | where http:*`, valid: false},
		{name: "unequal wildcard counts", query: `index=x | rename http\\:* AS localhost`, valid: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stages, err := ClassifyPipelineStagesContext(context.Background(), tc.query)
			if tc.valid {
				if err != nil || len(stages) == 0 {
					t.Fatalf("expected complete classification; stages=%v err=%v", stages, err)
				}
				if native := transactionNativeErrors(tc.query); len(native) != 0 {
					t.Fatalf("native errors: %v", native)
				}
				for api, view := range statsAliasViews(t, tc.query) {
					if view.ExpressionIncomplete || view.Dataflow == nil {
						t.Errorf("%s incomplete authoritative result: %+v", api, view)
						continue
					}
					stage := view.Dataflow.Stages[1]
					if stage.Source != " "+tc.stage || stage.Effect != "opaque" || len(stage.BindingIDs) != 0 {
						t.Errorf("%s rename stage: %+v", api, stage)
					}
					for _, binding := range view.Dataflow.Bindings {
						if binding.StageID == stage.ID {
							t.Errorf("%s fabricated rename binding: %+v", api, binding)
						}
					}
				}
				if aliases := ExtractConditions(tc.query).FieldAliases; len(aliases) != 0 {
					t.Errorf("concrete field aliases: %v", aliases)
				}
			} else {
				if err == nil && len(stages) > 0 {
					t.Errorf("invalid control classified: %v", stages)
				}
				for api, view := range statsAliasViews(t, tc.query) {
					if !view.ExpressionIncomplete || view.Dataflow != nil {
						t.Errorf("%s invalid control retained authoritative result: %+v", api, view)
					}
				}
			}
		})
	}
}

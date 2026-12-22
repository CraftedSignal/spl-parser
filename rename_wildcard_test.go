package spl

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// Official SPL1 rename Usage requires identical asterisk counts, including
// quoted field names. These authored expectations do not expand runtime fields.
// https://help.splunk.com/en/splunk-enterprise/spl-search-reference/10.6/search-commands/rename
// Removing native validation, accepting recovered operands, clearing native
// errors during portable recovery, or changing child ownership breaks this lane.
func TestRenameWildcardCountFinite(t *testing.T) {
	// Exhaust the nine independently expected quoted count pairs 0..2.
	for _, tc := range []struct {
		source, destination string
		invalid             bool
	}{
		{`"EU"`, `"EMEA"`, false}, {`"EU"`, `"EMEA*"`, true}, {`"EU"`, `"EMEA**"`, true},
		{`"EU*"`, `"EMEA"`, true}, {`"EU*"`, `"EMEA*"`, false}, {`"EU*"`, `"EMEA**"`, true},
		{`"EU**"`, `"EMEA"`, true}, {`"EU**"`, `"EMEA*"`, true}, {`"EU**"`, `"EMEA**"`, false},
	} {
		stage := "rename " + tc.source + " AS " + tc.destination
		t.Run(stage, func(t *testing.T) {
			checkRenameWildcard(t, stage, tc.invalid, tc.source != `"EU"` || tc.destination != `"EMEA"`)
		})
	}
}

func TestRenameWildcardCountAuthoredControls(t *testing.T) {
	for _, tc := range []struct {
		stage           string
		invalid, opaque bool
	}{
		{`rename EU AS EMEA`, false, false},
		{`rename EU* AS EMEA`, true, true}, {`rename EU AS EMEA*`, true, true},
		{`rename EU* AS EMEA*`, false, true},
		{`rename "EU region*" AS "EMEA region*"`, false, true},
		{`rename "EU region*" AS "EMEA region"`, true, true},
		{`rename "EU\"*" AS "EMEA\"*"`, false, true},
		{`ReNaMe EU* as EMEA, foo AS bar`, true, true},
		{`rename foo AS bar EU* AS EMEA`, true, true},
		{`rename EU* AS EMEA, foo* AS bar`, true, true},
		{"rename EU*\tAS\tEMEA* foo AS bar", false, true},
		{`rename EU* AS "EMEA*", foo AS bar`, false, true},
	} {
		t.Run(tc.stage, func(t *testing.T) { checkRenameWildcard(t, tc.stage, tc.invalid, tc.opaque) })
	}
}

func checkRenameWildcard(t *testing.T, stage string, invalid, opaque bool) {
	t.Helper()
	checkRenameWildcardQuery(t, "index=main | "+stage, stage, invalid, opaque)
}

func checkRenameWildcardQuery(t *testing.T, query, stage string, invalid, opaque bool) {
	t.Helper()
	errors := transactionNativeErrors(query)
	if invalid {
		if len(errors) != 1 || !strings.Contains(errors[0], "wildcard count mismatch") {
			t.Errorf("native mismatch diagnostic: %v", errors)
		}
	} else if len(errors) != 0 {
		t.Errorf("valid native command rejected: %v", errors)
	}
	simple := ClassifyPipelineStages(query)
	stages, err := ClassifyPipelineStagesContext(context.Background(), query)
	if err != nil || (len(stages) == 0) != invalid || (len(simple) == 0) != invalid {
		t.Errorf("classification invalid=%v stages=%v simple=%v err=%v", invalid, stages, simple, err)
	}
	for api, view := range statsAliasViews(t, query) {
		if invalid {
			checkRenameWildcardRejected(t, api, view)
			continue
		}
		if len(view.Errors) != 0 || view.ExpressionIncomplete || view.Dataflow == nil {
			t.Errorf("%s valid command rejected: %+v", api, view)
			continue
		}
		if view.Dataflow.Complete == opaque || len(view.Dataflow.Stages) != 2 {
			t.Errorf("%s changed bounded lineage: %+v", api, view.Dataflow)
			continue
		}
		if strings.TrimSpace(view.Dataflow.Stages[1].Source) != stage {
			t.Errorf("%s authored rename source lost: %q", api, view.Dataflow.Stages[1].Source)
		}
	}
}

func checkRenameWildcardRejected(t *testing.T, api string, view statsAliasView) {
	t.Helper()
	if len(view.Errors) == 0 || !strings.Contains(strings.Join(view.Errors, "\n"), "wildcard count mismatch") || !view.ExpressionIncomplete || len(view.Expression) != 0 || view.Dataflow != nil {
		t.Errorf("%s native invalid rename became authoritative: %+v", api, view)
	}
}

func TestRenameWildcardCountOwnedChildren(t *testing.T) {
	for _, query := range []string{
		`index=parent [search index=child | rename EU* AS EMEA]`,
		`index=parent | append [search index=child | rename EU* AS EMEA]`,
		`index=parent | join key [search index=child | rename EU* AS EMEA]`,
	} {
		t.Run(query, func(t *testing.T) {
			assertClassifierSyntaxFailure(t, query)
			for api, view := range statsAliasViews(t, query) {
				checkRenameWildcardRejected(t, api, view)
				var child *statsAliasView
				if len(view.Subsearches) > 0 {
					child = view.Subsearches[0]
				} else if len(view.Joins) > 0 {
					child = view.Joins[0].Subquery
				}
				if child == nil {
					t.Fatalf("%s child lost: %+v", api, view)
				}
				checkRenameWildcardRejected(t, api+" child", *child)
			}
		})
	}
}

func TestRenameWildcardCountRecoveryOperands(t *testing.T) {
	for _, stage := range []string{`rename EU* AS`, `rename AS EMEA*`, `rename EU* EMEA`, `rename "EU*" AS | table x`} {
		query := "index=main | " + stage
		t.Run(stage, func(t *testing.T) {
			errors := transactionNativeErrors(query)
			if len(errors) == 0 {
				t.Fatal("malformed rename accepted")
			}
			for _, e := range errors {
				if strings.Contains(e, "wildcard count mismatch") {
					t.Errorf("recovered operands fabricated mismatch: %v", errors)
				}
			}
			assertClassifierSyntaxFailure(t, query)
			for api, v := range statsAliasViews(t, query) {
				if !v.ExpressionIncomplete || len(v.Expression) != 0 || v.Dataflow != nil {
					t.Errorf("%s recovered rename became authoritative: %+v", api, v)
				}
			}
		})
	}
}

func TestRenameWildcardCountBudgets(t *testing.T) {
	query := `index=main | rename "EU**" AS "EMEA*"`
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if r := ExtractConditionsContext(ctx, query); len(r.Errors) == 0 || len(r.Conditions) != 0 || r.Dataflow != nil {
		t.Errorf("canceled extraction: %+v", r)
	}
	if r := AnalyzeQueryContext(ctx, query); len(r.Errors) == 0 || len(r.Conditions) != 0 || r.Dataflow != nil {
		t.Errorf("canceled semantic: %+v", r)
	}
	if stages, err := ClassifyPipelineStagesContext(ctx, query); stages != nil || err == nil {
		t.Errorf("canceled classifier: %v %v", stages, err)
	}
	for _, kind := range []string{"work", "output"} {
		t.Run(kind, func(t *testing.T) {
			limits := defaultParseLimits()
			if kind == "work" {
				limits.maxWork = 1
			} else {
				limits.maxOutputItems = 1
			}
			r := extractConditionsContext(context.Background(), query, limits)
			if len(r.Errors) == 0 || !strings.Contains(fmt.Sprint(r.Errors), kind) || len(r.Conditions) != 0 || r.Dataflow != nil {
				t.Errorf("bounded extraction: %+v", r)
			}
			s := analyzeQueryContext(context.Background(), query, limits)
			if len(s.Errors) == 0 || !strings.Contains(fmt.Sprint(s.Errors), kind) || len(s.Conditions) != 0 || s.Dataflow != nil {
				t.Errorf("bounded semantic: %+v", s)
			}
		})
	}
}

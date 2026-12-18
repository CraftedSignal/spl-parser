package spl

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// Official SPL1 rename Usage forbids giving one concrete source distinct names.
// Expectations precede implementation; wildcard expansion and runtime behavior
// are outside this finite static command rule.
// https://help.splunk.com/en/splunk-enterprise/spl-search-reference/10.6/search-commands/rename
const renameDistinctDiagnostic = "rename source has multiple distinct destinations"

func TestRenameDistinctAliasFinite(t *testing.T) {
	// Exhaust the 16 pairs over two authored sources and two destinations.
	for _, source1 := range []string{"A", "D"} {
		for _, source2 := range []string{"A", "D"} {
			for _, dest1 := range []string{"B", "C"} {
				for _, dest2 := range []string{"B", "C"} {
					stage := fmt.Sprintf("rename %s AS %s, %s AS %s", source1, dest1, source2, dest2)
					invalid := source1 == source2 && dest1 != dest2
					t.Run(stage, func(t *testing.T) { checkRenameDistinctAlias(t, "index=main | "+stage, invalid) })
				}
			}
		}
	}
}

func TestRenameDistinctAliasAuthoredControls(t *testing.T) {
	for _, tc := range []struct {
		query   string
		invalid bool
	}{
		{`index=main | rename A AS B, A AS C`, true},
		{`index=main | rename A as B A as C`, true},
		{`index=main | ReNaMe A AS B, D AS E A AS C`, true},
		{`index=main | rename "source field" AS "first name", "source field" AS "second name"`, true},
		{`index=main | rename A AS B A AS B A AS C`, true},
		{`index=main | rename A AS B`, false},
		{`index=main | rename A AS B, D AS C`, false},
		{`index=main | rename A AS B | rename A AS C`, false},
		{`index=main | rename A AS B A AS B`, false},
		{`index=main | rename A AS B, a AS C`, false},
		{`index=main | rename A AS B, A AS b`, true},
		{`index=main | rename A* AS B* A* AS C*`, false},
		{`index=main | rename <<FIELD>> AS B <<FIELD>> AS C`, false},
		{`index=main | rename A AS <<FIRST>> A AS <<SECOND>>`, false},
		{`index=main | rename "A?" AS B "A?" AS C`, false},
	} {
		t.Run(tc.query, func(t *testing.T) { checkRenameDistinctAlias(t, tc.query, tc.invalid) })
	}
}

func checkRenameDistinctAlias(t *testing.T, query string, invalid bool) {
	t.Helper()
	errors := transactionNativeErrors(query)
	if invalid {
		if len(errors) != 1 || !strings.Contains(errors[0], renameDistinctDiagnostic) {
			t.Errorf("native distinct-destination rejection: %v", errors)
		}
		assertClassifierSyntaxFailure(t, query)
	} else {
		if len(errors) != 0 {
			t.Errorf("native accepted control rejected: %v", errors)
		}
		simple := ClassifyPipelineStages(query)
		stages, err := ClassifyPipelineStagesContext(context.Background(), query)
		if err != nil || len(stages) == 0 || len(simple) == 0 {
			t.Errorf("accepted control classification: %v %v %v", simple, stages, err)
		}
	}
	for api, view := range statsAliasViews(t, query) {
		if invalid {
			checkRenameDistinctRejected(t, api, view)
			continue
		}
		if len(view.Errors) != 0 || view.ExpressionIncomplete || view.Dataflow == nil {
			t.Errorf("%s accepted control changed: %+v", api, view)
		}
	}
}

func checkRenameDistinctRejected(t *testing.T, api string, view statsAliasView) {
	t.Helper()
	if len(view.Errors) == 0 || !strings.Contains(strings.Join(view.Errors, "\n"), renameDistinctDiagnostic) || !view.ExpressionIncomplete || len(view.Expression) != 0 || view.Dataflow != nil {
		t.Errorf("%s invalid rename became authoritative: %+v", api, view)
	}
}

func TestRenameDistinctAliasOwnedChildren(t *testing.T) {
	for _, query := range []string{
		`index=parent [search index=child | rename A AS B, A AS C]`,
		`index=parent | append [search index=child | rename A AS B, A AS C]`,
		`index=parent | join key [search index=child | rename A AS B, A AS C]`,
	} {
		t.Run(query, func(t *testing.T) {
			checkRenameDistinctAlias(t, query, true)
			for api, view := range statsAliasViews(t, query) {
				var child *statsAliasView
				if len(view.Subsearches) > 0 {
					child = view.Subsearches[0]
				} else if len(view.Joins) > 0 {
					child = view.Joins[0].Subquery
				}
				if child == nil {
					t.Fatalf("%s child lost: %+v", api, view)
				}
				checkRenameDistinctRejected(t, api+" child", *child)
			}
		})
	}
	// A parent's concrete source does not share the child's command-local map.
	checkRenameDistinctAlias(t, `index=parent | rename A AS B | append [search index=child | rename A AS C]`, false)
}

func TestRenameDistinctAliasRecoveryAndCountPrecedence(t *testing.T) {
	for _, stage := range []string{`rename A AS B A AS`, `rename A AS B A C`} {
		query := "index=main | " + stage
		t.Run(stage, func(t *testing.T) {
			errors := transactionNativeErrors(query)
			if len(errors) == 0 {
				t.Fatal("malformed rename accepted")
			}
			if strings.Contains(fmt.Sprint(errors), renameDistinctDiagnostic) {
				t.Errorf("recovered operands manufactured conflict: %v", errors)
			}
			assertClassifierSyntaxFailure(t, query)
			for api, view := range statsAliasViews(t, query) {
				if !view.ExpressionIncomplete || len(view.Expression) != 0 || view.Dataflow != nil || strings.Contains(fmt.Sprint(view.Errors), renameDistinctDiagnostic) {
					t.Errorf("%s recovery authoritative or fabricated conflict: %+v", api, view)
				}
			}
		})
	}
	// The first authenticated violation remains the single diagnostic owner.
	query := `index=main | rename A AS B A* AS C A AS D`
	errors := transactionNativeErrors(query)
	if len(errors) != 1 || !strings.Contains(errors[0], "rename wildcard count mismatch") {
		t.Errorf("first count policy lost: %v", errors)
	}
	for api, view := range statsAliasViews(t, query) {
		checkRenameWildcardRejected(t, api, view)
	}
	query = `index=main | rename A AS B A AS C X* AS Y`
	errors = transactionNativeErrors(query)
	if len(errors) != 1 || !strings.Contains(errors[0], renameDistinctDiagnostic) {
		t.Errorf("first distinct policy lost: %v", errors)
	}
}

func TestRenameDistinctAliasCancellationAndBudgets(t *testing.T) {
	query := `index=main | rename A AS B, A AS C`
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
	// A long exact source exercises command validation under shared work limits.
	query = "index=main | rename " + strings.Repeat("a", 256) + " AS B"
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

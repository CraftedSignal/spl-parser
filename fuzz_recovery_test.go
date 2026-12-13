package spl

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func fuzzResultHasRecoveredParserPanic(result *ParseResult) bool {
	return fuzzResultRecoveredParserPanic(result) != ""
}

// Return the diagnostic itself so a recovered child never degrades into a
// pointer address when the robustness harness reports the owning root.
func fuzzResultRecoveredParserPanic(result *ParseResult) string {
	if result == nil {
		return ""
	}
	if diagnostic := fuzzRecoveredParserPanicDiagnostic(result.Errors); diagnostic != "" {
		return diagnostic
	}
	for i, child := range result.Subsearches {
		if diagnostic := fuzzResultRecoveredParserPanic(child); diagnostic != "" {
			return fmt.Sprintf("subsearches[%d]: %s", i, diagnostic)
		}
	}
	for i, join := range result.Joins {
		if diagnostic := fuzzResultRecoveredParserPanic(join.Subsearch); diagnostic != "" {
			return fmt.Sprintf("joins[%d].subsearch: %s", i, diagnostic)
		}
	}
	return ""
}

// A recovered internal panic must fail mutation even though public parsing
// deliberately returns a nonnil result instead of propagating the panic.
func TestFuzzDetectorRejectsRecoveredParserPanic(t *testing.T) {
	recovered := ExtractConditionsContext(panicDeadlineContext{context.Background()}, `x=1`)
	if recovered == nil || len(recovered.Errors) == 0 {
		t.Fatalf("public recovery did not produce diagnostic: %+v", recovered)
	}
	for name, result := range map[string]*ParseResult{
		"root":              recovered,
		"join_child":        {Joins: []JoinInfo{{}, {Subsearch: recovered}}},
		"nested_join_child": {Joins: []JoinInfo{{Subsearch: &ParseResult{Joins: []JoinInfo{{Subsearch: recovered}}}}}},
		"subsearch_child":   {Subsearches: []*ParseResult{nil, recovered}},
		"join_in_subsearch": {Subsearches: []*ParseResult{{Joins: []JoinInfo{{Subsearch: recovered}}}}},
	} {
		t.Run(name, func(t *testing.T) {
			if !fuzzResultHasRecoveredParserPanic(result) {
				t.Fatalf("fuzz detector accepted public panic recovery: %+v", result)
			}
		})
	}
}

func TestFuzzDetectorAllowsExpectedFailures(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	limits := defaultParseLimits()
	limits.maxWork = 1
	for name, result := range map[string]*ParseResult{
		"valid":         ExtractConditions(`x=1`),
		"malformed":     ExtractConditions(`| where (`),
		"canceled":      ExtractConditionsContext(ctx, `x=1`),
		"limited":       extractConditionsContext(context.Background(), `x=1`, limits),
		"echoed_marker": {Errors: []string{`line 1: unexpected input 'parser panic: echoed query'`}},
	} {
		t.Run(name, func(t *testing.T) {
			if result == nil || (name != "valid" && len(result.Errors) == 0) {
				t.Fatalf("expected control result/diagnostic: %+v", result)
			}
			if fuzzResultHasRecoveredParserPanic(result) {
				t.Fatalf("fuzz detector rejected ordinary result: %+v", result)
			}
		})
	}
}

// These child projections embed an actual public semantic recovery result.
func TestFuzzDetectorRejectsRecoveredSemanticPanic(t *testing.T) {
	recovered := AnalyzeQueryContext(panicDeadlineContext{context.Background()}, `x=1`)
	if recovered == nil || len(recovered.Errors) == 0 {
		t.Fatalf("public semantic recovery did not produce diagnostic: %+v", recovered)
	}
	for name, result := range map[string]*SemanticQuery{
		"root":              recovered,
		"join_child":        {Joins: []SemanticJoin{{}, {Subquery: recovered}}},
		"nested_join_child": {Joins: []SemanticJoin{{Subquery: &SemanticQuery{Joins: []SemanticJoin{{Subquery: recovered}}}}}},
		"subsearch_child":   {Subsearches: []*SemanticQuery{nil, recovered}},
		"join_in_subsearch": {Subsearches: []*SemanticQuery{{Joins: []SemanticJoin{{Subquery: recovered}}}}},
		"subsearch_in_join": {Joins: []SemanticJoin{{Subquery: &SemanticQuery{Subsearches: []*SemanticQuery{recovered}}}}},
	} {
		t.Run(name, func(t *testing.T) {
			if !fuzzSemanticHasRecoveredParserPanic(result) {
				t.Fatalf("fuzz detector accepted public semantic panic recovery: %+v", result)
			}
		})
	}
}

func TestFuzzDetectorRejectsRecoveredClassifierPanic(t *testing.T) {
	stages, err := ClassifyPipelineStagesContext(panicDeadlineContext{context.Background()}, `x=1 | stats count`)
	if stages != nil || err == nil {
		t.Fatalf("public classifier recovery did not produce error: stages=%v err=%v", stages, err)
	}
	if !fuzzErrorHasRecoveredParserPanic(err) {
		t.Fatalf("fuzz detector accepted public classifier panic recovery: %v", err)
	}
}

func TestFuzzSemanticDetectorAllowsExpectedFailures(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	limits := defaultParseLimits()
	limits.maxWork = 1
	for name, result := range map[string]*SemanticQuery{
		"valid":         AnalyzeQuery(`x=1`),
		"malformed":     AnalyzeQuery(`| where (`),
		"canceled":      AnalyzeQueryContext(ctx, `x=1`),
		"limited":       analyzeQueryContext(context.Background(), `x=1`, limits),
		"echoed_marker": {Errors: []string{`line 1: unexpected input 'parser panic: echoed query'`}},
	} {
		t.Run(name, func(t *testing.T) {
			if result == nil || (name != "valid" && len(result.Errors) == 0) {
				t.Fatalf("expected semantic control result/diagnostic: %+v", result)
			}
			if fuzzSemanticHasRecoveredParserPanic(result) {
				t.Fatalf("fuzz detector rejected ordinary semantic result: %+v", result)
			}
		})
	}
	if fuzzSemanticHasRecoveredParserPanic(nil) {
		t.Fatal("absent optional semantic child classified as panic")
	}
}

func TestFuzzClassifierDetectorAllowsExpectedFailures(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	limits := defaultParseLimits()
	limits.maxWork = 1
	if stages, err := ClassifyPipelineStagesContext(context.Background(), `| where (`); stages != nil || err != nil {
		t.Fatalf("ordinary grammar rejection must allow nil classification without error: %v, %v", stages, err)
	}
	for _, query := range []string{`x=1 | stats count`, `| where (`} {
		if _, err := ClassifyPipelineStagesContext(context.Background(), query); fuzzErrorHasRecoveredParserPanic(err) {
			t.Fatalf("fuzz detector rejected ordinary classifier result: %v", err)
		}
	}
	_, canceled := ClassifyPipelineStagesContext(ctx, `x=1`)
	_, limited := classifyPipelineStagesContext(context.Background(), `x=1`, limits)
	for name, err := range map[string]error{
		"canceled":      canceled,
		"limited":       limited,
		"echoed_marker": errors.New(`line 1: unexpected input 'parser panic: echoed query'`),
	} {
		t.Run(name, func(t *testing.T) {
			if err == nil || fuzzErrorHasRecoveredParserPanic(err) {
				t.Fatalf("expected ordinary classifier rejection: %v", err)
			}
		})
	}
}

func fuzzSemanticHasRecoveredParserPanic(result *SemanticQuery) bool {
	return fuzzSemanticRecoveredParserPanic(result) != ""
}

func fuzzSemanticRecoveredParserPanic(result *SemanticQuery) string {
	if result == nil {
		return ""
	}
	if diagnostic := fuzzRecoveredParserPanicDiagnostic(result.Errors); diagnostic != "" {
		return diagnostic
	}
	for i, child := range result.Subsearches {
		if diagnostic := fuzzSemanticRecoveredParserPanic(child); diagnostic != "" {
			return fmt.Sprintf("subsearches[%d]: %s", i, diagnostic)
		}
	}
	for i, join := range result.Joins {
		if diagnostic := fuzzSemanticRecoveredParserPanic(join.Subquery); diagnostic != "" {
			return fmt.Sprintf("joins[%d].subquery: %s", i, diagnostic)
		}
	}
	return ""
}

func fuzzErrorHasRecoveredParserPanic(err error) bool {
	return err != nil && fuzzDiagnosticsHaveRecoveredParserPanic([]string{err.Error()})
}

func fuzzDiagnosticsHaveRecoveredParserPanic(diagnostics []string) bool {
	return fuzzRecoveredParserPanicDiagnostic(diagnostics) != ""
}

func fuzzRecoveredParserPanicDiagnostic(diagnostics []string) string {
	for _, diagnostic := range diagnostics {
		// Match only the reserved diagnostic item prefix, never echoed input.
		if strings.HasPrefix(diagnostic, "parser panic: ") {
			return diagnostic
		}
	}
	return ""
}

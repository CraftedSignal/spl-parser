package spl

import (
	"context"
	"strings"
	"testing"
)

func fuzzResultHasRecoveredParserPanic(result *ParseResult) bool {
	if result == nil {
		return false
	}
	for _, diagnostic := range result.Errors {
		// Match only the reserved diagnostic item prefix, never echoed input.
		if strings.HasPrefix(diagnostic, "parser panic: ") {
			return true
		}
	}
	for _, child := range result.Subsearches {
		if fuzzResultHasRecoveredParserPanic(child) {
			return true
		}
	}
	for _, join := range result.Joins {
		if fuzzResultHasRecoveredParserPanic(join.Subsearch) {
			return true
		}
	}
	return false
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

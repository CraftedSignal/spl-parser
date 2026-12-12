package spl

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestSPLRobustnessCheckerRejectsDamage(t *testing.T) {
	recovered := ExtractConditionsContext(panicDeadlineContext{context.Background()}, `x=1`)
	semanticPanic := AnalyzeQueryContext(panicDeadlineContext{context.Background()}, `x=1`)
	_, classifierPanic := ClassifyPipelineStagesContext(panicDeadlineContext{context.Background()}, `x=1`)
	for name, tc := range map[string]struct {
		parsed     *ParseResult
		semantic   *SemanticQuery
		classifier error
	}{
		"nil_extraction":           {nil, &SemanticQuery{}, nil},
		"nil_semantic":             {&ParseResult{Conditions: []Condition{}}, nil, nil},
		"nil_conditions":           {&ParseResult{}, &SemanticQuery{}, nil},
		"empty_field":              {&ParseResult{Conditions: []Condition{{Operator: "="}}}, &SemanticQuery{}, nil},
		"empty_operator":           {&ParseResult{Conditions: []Condition{{Field: "x"}}}, &SemanticQuery{}, nil},
		"recovered_extraction":     {recovered, &SemanticQuery{}, nil},
		"recovered_child":          {&ParseResult{Conditions: []Condition{}, Subsearches: []*ParseResult{recovered}}, &SemanticQuery{}, nil},
		"recovered_semantic":       {&ParseResult{Conditions: []Condition{}}, semanticPanic, nil},
		"recovered_semantic_child": {&ParseResult{Conditions: []Condition{}}, &SemanticQuery{Joins: []SemanticJoin{{Subquery: semanticPanic}}}, nil},
		"recovered_classifier":     {&ParseResult{Conditions: []Condition{}}, &SemanticQuery{}, classifierPanic},
	} {
		t.Run(name, func(t *testing.T) {
			if err := splRobustnessError(`x=1`, tc.parsed, tc.semantic, tc.classifier); err == nil {
				t.Fatal("damaged result accepted")
			}
		})
	}
}

func TestSPLRobustnessCheckerPreservesNestedDiagnostics(t *testing.T) {
	recovered := ExtractConditionsContext(panicDeadlineContext{context.Background()}, `x=1`)
	semanticPanic := AnalyzeQueryContext(panicDeadlineContext{context.Background()}, `x=1`)
	if recovered == nil || len(recovered.Errors) == 0 || semanticPanic == nil || len(semanticPanic.Errors) == 0 {
		t.Fatal("public recovery did not produce diagnostic")
	}
	for name, tc := range map[string]struct {
		parsed     *ParseResult
		semantic   *SemanticQuery
		diagnostic string
	}{
		"extraction_direct": {&ParseResult{Conditions: []Condition{}, Subsearches: []*ParseResult{nil, recovered}}, &SemanticQuery{}, recovered.Errors[0]},
		"extraction_join":   {&ParseResult{Conditions: []Condition{}, Joins: []JoinInfo{{}, {Subsearch: recovered}}}, &SemanticQuery{}, recovered.Errors[0]},
		"semantic_direct":   {&ParseResult{Conditions: []Condition{}}, &SemanticQuery{Subsearches: []*SemanticQuery{nil, semanticPanic}}, semanticPanic.Errors[0]},
		"semantic_join":     {&ParseResult{Conditions: []Condition{}}, &SemanticQuery{Joins: []SemanticJoin{{}, {Subquery: semanticPanic}}}, semanticPanic.Errors[0]},
	} {
		t.Run(name, func(t *testing.T) {
			err := splRobustnessError(`x=1`, tc.parsed, tc.semantic, nil)
			if err == nil || !strings.Contains(err.Error(), tc.diagnostic) {
				t.Fatalf("original child diagnostic %q missing from error: %v", tc.diagnostic, err)
			}
		})
	}
}

// The native callback owns its 1..10000-byte bound. Explicit empty and long
// controls still call every API, without imposing native-only slice guarantees.
func splRobustnessError(query string, parsed *ParseResult, semantic *SemanticQuery, classifier error) error {
	if parsed == nil {
		return fmt.Errorf("ExtractConditions returned nil")
	}
	if diagnostic := fuzzResultRecoveredParserPanic(parsed); diagnostic != "" {
		return fmt.Errorf("recovered extraction panic: %s", diagnostic)
	}
	if semantic == nil {
		return fmt.Errorf("AnalyzeQuery returned nil")
	}
	if diagnostic := fuzzSemanticRecoveredParserPanic(semantic); diagnostic != "" {
		return fmt.Errorf("recovered semantic panic: %s", diagnostic)
	}
	if fuzzErrorHasRecoveredParserPanic(classifier) {
		return fmt.Errorf("recovered classifier panic: %w", classifier)
	}
	if len(query) > 0 && len(query) <= 10000 && parsed.Conditions == nil {
		return fmt.Errorf("Conditions slice is nil")
	}
	for i, c := range parsed.Conditions {
		if c.Field == "" || c.Operator == "" {
			return fmt.Errorf("condition %d has empty field/operator: %+v", i, c)
		}
	}
	return nil
}

func runSPLRobustness(query string) (parsed *ParseResult, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("escaping panic: %v", r)
		}
	}()
	parsed = ExtractConditions(query)
	semantic := AnalyzeQuery(query)
	_, classifier := ClassifyPipelineStagesContext(context.Background(), query)
	return parsed, splRobustnessError(query, parsed, semantic, classifier)
}

func TestSPLRobustnessCheckerAllowsExpectedRejection(t *testing.T) {
	for _, query := range []string{"", " ", "| where (", `field="` + strings.Repeat("x", 10000) + `"`} {
		t.Run(fmt.Sprintf("bytes_%d", len(query)), func(t *testing.T) {
			if _, err := runSPLRobustness(query); err != nil {
				t.Fatalf("query=%q: %v", query, err)
			}
		})
	}
	// Empty input may reject atomically with no condition slice. This exception
	// must not disable recovered-panic detection or nonempty native invariants.
	if err := splRobustnessError("", &ParseResult{Errors: []string{"empty query"}}, &SemanticQuery{Errors: []string{"empty query"}}, nil); err != nil {
		t.Fatal(err)
	}
}

const splDefaultStressSeed int64 = 123

func splStressSeed(text string, set bool) (int64, error) {
	if !set {
		return splDefaultStressSeed, nil
	}
	seed, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid SPL_STRESS_SEED %q: %w", text, err)
	}
	return seed, nil
}

func structuredStressRNG(t *testing.T) (*rand.Rand, int64) {
	t.Helper()
	if os.Getenv("SPL_STRESS") != "1" {
		t.Skip("explicit structured stress: set SPL_STRESS=1")
	}
	seed, err := splStressSeed(os.LookupEnv("SPL_STRESS_SEED"))
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("Seed: %d; replay: SPL_STRESS=1 SPL_STRESS_SEED=%d go test . -run '^%s$' -count=1 -v", seed, seed, t.Name())
	return rand.New(rand.NewSource(seed)), seed
}

func checkStructuredQuery(t *testing.T, seed int64, family string, iteration int, query string) {
	t.Helper()
	if _, err := runSPLRobustness(query); err != nil {
		evidence := fmt.Sprintf("test=%s family=%s seed=%d iteration=%d query=%q error=%v", t.Name(), family, seed, iteration, query, err)
		// The workflow retains this complete Go seed input independently of log
		// truncation. Local failures always retain full input in the test log.
		if dir := os.Getenv("SPL_STRESS_FAILURE_DIR"); dir != "" {
			path := filepath.Join(dir, t.Name()+".txt")
			if writeErr := os.MkdirAll(dir, 0700); writeErr != nil {
				t.Errorf("save failure: %v", writeErr)
			} else if writeErr = os.WriteFile(path, []byte("go test fuzz v1\nstring("+strconv.Quote(query)+")\n"), 0600); writeErr != nil {
				t.Errorf("save failure: %v", writeErr)
			}
		}
		t.Fatal(evidence)
	}
}

func TestStructuredStressSeed(t *testing.T) {
	for _, tc := range []struct {
		text string
		set  bool
		want int64
		bad  bool
	}{
		{"", false, 123, false}, {"-7", true, -7, false}, {"0", true, 0, false}, {"", true, 0, true}, {"not-a-seed", true, 0, true}, {"9223372036854775808", true, 0, true},
	} {
		got, err := splStressSeed(tc.text, tc.set)
		if (err != nil) != tc.bad || (!tc.bad && got != tc.want) {
			t.Fatalf("seed %q set=%v: got=%d err=%v", tc.text, tc.set, got, err)
		}
	}
}

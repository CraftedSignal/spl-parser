package spl

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"
)

func TestCompatibilityInventoryIntegrity(t *testing.T) {
	m, err := readCorpusManifest()
	if err != nil {
		t.Fatal(err)
	}
	cases, err := readCompatibilityCorpus()
	if err != nil {
		t.Fatal(err)
	}
	if err := validateCorpus(m, cases); err != nil {
		t.Fatal(err)
	}
	if err := validateCorpus(m, cases[:len(cases)-1]); err == nil {
		t.Fatal("missing case accepted")
	}
	changed := append([]compatibilityCase(nil), cases...)
	changed[0].Query += " "
	if err := validateCorpus(m, changed); err == nil {
		t.Fatal("changed query accepted")
	}
}

type compatibilityCase = QueryEntry

type corpusManifest struct {
	SchemaVersion int               `json:"schema_version"`
	Language      string            `json:"language"`
	SourceFiles   map[string]string `json:"source_files"`
	Cases         []corpusEntry     `json:"cases"`
}
type corpusEntry struct {
	CaseID         string   `json:"case_id"`
	InputSHA       string   `json:"input_sha256"`
	Classification string   `json:"classification"`
	Provenance     string   `json:"provenance"`
	SourceCategory string   `json:"source_category"`
	DisplayName    string   `json:"display_name"`
	APIs           []string `json:"apis"`
}
type compatibilityRow struct {
	CaseID               string   `json:"case_id"`
	API                  string   `json:"api"`
	InputSHA             string   `json:"input_sha256"`
	Revision             string   `json:"parser_revision"`
	Errors               []string `json:"errors"`
	ExpressionIncomplete bool     `json:"expression_incomplete"`
	ExpressionPresent    bool     `json:"expression_present"`
	ConditionCount       int      `json:"condition_count"`
	InternalFailure      bool     `json:"internal_failure"`
	Consumption          string   `json:"consumption"`
	Correctness          string   `json:"correctness"`
	ExpectationID        *string  `json:"expectation_id"`
	EvidenceRefs         []string `json:"evidence_refs"`
	RawResult            any      `json:"raw_result"`
}

func digest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func readCorpusManifest() (m corpusManifest, err error) {
	var b []byte
	b, err = os.ReadFile(".github/real-query-corpus.json")
	if err == nil {
		err = json.Unmarshal(b, &m)
	}
	return
}
func readCompatibilityCorpus() (cases []compatibilityCase, err error) {
	var b []byte
	b, err = os.ReadFile("testdata/corpus.json")
	if err == nil {
		err = json.Unmarshal(b, &cases)
	}
	return
}
func validateCorpus(m corpusManifest, cases []compatibilityCase) error {
	if m.SchemaVersion != 1 || m.Language != "spl" || len(m.SourceFiles) != 1 || len(cases) != 201 || len(m.Cases) != len(cases) {
		return fmt.Errorf("corpus inventory mismatch")
	}
	b, err := os.ReadFile("testdata/corpus.json")
	if err != nil {
		return err
	}
	if digest(b) != m.SourceFiles["testdata/corpus.json"] {
		return fmt.Errorf("source hash mismatch")
	}
	for i, c := range cases {
		e := m.Cases[i]
		class := "unresolved"
		if c.Source != "realworld_test" && c.Source != "grammar_test" {
			return fmt.Errorf("unknown category %d", i)
		}
		if e.CaseID != fmt.Sprintf("testdata/corpus.json:%d", i) || e.InputSHA != digest([]byte(c.Query)) || e.SourceCategory != c.Source || e.DisplayName != c.Name || e.Classification != class || e.Provenance != "unresolved" || !reflect.DeepEqual(e.APIs, []string{"ExtractConditions", "AnalyzeQuery"}) {
			return fmt.Errorf("corpus case %d mismatch", i)
		}
	}
	return nil
}
func runCompatibilityCase(i int, c compatibilityCase, api, revision string) (row compatibilityRow) {
	row = compatibilityRow{CaseID: fmt.Sprintf("testdata/corpus.json:%d", i), API: api, InputSHA: digest([]byte(c.Query)), Revision: revision, Errors: []string{}, Consumption: "unverified", Correctness: "unverified", EvidenceRefs: []string{"testdata/corpus.json"}, RawResult: map[string]any{"error": "no result"}}
	defer func() {
		if r := recover(); r != nil {
			row.InternalFailure = true
			row.Errors = append(row.Errors, fmt.Sprint(r))
			row.RawResult = map[string]any{"panic": fmt.Sprint(r)}
		}
	}()
	if api == "ExtractConditions" {
		result := ExtractConditions(c.Query)
		if result == nil {
			row.InternalFailure = true
			return
		}
		row.RawResult = result
		row.ExpressionIncomplete, row.Errors = compatibilityParseDebt(result)
		row.ExpressionPresent = result.Expression != nil
		row.ConditionCount = len(result.Conditions)
		row.InternalFailure = fuzzResultHasRecoveredParserPanic(result)
	} else {
		result := AnalyzeQuery(c.Query)
		if result == nil {
			row.InternalFailure = true
			return
		}
		row.RawResult = result
		row.ExpressionIncomplete, row.Errors = compatibilitySemanticDebt(result)
		row.ExpressionPresent = result.Expression != nil
		row.ConditionCount = len(result.Conditions)
		row.InternalFailure = fuzzSemanticHasRecoveredParserPanic(result)
	}
	return
}
func TestCompatibilityReport(t *testing.T) {
	m, err := readCorpusManifest()
	if err != nil {
		t.Fatal(err)
	}
	cases, err := readCompatibilityCorpus()
	if err != nil {
		t.Fatal(err)
	}
	if err = validateCorpus(m, cases); err != nil {
		t.Fatal(err)
	}
	path := os.Getenv("SPL_COMPATIBILITY_RESULTS")
	if path == "" {
		return
	}
	rev, err := exec.Command("git", "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	enc := json.NewEncoder(f)
	for i, c := range cases {
		for _, api := range []string{"ExtractConditions", "AnalyzeQuery"} {
			if err = enc.Encode(runCompatibilityCase(i, c, api, strings.TrimSpace(string(rev)))); err != nil {
				_ = f.Close()
				t.Fatal(err)
			}
		}
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestCompatibilityContinuesAfterDiagnostic(t *testing.T) {
	cases := []compatibilityCase{{Query: `x=1 | where (`}, {Query: `x=1`}}
	rows := make([]compatibilityRow, 0, 4)
	for i, c := range cases {
		for _, api := range []string{"ExtractConditions", "AnalyzeQuery"} {
			rows = append(rows, runCompatibilityCase(i, c, api, "0123456789012345678901234567890123456789"))
		}
	}
	if len(rows[0].Errors) == 0 && !rows[0].ExpressionIncomplete {
		t.Fatal("first case did not report damage")
	}
	if len(rows) != 4 || rows[2].CaseID != "testdata/corpus.json:1" || rows[2].InternalFailure {
		t.Fatalf("second case not processed: %+v", rows)
	}
}

func TestCompatibilityNestedDebt(t *testing.T) {
	parse := &ParseResult{ComputedFields: map[string]string{"errors": "ordinary field"}, Joins: []JoinInfo{{Subsearch: &ParseResult{Subsearches: []*ParseResult{{ExpressionIncomplete: true, Errors: []string{"child diagnostic"}}}}}}}
	semantic := &SemanticQuery{ComputedFields: map[string]string{"errors": "ordinary field"}, Joins: []SemanticJoin{{Subquery: &SemanticQuery{Subsearches: []*SemanticQuery{{ExpressionIncomplete: true, Errors: []string{"child diagnostic"}}}}}}}
	for name, result := range map[string]struct {
		incomplete bool
		errors     []string
	}{
		"extract":  {func() bool { incomplete, _ := compatibilityParseDebt(parse); return incomplete }(), func() []string { _, errors := compatibilityParseDebt(parse); return errors }()},
		"semantic": {func() bool { incomplete, _ := compatibilitySemanticDebt(semantic); return incomplete }(), func() []string { _, errors := compatibilitySemanticDebt(semantic); return errors }()},
	} {
		if !result.incomplete || len(result.errors) != 1 || !strings.Contains(result.errors[0], "child diagnostic") {
			t.Fatalf("%s lost child debt: %+v", name, result)
		}
	}
	for _, result := range []struct {
		incomplete bool
		errors     []string
	}{
		func() struct {
			incomplete bool
			errors     []string
		} {
			b, e := compatibilityParseDebt(&ParseResult{ComputedFields: map[string]string{"errors": "ordinary"}})
			return struct {
				incomplete bool
				errors     []string
			}{b, e}
		}(),
		func() struct {
			incomplete bool
			errors     []string
		} {
			b, e := compatibilitySemanticDebt(&SemanticQuery{ComputedFields: map[string]string{"errors": "ordinary"}})
			return struct {
				incomplete bool
				errors     []string
			}{b, e}
		}(),
	} {
		if result.incomplete || len(result.errors) != 0 {
			t.Fatalf("ordinary field classified as debt: %+v", result)
		}
	}
	cases, err := readCompatibilityCorpus()
	if err != nil {
		t.Fatal(err)
	}
	for _, api := range []string{"ExtractConditions", "AnalyzeQuery"} {
		row := runCompatibilityCase(142, cases[142], api, "revision")
		if !row.ExpressionIncomplete {
			t.Fatalf("%s missed datamodel_coverage child", api)
		}
		control := runCompatibilityCase(182, cases[182], api, "revision")
		if len(control.Errors) != 0 {
			t.Fatalf("%s classified computed field as error: %v", api, control.Errors)
		}
	}
}

// Aggregate only native owned query edges; arbitrary result fields may be named errors.
func compatibilityParseDebt(result *ParseResult) (bool, []string) {
	errors := []string{}
	var visit func(*ParseResult, string) bool
	visit = func(node *ParseResult, path string) bool {
		if node == nil {
			return false
		}
		for _, e := range node.Errors {
			errors = append(errors, path+e)
		}
		incomplete := node.ExpressionIncomplete
		for i, child := range node.Subsearches {
			if visit(child, fmt.Sprintf("%ssubsearches[%d]: ", path, i)) {
				incomplete = true
			}
		}
		for i, join := range node.Joins {
			if visit(join.Subsearch, fmt.Sprintf("%sjoins[%d].subsearch: ", path, i)) {
				incomplete = true
			}
		}
		return incomplete
	}
	return visit(result, ""), errors
}
func compatibilitySemanticDebt(result *SemanticQuery) (bool, []string) {
	errors := []string{}
	var visit func(*SemanticQuery, string) bool
	visit = func(node *SemanticQuery, path string) bool {
		if node == nil {
			return false
		}
		for _, e := range node.Errors {
			errors = append(errors, path+e)
		}
		incomplete := node.ExpressionIncomplete
		for i, child := range node.Subsearches {
			if visit(child, fmt.Sprintf("%ssubsearches[%d]: ", path, i)) {
				incomplete = true
			}
		}
		for i, join := range node.Joins {
			if visit(join.Subquery, fmt.Sprintf("%sjoins[%d].subquery: ", path, i)) {
				incomplete = true
			}
		}
		return incomplete
	}
	return visit(result, ""), errors
}

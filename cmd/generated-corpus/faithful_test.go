package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	sigma "github.com/craftedsignal/sigma-parser"
)

func TestFaithfulRoundtripPreservesLiteralCaseAndContext(t *testing.T) {
	result := processInputEntry(1, inputQueryEntry{Query: `| where User="Admin"`})
	if result.Failure != nil {
		t.Fatal(result.Failure)
	}
	parsed := sigma.ExtractConditions(result.SigmaYAML)
	if len(parsed.Errors) > 0 || len(parsed.Conditions) != 1 || !parsed.Conditions[0].CaseSensitive {
		t.Fatalf("WHERE case semantics lost: %+v", parsed)
	}
	if !strings.HasPrefix(result.BackSPL, "| where ") {
		t.Fatalf("reverse conversion lacks WHERE context: %s", result.BackSPL)
	}
}

func TestFaithfulRoundtripKeepsBooleanTruth(t *testing.T) {
	result := processInputEntry(2, inputQueryEntry{Query: `| where (a="yes" OR b="yes") AND c="yes"`})
	if result.Failure != nil {
		t.Fatal(result.Failure)
	}
	parsed := sigma.ExtractConditions(result.SigmaYAML)
	// This is a hand-authored witness that distinguishes (A OR B) AND C from A AND B AND C.
	event := map[string]string{"a": "yes", "b": "no", "c": "yes"}
	if !literalSigmaTruth(t, parsed.Expression, event) {
		t.Fatalf("grouped Boolean witness stopped matching: %s", result.SigmaYAML)
	}
}

func TestFaithfulExcludesUnprovedForms(t *testing.T) {
	for _, q := range []string{`User="Admin"`, `| where User=OtherField`, `| where match(User,"a.b")`, `| where isnull(User)`, `| where like(User,"a\\%")`, `| where User="Admin" | stats count`, `| where User="Admin" | append [search User="Root"]`} {
		result := processInputEntry(1, inputQueryEntry{Query: q})
		if result.Failure == nil || result.Failure.Stage != "semantic_exclusion" || result.Failure.Reason == "" {
			t.Errorf("%s: expected explicit exclusion, got %+v", q, result.Failure)
		}
	}
}

func literalSigmaTruth(t *testing.T, expr *sigma.Expression, event map[string]string) bool {
	t.Helper()
	if expr == nil {
		t.Fatal("missing Sigma expression")
	}
	switch expr.Kind {
	case sigma.ExpressionCondition:
		c := expr.Condition
		if c == nil || c.Operator != "=" {
			t.Fatalf("fixture expected a literal: %+v", c)
		}
		value := event[c.Field]
		hit := value == c.Value
		if !c.CaseSensitive {
			hit = strings.EqualFold(value, c.Value)
		}
		if c.Negated {
			hit = !hit
		}
		return hit
	case sigma.ExpressionNot:
		return !literalSigmaTruth(t, expr.Children[0], event)
	case sigma.ExpressionAnd:
		for _, child := range expr.Children {
			if !literalSigmaTruth(t, child, event) {
				return false
			}
		}
		return true
	case sigma.ExpressionOr:
		for _, child := range expr.Children {
			if literalSigmaTruth(t, child, event) {
				return true
			}
		}
		return false
	default:
		t.Fatalf("unsupported fixture node: %s", expr.Kind)
	}
	return false
}

func TestSigmaDependencyIdentity(t *testing.T) {
	pinned := debug.Module{Path: "github.com/craftedsignal/sigma-parser", Version: "v0.8.0", Sum: "h1:1PyYHeWG/sKJk+IQYZZofPp6NXaVyZ55U46KMCfv7nM="}
	if err := checkSigmaDependency(&debug.BuildInfo{Deps: []*debug.Module{&pinned}}); err != nil {
		t.Fatal(err)
	}
	for _, dep := range []debug.Module{
		{Path: pinned.Path, Version: "v0.4.24", Sum: "h1:X5D99gfbQpALgzHgGrTMnTz8R5h8PatCyZwE9N4JCwQ="},
		{Path: pinned.Path, Version: pinned.Version, Sum: "wrong"},
		{Path: pinned.Path, Version: pinned.Version, Sum: pinned.Sum, Replace: &debug.Module{Path: "../sigma-parser"}},
	} {
		if err := checkSigmaDependency(&debug.BuildInfo{Deps: []*debug.Module{&dep}}); err == nil {
			t.Fatalf("accepted unpinned module: %+v", dep)
		}
	}
	if checkSigmaDependency(nil) == nil {
		t.Fatal("accepted missing build identity")
	}
}
func TestFaithfulGeneratedSeededMatrix(t *testing.T) {
	for id := int64(0); id < 250; id++ {
		r := faithfulProcess(id, generateFaithfulCase(1337, id).Query)
		if r.Failure != nil {
			t.Fatalf("id%d query%s: %+v", id, r.Query, r.Failure)
		}
	}
}
func TestInventoryModeIsExplicitlyLabeled(t *testing.T) {
	prior := verificationMode
	verificationMode = "inventory"
	defer func() { verificationMode = prior }()
	result := processInputEntry(1, inputQueryEntry{Query: `| where User="Admin"`})
	if result.Failure != nil {
		t.Fatal(result.Failure)
	}
	if result.Verification == nil || result.Verification.Level != "inventory_only" || result.Entry.VerificationLevel != "inventory_only" {
		t.Fatalf("inventory mode is not labeled: %+v", result)
	}
}

func TestBoundedIntegerRejectsResourceAmplifiers(t *testing.T) {
	for _, value := range []string{"1e1000000000", "1e-1000000000", "0e129", "0e-129", strings.Repeat("9", 1000), "1/1", "0x10", "1_000"} {
		if _, err := boundedInteger(value); err == nil {
			t.Errorf("accepted unsupported or unbounded integer %q", value)
		}
	}
}

func TestMalformedWildcardTokensFailClosed(t *testing.T) {
	for _, token := range []sigma.WildcardToken{{Kind: "unknown"}, {Kind: "star", Value: "must not disappear"}, {Kind: "any", Value: "must not disappear"}} {
		if _, err := faithfulRegex([]sigma.WildcardToken{token}, true); err == nil {
			t.Errorf("compiler accepted malformed token %+v", token)
		}
		_, err := faithfulSigmaCondition(sigma.Condition{Field: "User", WildcardValue: &sigma.WildcardOperand{Tokens: []sigma.WildcardToken{token}}}, false)
		if err == nil {
			t.Errorf("silently accepted malformed token %+v", token)
		}
	}
}

func TestFaithfulInputSourceAndExclusionAccounting(t *testing.T) {
	input := inputQueryEntry{Source: "vendor-input", Title: "Original rule", Query: `| where User="Admin"`}
	result := processInputEntry(1, input)
	if result.Failure != nil || result.Entry == nil || result.Entry.Source != input.Source || result.Entry.Name != input.Title || result.Entry.VerificationLevel != faithfulLevel {
		t.Fatalf("lost input source: %+v", result)
	}
	input.Query = `User="Admin"`
	result = processInputEntry(2, input)
	if result.Failure == nil || result.Failure.Stage != "semantic_exclusion" || result.Entry.Source != input.Source || result.Entry.VerificationLevel != "" {
		t.Fatalf("exclusion lost source or acquired a proof: %+v", result)
	}
	var counts summary
	records := 0
	writer, err := newFailureWriter("")
	if err != nil {
		t.Fatal(err)
	}
	recordFailure(result, &counts, &records, 0, writer)
	if counts.Total != 0 || counts.Excluded != 1 || counts.Failed != 1 || counts.Passed != 0 {
		t.Fatalf("excluded case counted as verified: %+v", counts)
	}
	huge := faithfulProcess(3, `| where bytes<1e1000000000`)
	if huge.Failure == nil || huge.Failure.Stage != "semantic_exclusion" {
		t.Fatalf("giant exponent was not excluded: %+v", huge)
	}
}

func TestStrictCLIClosesCorpusOnExclusion(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "input.json")
	output := filepath.Join(dir, "passed.json")
	if err := os.WriteFile(input, []byte(`[{"query":"| where User=\"Admin\""},{"query":"index=main"}]`), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "run", ".", "-input-corpus", input, "-corpus", output, "-failures", "", "-strict")
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=readonly")
	log, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("strict exclusion unexpectedly succeeded: %s", log)
	}
	if ctx.Err() != nil {
		t.Fatal(ctx.Err())
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatalf("corpus missing: %v; %s", err, log)
	}
	var entries []queryEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		t.Fatalf("strict exit left invalid corpus: %v; %s", err, data)
	}
	if len(entries) != 1 || entries[0].VerificationLevel != faithfulLevel {
		t.Fatalf("unexpected passed corpus: %+v; %s", entries, log)
	}
}

func TestDottedEvalFieldProvenance(t *testing.T) {
	unquoted := faithfulProcess(1, `| where a.b="x"`)
	if unquoted.Failure == nil || unquoted.Failure.Stage != "semantic_exclusion" || !strings.Contains(unquoted.Failure.Reason, "unquoted dotted eval field") {
		t.Fatalf("unquoted role certified as a column: %+v", unquoted)
	}
	for _, query := range []string{`| where 'a.b'="x"`, `| where ordinary="x"`, `| where match('a.b',"x")`, `| where like('a.b',"x%")`} {
		result := faithfulProcess(2, query)
		if result.Failure != nil {
			t.Fatalf("safe field excluded %s %+v", query, result.Failure)
		}
		if strings.Contains(query, "a.b") && !strings.Contains(result.BackSPL, "match('a.b',") {
			t.Fatalf("quoted field role lost: %s", result.BackSPL)
		}
	}
}

func TestDottedEvalFieldCLIExcludesOnlyUnquotedRole(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "input.json")
	output := filepath.Join(dir, "passed.json")
	failures := filepath.Join(dir, "failures.jsonl")
	source := []inputQueryEntry{{Name: "unquoted", Query: `| where a.b="x"`}, {Name: "quoted", Query: `| where 'a.b'="x"`}, {Name: "ordinary", Query: `| where ordinary="x"`}}
	encoded, err := json.Marshal(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, encoded, 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "run", ".", "-mode", "faithful", "-input-corpus", input, "-corpus", output, "-failures", failures, "-strict")
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=readonly")
	log, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("strict role exclusion succeeded: %s", log)
	}
	if ctx.Err() != nil {
		t.Fatal(ctx.Err())
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	var entries []queryEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Name != "quoted" || entries[1].Name != "ordinary" {
		t.Fatalf("wrong passed roles %+v; %s", entries, log)
	}
	data, err = os.ReadFile(failures)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "unquoted dotted eval field") || !strings.Contains(string(log), "exclusions=1") {
		t.Fatalf("missing explicit role exclusion: %s %s", data, log)
	}
}

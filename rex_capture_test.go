package spl

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestAnalyzeQueryDoesNotTreatSedRegexGroupsAsExtractedFields(t *testing.T) {
	query := `search index=main | rex mode=sed "s/(?<phantom>x)/y/" | where phantom="x"`
	semantic := AnalyzeQuery(query)

	if got := semantic.ComputedFields["phantom"]; got != "" {
		t.Fatalf("sed capture group created computed field phantom=%q; fields: %#v", got, semantic.ComputedFields)
	}
	condition, found := rexConditionByField(semantic.Conditions, "phantom")
	if !found || condition.IsComputed {
		t.Fatalf("sed pattern changed where-field lineage: %#v", semantic.Conditions)
	}
	encoded, err := json.Marshal(semantic)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), `"phantom":"_raw"`) {
		t.Fatalf("sed pattern leaked a computed field into JSON: %s", encoded)
	}
}

func TestAnalyzeQueryIgnoresNamedCaptureSyntaxInsideRegexLexicalContexts(t *testing.T) {
	for _, tc := range []struct {
		name    string
		pattern string
	}{
		{name: "character class", pattern: `[(?<phantom>)]`},
		{name: "POSIX character class", pattern: `[[:alpha:](?<phantom>)]`},
		{name: "escaped opening parenthesis", pattern: `\(?<phantom>x\)`},
		{name: "SPL escaped opening parenthesis", pattern: `\\(?<phantom>x\\)`},
		{name: "quoted literal", pattern: `\Q(?<phantom>x)\E`},
		{name: "regex comment", pattern: `(?#(?<phantom>x)`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			semantic := AnalyzeQuery(`search index=main | rex field=message "` + tc.pattern + `" | where phantom="x"`)
			if got := semantic.ComputedFields["phantom"]; got != "" {
				t.Fatalf("decoy capture created computed field phantom=%q; fields: %#v", got, semantic.ComputedFields)
			}
			condition, found := rexConditionByField(semantic.Conditions, "phantom")
			if !found || condition.IsComputed {
				t.Fatalf("decoy capture changed where-field lineage: %#v", semantic.Conditions)
			}
		})
	}
}

func TestAnalyzeQueryPreservesActualRexCaptureLineageAndModes(t *testing.T) {
	for _, tc := range []struct {
		name  string
		query string
	}{
		{name: "default mode", query: `search index=main | rex field=message "[(?<decoy>)](?<real>ok)" | where real="ok"`},
		{name: "uppercase mode key", query: `search index=main | rex MODE=sed "s/(?<phantom>x)/y/" | where phantom="x"`},
		{name: "uppercase sed enum", query: `search index=main | rex mode=SED "s/(?<phantom>x)/y/" | where phantom="x"`},
		{name: "quoted source and offset output", query: `search index=main | rex field="A\"B" offset_field=match_offsets "(?<real>ok)" | where real="ok"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			semantic := AnalyzeQuery(tc.query)
			if tc.name == "default mode" {
				if semantic.ComputedFields["real"] != "message" {
					t.Fatalf("real capture lineage missing: %#v", semantic.ComputedFields)
				}
				if _, found := semantic.ComputedFields["decoy"]; found {
					t.Fatalf("character class decoy became computed: %#v", semantic.ComputedFields)
				}
				condition, found := rexConditionByField(semantic.Conditions, "real")
				if !found || !condition.IsComputed {
					t.Fatalf("real capture condition lost computed lineage: %#v", semantic.Conditions)
				}
				return
			}
			if tc.name == "quoted source and offset output" {
				if semantic.ComputedFields["real"] != `A"B` || semantic.ComputedFields["match_offsets"] != `A"B` {
					t.Fatalf("quoted field or offset-field lineage incorrect: %#v", semantic.ComputedFields)
				}
				return
			}
			if _, found := semantic.ComputedFields["phantom"]; found {
				t.Fatalf("case-insensitive sed mode created computed field: %#v", semantic.ComputedFields)
			}
		})
	}
}

func TestAnalyzeQueryRecognizesPCRENamedGroupFormsAndExtendedComments(t *testing.T) {
	for _, tc := range []struct {
		name   string
		query  string
		want   []string
		absent []string
	}{
		{
			name:  "Perl quote-delimited name",
			query: `search index=main | rex field=message "(?'perl_name'foo)" | where perl_name="foo"`,
			want:  []string{"perl_name"},
		},
		{
			name:  "regex capture after escaped literal backslash",
			query: `search index=main | rex field=message "\\\\(?<real>ok)" | where real="ok"`,
			want:  []string{"real"},
		},
		{
			name:  "comment closes after escaped delimiter",
			query: `search index=main | rex field=message "(?#\\)(?<real>ok)" | where real="ok"`,
			want:  []string{"real"},
		},
		{
			name:   "global extended mode comment",
			query:  "search index=main | rex field=message \"(?x)(?<real>ok) # (?<phantom>x)\n\" | where real=\"ok\"",
			want:   []string{"real"},
			absent: []string{"phantom"},
		},
		{
			name:   "scoped extended mode comment",
			query:  "search index=main | rex field=message \"(?x: # (?<phantom>x)\n (?<scoped>ok))(?<real>yes)\" | where scoped=\"ok\" AND real=\"yes\"",
			want:   []string{"scoped", "real"},
			absent: []string{"phantom"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			semantic := AnalyzeQuery(tc.query)
			for _, field := range tc.want {
				if semantic.ComputedFields[field] != "message" {
					t.Errorf("expected rex field %q from message, got %#v (errors %#v)", field, semantic.ComputedFields, semantic.Errors)
				}
			}
			for _, field := range tc.absent {
				if _, found := semantic.ComputedFields[field]; found {
					t.Errorf("commented rex field %q became computed: %#v", field, semantic.ComputedFields)
				}
			}
		})
	}
}

func rexConditionByField(conditions []Condition, field string) (Condition, bool) {
	for _, condition := range conditions {
		if condition.Field == field {
			return condition, true
		}
	}
	return Condition{}, false
}

func TestAnalyzeQueryContextPreservesRexMalformedAndCancellationBehavior(t *testing.T) {
	malformed := AnalyzeQuery(`search index=main | rex field=message "(?<invalid-name>x" | where invalid="x"`)
	if _, found := malformed.ComputedFields["invalid-name"]; found {
		t.Fatalf("malformed named capture created computed field: %#v", malformed.ComputedFields)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	canceled := AnalyzeQueryContext(ctx, `search index=main | rex "(?<real>x)" | where real="x"`)
	if len(canceled.Errors) == 0 || !strings.Contains(canceled.Errors[0], "context canceled") {
		t.Fatalf("canceled analysis did not preserve cancellation error: %#v", canceled)
	}
	if len(canceled.ComputedFields) != 0 || len(canceled.Conditions) != 0 {
		t.Fatalf("canceled analysis leaked partial rex state: %#v", canceled)
	}

	oversized := AnalyzeQuery(`search index=main | rex "(?<real>x)" | where real="x" ` + strings.Repeat("x", (128<<10)+1))
	if len(oversized.Errors) == 0 || !strings.Contains(oversized.Errors[0], "input bytes") {
		t.Fatalf("oversized query did not report the input limit: %#v", oversized.Errors)
	}
	if len(oversized.ComputedFields) != 0 || len(oversized.Conditions) != 0 {
		t.Fatalf("oversized query leaked partial rex state: %#v", oversized)
	}
}

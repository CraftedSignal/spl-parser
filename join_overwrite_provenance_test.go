package spl

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestJoinOverwriteProvenance(t *testing.T) {
	for _, tc := range []struct {
		left, option string
		want         FieldProvenance
	}{
		{`eval role="main"`, `overwrite=false`, ProvenanceAmbiguous},
		{`eval role=null()`, `overwrite=false`, ProvenanceAmbiguous},
		{`table id role`, `overwrite=false`, ProvenanceAmbiguous},
		{`eval old="main" | rename old AS role`, `overwrite=false`, ProvenanceAmbiguous},
		{`head 1`, `overwrite=false`, ProvenanceAmbiguous},
		{`table id`, `overwrite=false`, ProvenanceJoined},
		{`eval role="main" | fields - role`, `overwrite=false`, ProvenanceJoined},
		{`eval role="main" | rename role AS old`, `overwrite=false`, ProvenanceJoined},
		{`eval role="main"`, `overwrite=true`, ProvenanceJoined},
		{`eval role="main"`, ``, ProvenanceJoined},
	} {
		q := `index=a | ` + tc.left + ` | join ` + tc.option + ` id [search index=b | eval role="child" | table id role] | where role="main"`
		for _, p := range []*ParseResult{ExtractConditions(q), ExtractConditionsContext(context.Background(), q)} {
			if len(p.Errors) > 0 {
				t.Fatalf("%s: %v", q, p.Errors)
			}
			for n := 0; n < 2; n++ {
				if got := ClassifyFieldProvenance(p, "role"); got != tc.want {
					t.Errorf("%s pass%d: %s want%s", q, n, got, tc.want)
				}
				raw, _ := json.Marshal(p)
				p = &ParseResult{}
				if err := json.Unmarshal(raw, p); err != nil {
					t.Fatal(err)
				}
			}
		}
		for _, s := range []*SemanticQuery{AnalyzeQuery(q), AnalyzeQueryContext(context.Background(), q)} {
			if len(s.Errors) > 0 || s.Dataflow == nil {
				t.Fatalf("semantic: %s", q)
			}
		}
	}
}

func TestJoinOverwriteOptionForms(t *testing.T) {
	for _, option := range []string{"false", "FALSE", "f", "F", "no", "NO", "0", "true", "TRUE", "t", "T", "yes", "YES", "1"} {
		q := `index=a | eval role="main" | join overwrite=` + option + ` id [search index=b | table id role]`
		p := ExtractConditions(q)
		if len(p.Errors) > 0 {
			t.Fatalf("%s: %v", q, p.Errors)
		}
		want := ProvenanceJoined
		switch option {
		case "false", "FALSE", "f", "F", "no", "NO", "0":
			want = ProvenanceAmbiguous
		}
		if got := ClassifyFieldProvenance(p, "role"); got != want {
			t.Errorf("%s: %s want%s", q, got, want)
		}
	}
	for _, tc := range []struct {
		options string
		want    FieldProvenance
	}{
		{`overwrite=false overwrite=true`, ProvenanceJoined},
		{`overwrite=true overwrite=false`, ProvenanceAmbiguous},
		{`OVERWRITE=false`, ProvenanceAmbiguous},
		{`overwrite="false"`, ProvenanceAmbiguous},
		{`overwrite=flag`, ProvenanceAmbiguous},
	} {
		p := ExtractConditions(`index=a | eval role="main" | join ` + tc.options + ` id [search index=b | table id role]`)
		if len(p.Errors) > 0 {
			t.Fatal(p.Errors)
		}
		if got := ClassifyFieldProvenance(p, "role"); got != tc.want {
			t.Errorf("%s: %s", tc.options, got)
		}
	}
}

func TestJoinOverwriteReconstructionAndLimits(t *testing.T) {
	query := `index=a | table id | join overwrite=false id [search index=b | table id role]`
	base := ExtractConditions(query)
	raw, _ := json.Marshal(base)
	for name, mutate := range map[string]func(*ParseResult){
		"uppercase option": func(p *ParseResult) {
			delete(p.Joins[0].Options, "overwrite")
			p.Joins[0].Options["OVERWRITE"] = "false"
		},
		"conflicting option": func(p *ParseResult) {
			p.Joins[0].Options["overwrite"] = "true"
			p.Joins[0].Options["OVERWRITE"] = "false"
		},
		"no graph":       func(p *ParseResult) { p.Dataflow = nil },
		"missing output": func(p *ParseResult) { p.Dataflow.Stages[1].OutputScopeID = "missing" },
		"opaque": func(p *ParseResult) {
			for i := range p.Dataflow.Scopes {
				if p.Dataflow.Scopes[i].Mode == "closed" {
					p.Dataflow.Scopes[i].Mode = "opaque"
				}
			}
		},
		"errors":        func(p *ParseResult) { p.Errors = []string{"recovered error"} },
		"unknown value": func(p *ParseResult) { p.Joins[0].Options["overwrite"] = "flag" },
		"many options": func(p *ParseResult) {
			for i := 0; i < maxJoinHelperItems; i++ {
				p.Joins[0].Options[fmt.Sprint(i)] = "x"
			}
		},
		"large option": func(p *ParseResult) { p.Joins[0].Options["custom"] = strings.Repeat("x", maxJoinHelperText+1) },
	} {
		t.Run(name, func(t *testing.T) {
			p := &ParseResult{}
			if err := json.Unmarshal(raw, p); err != nil {
				t.Fatal(err)
			}
			mutate(p)
			for n := 0; n < 2; n++ {
				if got := ClassifyFieldProvenance(p, "role"); got != ProvenanceAmbiguous {
					t.Errorf("pass%d: %s", n, got)
				}
				data, _ := json.Marshal(p)
				p = &ParseResult{}
				if err := json.Unmarshal(data, p); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
	for _, q := range []string{
		`index=a | table id | join id [search index=c | table id] | join overwrite=false id [search index=b | table id role]`,
		`index=a | table id | join overwrite=false id [search index=b | table id role] | join id [search index=c | table id]`,
	} {
		p := ExtractConditions(q)
		if len(p.Errors) > 0 {
			t.Fatal(p.Errors)
		}
		if got := ClassifyFieldProvenance(p, "role"); got != ProvenanceAmbiguous {
			t.Errorf("multiple: %s", got)
		}
	}
	// Append has no overwrite option semantics, even for reconstructed metadata.
	p := ExtractConditions(`index=a | append [search index=b | table id role]`)
	p.Joins[0].Options = map[string]string{"overwrite": "false"}
	if got := ClassifyFieldProvenance(p, "role"); got != ProvenanceJoined {
		t.Errorf("append: %s", got)
	}
}

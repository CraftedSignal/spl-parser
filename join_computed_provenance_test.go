package spl

import (
	"context"
	"encoding/json"
	"testing"
)

func TestJoinComputedProvenanceUsesPreJoinScope(t *testing.T) {
	cases := []struct {
		query string
		want  FieldProvenance
	}{
		{`index=a | join id [search index=b | table id] | eval fresh="x" | where fresh="x"`, ProvenanceAmbiguous},
		{`index=a | eval fresh="x" | join id [search index=b | table id] | where fresh="x"`, ProvenanceMain},
		{`index=a | eval fresh="x" | fields - fresh | join id [search index=b | table id] | where fresh="x"`, ProvenanceAmbiguous},
		{`index=a | eval fresh="x" | table id | join id [search index=b | table id] | where fresh="x"`, ProvenanceAmbiguous},
		{`index=a | eval fresh="x" | table id fresh | join id [search index=b | table id] | where fresh="x"`, ProvenanceMain},
		{`index=a | eval old="x" | rename old AS fresh | join id [search index=b | table id] | where fresh="x"`, ProvenanceMain},
		{`index=a | join id [search index=b | table id] | eval old="x" | rename old AS fresh | where fresh="x"`, ProvenanceAmbiguous},
		{`index=a | join id [search index=b | table id] | eval fresh="x" | join id [search index=c | table id] | where fresh="x"`, ProvenanceAmbiguous},
		{`index=a | eval fresh="x" | join id [search index=b | table id] | eval fresh="y" | where fresh="y"`, ProvenanceMain},
		{`index=a | join id [search index=b | table id] | eval fresh=child | where fresh=1`, ProvenanceAmbiguous},
		{`index=a | join left=L right=R where L.id=R.id [search index=b | table id] | eval fresh="x"`, ProvenanceAmbiguous},
	}
	for _, tc := range cases {
		for _, p := range []*ParseResult{ExtractConditions(tc.query), ExtractConditionsContext(context.Background(), tc.query)} {
			if len(p.Errors) > 0 {
				t.Fatalf("%s: %v", tc.query, p.Errors)
			}
			if got := ClassifyFieldProvenance(p, "fresh"); got != tc.want {
				t.Errorf("%s: got %s want %s", tc.query, got, tc.want)
			}
			raw, err := json.Marshal(p)
			if err != nil {
				t.Fatal(err)
			}
			var decoded ParseResult
			if err = json.Unmarshal(raw, &decoded); err != nil {
				t.Fatal(err)
			}
			if got := ClassifyFieldProvenance(&decoded, "fresh"); got != tc.want {
				t.Errorf("JSON %s: got %s want %s", tc.query, got, tc.want)
			}
			for _, s := range []*SemanticQuery{AnalyzeQuery(tc.query), AnalyzeQueryContext(context.Background(), tc.query)} {
				if len(s.Errors) > 0 || s.Dataflow == nil {
					t.Fatalf("semantic graph missing for%s: %+v", tc.query, s)
				}
			}
		}
	}
}

func TestJoinComputedProvenanceManualBoundaries(t *testing.T) {
	legacy := &ParseResult{Joins: []JoinInfo{{PipeStage: 2}}, ComputedFields: map[string]string{"fresh": "src"}}
	if got := ClassifyFieldProvenance(legacy, "fresh"); got != ProvenanceMain {
		t.Fatalf("legacy flat hint changed: %s", got)
	}
	base := ExtractConditions(`index=a | eval fresh="x" | join id [search index=b | table id]`)
	if ClassifyFieldProvenance(base, "fresh") != ProvenanceMain {
		t.Fatal("invalid positive fixture")
	}
	mutations := map[string]func(*ParseResult){
		"empty graph":      func(p *ParseResult) { p.Dataflow = &QueryDataflow{} },
		"duplicate scope":  func(p *ParseResult) { p.Dataflow.Scopes = append(p.Dataflow.Scopes, p.Dataflow.Scopes[0]) },
		"duplicate stage":  func(p *ParseResult) { p.Dataflow.Stages = append(p.Dataflow.Stages, p.Dataflow.Stages[0]) },
		"missing producer": func(p *ParseResult) { p.Dataflow.Bindings[0].StageID = "missing" },
		"missing producer output": func(p *ParseResult) {
			for i := range p.Dataflow.Stages {
				if p.Dataflow.Stages[i].Command == "eval" {
					p.Dataflow.Stages[i].OutputScopeID = "missing"
				}
			}
		},
		"wrong producer command": func(p *ParseResult) {
			for i := range p.Dataflow.Stages {
				if p.Dataflow.Stages[i].ID == p.Dataflow.Bindings[0].StageID {
					p.Dataflow.Stages[i].Command = "where"
				}
			}
		},
		"wrong producer pipeline": func(p *ParseResult) {
			for i := range p.Dataflow.Stages {
				if p.Dataflow.Stages[i].ID == p.Dataflow.Bindings[0].StageID {
					p.Dataflow.Stages[i].Pipeline++
				}
			}
		},
		"scope cycle": func(p *ParseResult) {
			for i := range p.Dataflow.Scopes {
				if len(p.Dataflow.Scopes[i].BindingIDs) > 0 {
					p.Dataflow.Scopes[i].ParentID = p.Dataflow.Scopes[i].ID
					return
				}
			}
		},
		"missing input": func(p *ParseResult) {
			for i := range p.Dataflow.Stages {
				if p.Dataflow.Stages[i].Command == "join" {
					p.Dataflow.Stages[i].Inputs[0].ScopeID = "missing"
				}
			}
		},
		"errors":      func(p *ParseResult) { p.Errors = []string{"recovered malformed input"} },
		"many items":  func(p *ParseResult) { p.Conditions = make([]Condition, maxJoinHelperItems+1) },
		"large field": func(p *ParseResult) { p.Conditions = []Condition{{Field: string(make([]byte, maxJoinHelperText+1))}} },
	}
	raw, err := json.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			var p ParseResult
			if err := json.Unmarshal(raw, &p); err != nil {
				t.Fatal(err)
			}
			mutate(&p)
			if got := ClassifyFieldProvenance(&p, "fresh"); got != ProvenanceAmbiguous {
				t.Errorf("malformed/limited graph=%s", got)
			}
		})
	}
	if ClassifyFieldProvenance(base, "Fresh") != ProvenanceAmbiguous || ClassifyFieldProvenance(base, "") != ProvenanceAmbiguous {
		t.Fatal("non-exact field identity accepted")
	}
}

func TestJoinComputedProvenanceChildLocality(t *testing.T) {
	query := `index=root | eval fresh="outer" | append [search index=a | join id [search index=b | table id] | eval fresh="child" | where fresh="child"]`
	for _, p := range []*ParseResult{ExtractConditions(query), ExtractConditionsContext(context.Background(), query)} {
		if len(p.Errors) > 0 || len(p.Joins) != 1 || p.Joins[0].Subsearch == nil {
			t.Fatalf("missing child: %+v", p)
		}
		child := p.Joins[0].Subsearch
		if got := ClassifyFieldProvenance(child, "fresh"); got != ProvenanceAmbiguous {
			t.Fatalf("outer assignment borrowed into child: %s", got)
		}
		raw, err := json.Marshal(child)
		if err != nil {
			t.Fatal(err)
		}
		var decoded ParseResult
		if err = json.Unmarshal(raw, &decoded); err != nil {
			t.Fatal(err)
		}
		if got := ClassifyFieldProvenance(&decoded, "fresh"); got != ProvenanceAmbiguous {
			t.Fatalf("JSON child=%s", got)
		}
	}
}

func TestJoinComputedProvenanceRejectsStaleChain(t *testing.T) {
	for _, mutation := range []string{"stale input", "missing output", "copied binding"} {
		t.Run(mutation, func(t *testing.T) {
			p := ExtractConditions(`index=a | eval fresh="x", other="y" | table id | join id [search index=b | table id]`)
			var eval, table, join *DataflowStage
			for i := range p.Dataflow.Stages {
				s := &p.Dataflow.Stages[i]
				switch s.Command {
				case "eval":
					eval = s
				case "table":
					table = s
				case "join":
					join = s
				}
			}
			switch mutation {
			case "stale input":
				join.Inputs[0].ScopeID = eval.OutputScopeID
			case "missing output":
				eval.OutputScopeID = "missing"
			case "copied binding":
				for i := range p.Dataflow.Scopes {
					s := &p.Dataflow.Scopes[i]
					if s.ID == table.OutputScopeID {
						s.BindingIDs = append(s.BindingIDs, eval.BindingIDs[0])
					}
				}
			}
			for n := 0; n < 2; n++ {
				if got := ClassifyFieldProvenance(p, "fresh"); got != ProvenanceAmbiguous {
					t.Errorf("pass %d: %s", n, got)
				}
				raw, _ := json.Marshal(p)
				p = &ParseResult{}
				if err := json.Unmarshal(raw, p); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestJoinComputedProvenanceRetainCommands(t *testing.T) {
	for _, command := range []string{"sort id", "head 1", "tail 1", "dedup id", `fieldformat id=tostring(id)`} {
		p := ExtractConditions(`index=a | eval fresh="x" | ` + command + ` | join id [search index=b | table id]`)
		if len(p.Errors) > 0 || ClassifyFieldProvenance(p, "fresh") != ProvenanceMain {
			t.Fatalf("valid retain %s: %+v", command, p.Errors)
		}
		for i := range p.Dataflow.Stages {
			if p.Dataflow.Stages[i].Effect == "retain" {
				p.Dataflow.Stages[i].Command = "mystery"
			}
		}
		for n := 0; n < 2; n++ {
			if got := ClassifyFieldProvenance(p, "fresh"); got != ProvenanceAmbiguous {
				t.Errorf("%s pass%d: %s", command, n, got)
			}
			raw, _ := json.Marshal(p)
			p = &ParseResult{}
			if err := json.Unmarshal(raw, p); err != nil {
				t.Fatal(err)
			}
		}
	}
}

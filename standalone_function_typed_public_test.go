package spl_test

import (
	"testing"

	spl "github.com/craftedsignal/spl-parser"
)

func TestStandaloneFunctionFilterTypedOwnership(t *testing.T) {
	q := spl.AnalyzeQuery(`search index=main | eval alias=f(g(a)) | where alias="ok"`)
	if len(q.Errors) != 0 || q.Dataflow == nil || len(q.Dataflow.Stages) != 3 || len(q.Dataflow.Bindings) != 1 {
		t.Fatalf("authored scope unavailable: %#v", q)
	}
	b := q.Dataflow.Bindings[0]
	var found bool
	for _, c := range q.Conditions {
		if c.Field == "a" {
			t.Fatalf("eval arg became root filter: %#v", c)
		}
		if c.Field != "alias" {
			continue
		}
		found = true
		if c.Operator != "=" || c.RHS == nil || c.RHS.Kind != spl.OperandString || c.RHS.Source != `"ok"` || c.RHS.Value != "ok" || c.FieldBinding == nil || c.FieldBinding.BindingID != b.ID || c.StageID != q.Dataflow.Stages[2].ID || c.InputScopeID == "" {
			t.Fatalf("typed filter or owner changed: %#v", c)
		}
	}
	if !found {
		t.Fatal("authored alias filter absent")
	}
}

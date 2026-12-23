package spl

import "testing"

func TestAppendcolsPreservesParentExpressionAndChildOwnership(t *testing.T) {
	query := `index=main | stats count by host | appendcols [ search index=child status=500 ] | where status="ok"`
	parsed := ExtractConditions(query)
	semantic := AnalyzeQuery(query)

	if len(parsed.Errors) != 0 || parsed.ExpressionIncomplete || parsed.Expression == nil {
		t.Fatalf("extract withheld supported Boolean structure: errors=%v incomplete=%t expression=%#v", parsed.Errors, parsed.ExpressionIncomplete, parsed.Expression)
	}
	if len(parsed.Conditions) != 2 || len(parsed.Subsearches) != 1 || len(parsed.Subsearches[0].Conditions) != 2 {
		t.Fatalf("parent/child condition ownership changed: parent=%+v children=%+v", parsed.Conditions, parsed.Subsearches)
	}
	assertHasCondition(t, parsed.Conditions, ExpectedCondition{Field: "index", Value: "main"})
	assertHasCondition(t, parsed.Conditions, ExpectedCondition{Field: "status", Value: "ok"})
	assertHasCondition(t, parsed.Subsearches[0].Conditions, ExpectedCondition{Field: "index", Value: "child"})
	assertHasCondition(t, parsed.Subsearches[0].Conditions, ExpectedCondition{Field: "status", Value: "500"})

	if semantic.ExpressionIncomplete || semantic.Expression == nil || len(semantic.Subsearches) != 1 {
		t.Fatalf("semantic view withheld supported Boolean structure or child: incomplete=%t expression=%#v subsearches=%+v", semantic.ExpressionIncomplete, semantic.Expression, semantic.Subsearches)
	}
	if parsed.Dataflow == nil || parsed.Dataflow.Complete || len(parsed.Dataflow.Stages) != 4 {
		t.Fatalf("appendcols must retain opaque dataflow: %+v", parsed.Dataflow)
	}
	appendcols := parsed.Dataflow.Stages[2]
	if appendcols.Command != "appendcols" || appendcols.Effect != "opaque" || len(appendcols.Inputs) != 2 || appendcols.Inputs[1].QueryPath != "subsearches/0" {
		t.Fatalf("appendcols dataflow ownership changed: %+v", appendcols)
	}
	last := parsed.Conditions[len(parsed.Conditions)-1]
	if last.Field != "status" || last.FieldBinding == nil || last.FieldBinding.Kind != "unknown" {
		t.Fatalf("downstream field should remain unknown after opaque appendcols: %+v", last)
	}
	if len(parsed.Dataflow.Diagnostics) < 2 || parsed.Dataflow.Diagnostics[0].Code != "unsupported_stage_dataflow" {
		t.Fatalf("appendcols opaque-stage diagnostic was lost: %+v", parsed.Dataflow.Diagnostics)
	}
}

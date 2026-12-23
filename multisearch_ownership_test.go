package spl

import "testing"

func TestMultisearchSubsearchPredicatesKeepChildOwnership(t *testing.T) {
	query := `| multisearch [search index=web status>=500] [search index=web status>=400 status<500] | stats count by index status`
	result := ExtractConditions(query)
	if len(result.Errors) != 0 {
		t.Fatalf("multisearch parse errors: %v", result.Errors)
	}
	if result.ExpressionIncomplete || result.Expression != nil || len(result.Conditions) != 0 {
		t.Fatalf("multisearch child predicates leaked into the parent: incomplete=%t expression=%+v conditions=%+v", result.ExpressionIncomplete, result.Expression, result.Conditions)
	}
	if len(result.Subsearches) != 2 {
		t.Fatalf("subsearch count=%d, want 2", len(result.Subsearches))
	}
	wantFields := [][]string{{"index", "status"}, {"index", "status", "status"}}
	wantOps := [][]string{{"=", ">="}, {"=", ">=", "<"}}
	for i, child := range result.Subsearches {
		if child == nil || child.ExpressionIncomplete || len(child.Conditions) != len(wantFields[i]) {
			t.Fatalf("child %d lost its independently parsed conditions: %+v", i, child)
		}
		for j, condition := range child.Conditions {
			if condition.Field != wantFields[i][j] || condition.Operator != wantOps[i][j] || condition.Context != PredicateSearch {
				t.Errorf("child %d condition %d = %+v", i, j, condition)
			}
		}
	}
	if result.Dataflow == nil || len(result.Dataflow.Stages) != 2 {
		t.Fatalf("multisearch dataflow missing stages: %+v", result.Dataflow)
	}
	stage := result.Dataflow.Stages[0]
	if stage.Command != "multisearch" || stage.Effect != "opaque" || len(stage.Inputs) != 3 ||
		stage.Inputs[1].QueryPath != "subsearches/0" || stage.Inputs[2].QueryPath != "subsearches/1" {
		t.Fatalf("multisearch source ownership = %+v", stage)
	}

	semantic := AnalyzeQuery(query)
	if len(semantic.Errors) != 0 || semantic.ExpressionIncomplete || semantic.Expression != nil || len(semantic.Conditions) != 0 || len(semantic.Subsearches) != 2 {
		t.Fatalf("semantic API promoted multisearch child predicates: %+v", semantic)
	}
	if semantic.Dataflow == nil || len(semantic.Dataflow.Stages) != 2 || semantic.Dataflow.Stages[0].Command != "multisearch" ||
		len(semantic.Dataflow.Stages[0].Inputs) != 3 || semantic.Dataflow.Stages[0].Inputs[1].QueryPath != "subsearches/0" ||
		semantic.Dataflow.Stages[0].Inputs[2].QueryPath != "subsearches/1" {
		t.Fatalf("semantic multisearch source ownership = %+v", semantic.Dataflow)
	}
}

func TestMultisearchWithOneSubsearchRemainsIncomplete(t *testing.T) {
	result := ExtractConditions(`| multisearch [search index=web status>=500]`)
	if len(result.Errors) != 0 {
		t.Fatalf("multisearch parse errors: %v", result.Errors)
	}
	if !result.ExpressionIncomplete || result.Expression != nil {
		t.Fatalf("one-branch multisearch claimed complete syntax: incomplete=%t expression=%+v", result.ExpressionIncomplete, result.Expression)
	}
}

func TestMultisearchWithBooleanOperatorBetweenBranchesRemainsIncomplete(t *testing.T) {
	result := ExtractConditions(`| multisearch [search a=1] OR [search b=2]`)
	if len(result.Errors) != 0 {
		t.Fatalf("multisearch parse errors: %v", result.Errors)
	}
	if !result.ExpressionIncomplete || result.Expression != nil {
		t.Fatalf("Boolean-separated branches claimed complete multisearch syntax: incomplete=%t expression=%+v", result.ExpressionIncomplete, result.Expression)
	}
}

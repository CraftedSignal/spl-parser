package spl

import (
	"context"
	"encoding/json"
	"testing"
)

func TestRenameAcceptsQuotedSourceFieldName(t *testing.T) {
	for _, tc := range []struct {
		query, output, source string
		checkBinding          bool
	}{
		{`index=x | rename "old field" AS new | where new=1`, "new", "old field", true},
		{`index=x | rename "old \"field\"" AS new | rename new AS later | where later=1`, "later", "new", true},
		{`index=x | rename "old field" AS "new field" | where marker=1`, "new field", "old field", false},
		{`index=x | rename old AS "new field" | where marker=1`, "new field", "old", false},
	} {
		result := ExtractConditions(tc.query)
		if result.ExpressionIncomplete || len(result.Errors) != 0 {
			t.Fatalf("quoted rename was not parsed completely (%s): %+v", tc.query, result)
		}
		if result.FieldAliases[tc.output] != tc.source {
			t.Fatalf("quoted rename alias = %#v, want %s => %s", result.FieldAliases, tc.output, tc.source)
		}
		if result.Dataflow == nil || !result.Dataflow.Complete {
			t.Fatalf("quoted rename made field inventory incomplete: %+v", result.Dataflow)
		}
		if tc.checkBinding {
			if len(result.Conditions) == 0 {
				t.Fatalf("quoted rename query produced no condition: %+v", result)
			}
			condition := result.Conditions[len(result.Conditions)-1]
			if condition.Field != tc.output || condition.FieldBinding == nil {
				t.Fatalf("renamed field condition lacks an exact binding: %+v", condition)
			}
			var binding *FieldBinding
			for i := range result.Dataflow.Bindings {
				if result.Dataflow.Bindings[i].ID == condition.FieldBinding.BindingID {
					binding = &result.Dataflow.Bindings[i]
					break
				}
			}
			if binding == nil || binding.Field != tc.output || binding.Expression != tc.source {
				t.Fatalf("renamed field condition binding is not exact: %+v, binding=%+v", condition.FieldBinding, binding)
			}
		}
		encoded, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		var decoded ParseResult
		if err := json.Unmarshal(encoded, &decoded); err != nil || decoded.FieldAliases[tc.output] != tc.source {
			t.Fatalf("quoted rename JSON round trip: %s, %v", encoded, err)
		}
		semantic := AnalyzeQuery(tc.query)
		if semantic.ExpressionIncomplete || len(semantic.Errors) != 0 || semantic.FieldAliases[tc.output] != tc.source {
			t.Fatalf("AnalyzeQuery did not preserve quoted source (%s): %+v", tc.query, semantic)
		}
		semanticJSON, err := json.Marshal(semantic)
		if err != nil {
			t.Fatal(err)
		}
		var decodedSemantic SemanticQuery
		if err := json.Unmarshal(semanticJSON, &decodedSemantic); err != nil || decodedSemantic.FieldAliases[tc.output] != tc.source {
			t.Fatalf("semantic JSON round trip: %s, %v", semanticJSON, err)
		}
		if contextual := ExtractConditionsContext(context.Background(), tc.query); contextual.ExpressionIncomplete || len(contextual.Errors) != 0 || contextual.FieldAliases[tc.output] != tc.source {
			t.Fatalf("context extraction did not preserve quoted source (%s): %+v", tc.query, contextual)
		}
		if contextual := AnalyzeQueryContext(context.Background(), tc.query); contextual.ExpressionIncomplete || len(contextual.Errors) != 0 || contextual.FieldAliases[tc.output] != tc.source {
			t.Fatalf("context analysis did not preserve quoted source (%s): %+v", tc.query, contextual)
		}
	}
	closed := ExtractConditions(`index=x | rename "old field" AS new | table new`)
	if closed.ExpressionIncomplete || len(closed.Errors) != 0 || closed.Dataflow == nil || !closed.Dataflow.Complete {
		t.Fatalf("quoted rename did not preserve inventory through table: %+v", closed)
	}
	last := closed.Dataflow.Stages[len(closed.Dataflow.Stages)-1]
	if last.Command != "table" || flowScopeIndex(t, closed.Dataflow, last.OutputScopeID) < 0 {
		t.Fatalf("quoted rename table did not have an output scope: %+v", closed.Dataflow)
	}
	if scope := closed.Dataflow.Scopes[flowScopeIndex(t, closed.Dataflow, last.OutputScopeID)]; scope.Mode != "closed" {
		t.Fatalf("table after quoted rename did not close field inventory: %+v", scope)
	}
}

func TestQuotedWildcardRenameRemainsOpaque(t *testing.T) {
	result := ExtractConditions(`index=x | rename "old * field" AS "new*" | where new=1`)
	if result.ExpressionIncomplete || len(result.Errors) != 0 {
		t.Fatalf("quoted wildcard rename should preserve parse completeness: %+v", result)
	}
	if _, exists := result.FieldAliases["new*"]; exists {
		t.Fatalf("wildcard source was claimed as an exact alias: %#v", result.FieldAliases)
	}
	if result.Dataflow == nil || result.Dataflow.Complete {
		t.Fatalf("wildcard rename should make inventory opaque: %+v", result.Dataflow)
	}
}

package spl

import (
	"context"
	"strings"
	"testing"
)

func TestPredicateLexerRecoveryMarksExpressionIncompleteAcrossPublicAPIs(t *testing.T) {
	for _, query := range []string{`search �="x"`, `search �status="x"`, "search\n�=\"x\""} {
		for name, result := range map[string]*ParseResult{
			"extract":         ExtractConditions(query),
			"extract context": ExtractConditionsContext(context.Background(), query),
		} {
			if !result.ExpressionIncomplete || result.Expression != nil || len(result.Conditions) == 0 || !hasLexerRecoveryDiagnostic(result.Errors) {
				t.Errorf("%s %q did not preserve recovery data and lexer diagnostic without claiming a complete expression: incomplete=%t expression=%+v conditions=%+v errors=%q", name, query, result.ExpressionIncomplete, result.Expression, result.Conditions, result.Errors)
			}
		}
		for name, result := range map[string]*SemanticQuery{
			"analyze":         AnalyzeQuery(query),
			"analyze context": AnalyzeQueryContext(context.Background(), query),
		} {
			if !result.ExpressionIncomplete || result.Expression != nil || len(result.Conditions) == 0 || !hasLexerRecoveryDiagnostic(result.Errors) {
				t.Errorf("%s %q did not preserve recovery data and lexer diagnostic without claiming a complete expression: incomplete=%t expression=%+v conditions=%+v errors=%q", name, query, result.ExpressionIncomplete, result.Expression, result.Conditions, result.Errors)
			}
		}
	}
}

func TestPredicateRecoveryCompletenessDoesNotConflateValidRuneOrOtherStage(t *testing.T) {
	for _, query := range []string{
		`index=x | where status="�"`,
		`index=x | where status="failed" | eval note="�"`,
	} {
		parsed, semantic := ExtractConditions(query), AnalyzeQuery(query)
		if len(parsed.Errors) != 0 || parsed.ExpressionIncomplete || parsed.Expression == nil {
			t.Errorf("valid U+FFFD query %q changed: errors=%q incomplete=%t expression=%+v", query, parsed.Errors, parsed.ExpressionIncomplete, parsed.Expression)
		}
		if len(semantic.Errors) != 0 || semantic.ExpressionIncomplete || semantic.Expression == nil {
			t.Errorf("valid U+FFFD query %q changed in semantic API: errors=%q incomplete=%t expression=%+v", query, semantic.Errors, semantic.ExpressionIncomplete, semantic.Expression)
		}
	}
}

func TestLaterEvalSyntaxRecoveryDoesNotReplaceEarlierFilterConditions(t *testing.T) {
	query := `index=x | where status="failed" | eval note=(1 + )`
	for _, result := range []*ParseResult{ExtractConditions(query), ExtractConditionsContext(context.Background(), query)} {
		if !result.ExpressionIncomplete || result.Expression != nil || !hasCondition(result.Conditions, "status", "=", "failed") {
			t.Errorf("later eval recovery changed earlier filter ownership: incomplete=%t expression=%+v conditions=%+v errors=%q", result.ExpressionIncomplete, result.Expression, result.Conditions, result.Errors)
		}
	}
	for _, result := range []*SemanticQuery{AnalyzeQuery(query), AnalyzeQueryContext(context.Background(), query)} {
		if !result.ExpressionIncomplete || result.Expression != nil || !hasCondition(result.Conditions, "status", "=", "failed") {
			t.Errorf("later eval recovery changed earlier filter ownership in semantic API: incomplete=%t expression=%+v conditions=%+v errors=%q", result.ExpressionIncomplete, result.Expression, result.Conditions, result.Errors)
		}
	}
}

func TestWhereLexerRecoveryRemainsIncomplete(t *testing.T) {
	query := `index=x | where �="x"`
	for _, result := range []*ParseResult{ExtractConditions(query), ExtractConditionsContext(context.Background(), query)} {
		if !result.ExpressionIncomplete || result.Expression != nil {
			t.Errorf("damaged where predicate reported complete: incomplete=%t expression=%+v conditions=%+v errors=%q", result.ExpressionIncomplete, result.Expression, result.Conditions, result.Errors)
		}
	}
	for _, result := range []*SemanticQuery{AnalyzeQuery(query), AnalyzeQueryContext(context.Background(), query)} {
		if !result.ExpressionIncomplete || result.Expression != nil {
			t.Errorf("damaged where predicate reported complete in semantic API: incomplete=%t expression=%+v conditions=%+v errors=%q", result.ExpressionIncomplete, result.Expression, result.Conditions, result.Errors)
		}
	}
}

func hasLexerRecoveryDiagnostic(errors []string) bool {
	for _, err := range errors {
		if strings.Contains(err, "token recognition error") {
			return true
		}
	}
	return false
}

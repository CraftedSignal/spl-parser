package spl

import (
	"context"
	"reflect"
	"testing"
)

type splConditionFingerprint struct {
	StageID        string
	InputScopeID   string
	FieldBinding   *FieldBindingRef
	Field          string
	Context        PredicateContext
	LHS            *splOperandFingerprint
	RHS            *splOperandFingerprint
	Operator       string
	Value          string
	ValueReference string
	Negated        bool
	PipeStage      int
	LogicalOp      string
	Alternatives   []string
	IsComputed     bool
	SourceField    string
}

type splOperandFingerprint struct {
	FieldBinding *FieldBindingRef
	Kind         OperandKind
	Value        string
	Items        []splOperandFingerprint
}

type splScalarFingerprint struct {
	StageID      string
	InputScopeID string
	Context      PredicateContext
	Negated      bool
	PipeStage    int
}

type splExpressionFingerprint struct {
	Operator  BooleanOperator
	Condition *splConditionFingerprint
	Scalar    *splScalarFingerprint
	Children  []splExpressionFingerprint
}

type splQueryFingerprint struct {
	Conditions           []splConditionFingerprint
	Expression           *splExpressionFingerprint
	ExpressionIncomplete bool
	Warnings             []string
}

// Search precedence is different from where/eval precedence, so these
// metamorphisms use only explicit grouping. Splunk documents that parentheses
// force evaluation order and that search evaluates OR before AND:
// https://help.splunk.com/en/splunk-enterprise/search/search-manual/10.2/expressions-and-predicates/predicate-expressions
func TestSearchSemanticFingerprintSurvivesRedundantParenthesesAndWhitespace(t *testing.T) {
	base := `search index=events (a=1 AND (b=2 OR c=3))`
	equivalent := []struct {
		name  string
		query string
	}{
		{"redundant parentheses", `search index=events (((a=1)) AND (((b=2) OR (c=3))))`},
		{"formatting whitespace", "search   index=events   ( ( a=1 ) AND ( ( b=2 ) OR ( c=3 ) ) )"},
	}

	for _, variant := range equivalent {
		t.Run(variant.name, func(t *testing.T) {
			baseExtract := ExtractConditions(base)
			variantExtract := ExtractConditions(variant.query)
			assertSPLCompletePredicate(t, "ExtractConditions", baseExtract.Errors, baseExtract.Expression != nil, baseExtract.ExpressionIncomplete, baseExtract.Warnings)
			assertSPLCompletePredicate(t, "ExtractConditions variant", variantExtract.Errors, variantExtract.Expression != nil, variantExtract.ExpressionIncomplete, variantExtract.Warnings)
			if got, want := fingerprintSPLParseResult(variantExtract), fingerprintSPLParseResult(baseExtract); !reflect.DeepEqual(got, want) {
				t.Fatalf("ExtractConditions fingerprint changed\nbase: %#v\nvariant: %#v", want, got)
			}

			baseContext := ExtractConditionsContext(context.Background(), base)
			variantContext := ExtractConditionsContext(context.Background(), variant.query)
			assertSPLCompletePredicate(t, "ExtractConditionsContext", baseContext.Errors, baseContext.Expression != nil, baseContext.ExpressionIncomplete, baseContext.Warnings)
			assertSPLCompletePredicate(t, "ExtractConditionsContext variant", variantContext.Errors, variantContext.Expression != nil, variantContext.ExpressionIncomplete, variantContext.Warnings)
			if got, want := fingerprintSPLParseResult(variantContext), fingerprintSPLParseResult(baseContext); !reflect.DeepEqual(got, want) {
				t.Fatalf("ExtractConditionsContext fingerprint changed\nbase: %#v\nvariant: %#v", want, got)
			}

			baseAnalyze := AnalyzeQuery(base)
			variantAnalyze := AnalyzeQuery(variant.query)
			assertSPLCompletePredicate(t, "AnalyzeQuery", baseAnalyze.Errors, baseAnalyze.Expression != nil, baseAnalyze.ExpressionIncomplete, baseAnalyze.Warnings)
			assertSPLCompletePredicate(t, "AnalyzeQuery variant", variantAnalyze.Errors, variantAnalyze.Expression != nil, variantAnalyze.ExpressionIncomplete, variantAnalyze.Warnings)
			if got, want := fingerprintSPLSemanticQuery(variantAnalyze), fingerprintSPLSemanticQuery(baseAnalyze); !reflect.DeepEqual(got, want) {
				t.Fatalf("AnalyzeQuery fingerprint changed\nbase: %#v\nvariant: %#v", want, got)
			}

			baseContextAnalysis := AnalyzeQueryContext(context.Background(), base)
			variantContextAnalysis := AnalyzeQueryContext(context.Background(), variant.query)
			assertSPLCompletePredicate(t, "AnalyzeQueryContext", baseContextAnalysis.Errors, baseContextAnalysis.Expression != nil, baseContextAnalysis.ExpressionIncomplete, baseContextAnalysis.Warnings)
			assertSPLCompletePredicate(t, "AnalyzeQueryContext variant", variantContextAnalysis.Errors, variantContextAnalysis.Expression != nil, variantContextAnalysis.ExpressionIncomplete, variantContextAnalysis.Warnings)
			if got, want := fingerprintSPLSemanticQuery(variantContextAnalysis), fingerprintSPLSemanticQuery(baseContextAnalysis); !reflect.DeepEqual(got, want) {
				t.Fatalf("AnalyzeQueryContext fingerprint changed\nbase: %#v\nvariant: %#v", want, got)
			}
		})
	}
}

func TestSearchSemanticFingerprintDetectsChangedBooleanGrouping(t *testing.T) {
	base := ExtractConditions(`search index=events (a=1 AND (b=2 OR c=3))`)
	changed := ExtractConditions(`search index=events ((a=1 AND b=2) OR c=3)`)
	if len(base.Errors) != 0 || len(changed.Errors) != 0 {
		t.Fatalf("negative control should parse: base=%v changed=%v", base.Errors, changed.Errors)
	}
	if reflect.DeepEqual(fingerprintSPLParseResult(base), fingerprintSPLParseResult(changed)) {
		t.Fatal("fingerprint failed to distinguish different Boolean grouping")
	}
	baseSemantic := AnalyzeQuery(`search index=events (a=1 AND (b=2 OR c=3))`)
	changedSemantic := AnalyzeQuery(`search index=events ((a=1 AND b=2) OR c=3)`)
	if len(baseSemantic.Errors) != 0 || len(changedSemantic.Errors) != 0 {
		t.Fatalf("semantic negative control should parse: base=%v changed=%v", baseSemantic.Errors, changedSemantic.Errors)
	}
	if reflect.DeepEqual(fingerprintSPLSemanticQuery(baseSemantic), fingerprintSPLSemanticQuery(changedSemantic)) {
		t.Fatal("semantic fingerprint failed to distinguish different Boolean grouping")
	}
}

func assertSPLCompletePredicate(t *testing.T, name string, errors []string, hasExpression, incomplete bool, warnings []string) {
	t.Helper()
	if len(errors) != 0 || !hasExpression || incomplete || len(warnings) != 0 {
		t.Fatalf("%s should return a complete warning-free expression: errors=%v expression=%t incomplete=%t warnings=%v", name, errors, hasExpression, incomplete, warnings)
	}
}

func fingerprintSPLParseResult(result *ParseResult) splQueryFingerprint {
	conditions := make([]splConditionFingerprint, len(result.Conditions))
	for i := range result.Conditions {
		conditions[i] = fingerprintSPLCondition(result.Conditions[i])
	}
	var expression *splExpressionFingerprint
	if result.Expression != nil {
		value := fingerprintSPLExpression(result.Expression, result.Conditions)
		expression = &value
	}
	return splQueryFingerprint{Conditions: conditions, Expression: expression, ExpressionIncomplete: result.ExpressionIncomplete, Warnings: result.Warnings}
}

func fingerprintSPLSemanticQuery(query *SemanticQuery) splQueryFingerprint {
	conditions := make([]splConditionFingerprint, len(query.Conditions))
	for i := range query.Conditions {
		conditions[i] = fingerprintSPLCondition(query.Conditions[i])
	}
	var expression *splExpressionFingerprint
	if query.Expression != nil {
		value := fingerprintSPLSemanticExpression(query.Expression)
		expression = &value
	}
	return splQueryFingerprint{Conditions: conditions, Expression: expression, ExpressionIncomplete: query.ExpressionIncomplete, Warnings: query.Warnings}
}

func fingerprintSPLCondition(condition Condition) splConditionFingerprint {
	return splConditionFingerprint{
		StageID: condition.StageID, InputScopeID: condition.InputScopeID, FieldBinding: condition.FieldBinding,
		Field: condition.Field, Context: condition.Context, LHS: fingerprintSPLOperand(condition.LHS), RHS: fingerprintSPLOperand(condition.RHS),
		Operator: condition.Operator, Value: condition.Value, ValueReference: condition.ValueReference,
		Negated: condition.Negated, PipeStage: condition.PipeStage, LogicalOp: condition.LogicalOp,
		Alternatives: condition.Alternatives, IsComputed: condition.IsComputed, SourceField: condition.SourceField,
	}
}

func fingerprintSPLOperand(operand *Operand) *splOperandFingerprint {
	if operand == nil {
		return nil
	}
	fingerprint := &splOperandFingerprint{FieldBinding: operand.FieldBinding, Kind: operand.Kind, Value: operand.Value}
	fingerprint.Items = make([]splOperandFingerprint, len(operand.Items))
	for i := range operand.Items {
		fingerprint.Items[i] = *fingerprintSPLOperand(&operand.Items[i])
	}
	return fingerprint
}

func fingerprintSPLExpression(expression *ConditionExpression, conditions []Condition) splExpressionFingerprint {
	fingerprint := splExpressionFingerprint{Operator: expression.Operator}
	if expression.Operator == BooleanCondition && expression.ConditionIndex >= 0 && expression.ConditionIndex < len(conditions) {
		condition := fingerprintSPLCondition(conditions[expression.ConditionIndex])
		fingerprint.Condition = &condition
	}
	if expression.Scalar != nil {
		fingerprint.Scalar = &splScalarFingerprint{StageID: expression.Scalar.StageID, InputScopeID: expression.Scalar.InputScopeID, Context: expression.Scalar.Context, Negated: expression.Scalar.Negated, PipeStage: expression.Scalar.PipeStage}
	}
	fingerprint.Children = make([]splExpressionFingerprint, len(expression.Children))
	for i, child := range expression.Children {
		fingerprint.Children[i] = fingerprintSPLExpression(child, conditions)
	}
	return fingerprint
}

func fingerprintSPLSemanticExpression(expression *SemanticExpression) splExpressionFingerprint {
	fingerprint := splExpressionFingerprint{Operator: expression.Operator}
	if expression.Condition != nil {
		condition := fingerprintSPLCondition(*expression.Condition)
		fingerprint.Condition = &condition
	}
	if expression.Scalar != nil {
		fingerprint.Scalar = &splScalarFingerprint{StageID: expression.Scalar.StageID, InputScopeID: expression.Scalar.InputScopeID, Context: expression.Scalar.Context, Negated: expression.Scalar.Negated, PipeStage: expression.Scalar.PipeStage}
	}
	fingerprint.Children = make([]splExpressionFingerprint, len(expression.Children))
	for i, child := range expression.Children {
		fingerprint.Children[i] = fingerprintSPLSemanticExpression(child)
	}
	return fingerprint
}

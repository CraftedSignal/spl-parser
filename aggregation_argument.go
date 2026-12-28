package spl

import (
	"strings"

	"github.com/antlr4-go/antlr/v4"
)

// AggregationArgumentKind describes how the native expression AST represents
// an aggregate's argument.
type AggregationArgumentKind string

const (
	AggregationArgumentCall       AggregationArgumentKind = "call"
	AggregationArgumentExpression AggregationArgumentKind = "expression"
	AggregationArgumentOpaque     AggregationArgumentKind = "opaque"
)

// AggregationArgument preserves the native argument shape and its authored
// field references without treating function names or quoted literal contents
// as field references.
type AggregationArgument struct {
	Kind             AggregationArgumentKind `json:"kind"`
	Function         string                  `json:"function,omitempty"`
	ReferencedFields []string                `json:"referenced_fields"`
	Complete         bool                    `json:"complete"`
}

func nativeAggregationArgument(expression IExpressionContext, budget *parseBudget) *AggregationArgument {
	if expression == nil {
		return nil
	}
	budget.reserveOutput(1)
	argument := &AggregationArgument{Kind: AggregationArgumentExpression, ReferencedFields: []string{}, Complete: true}
	if call := topLevelAggregationArgumentCall(expression, budget); call != nil {
		argument.Kind = AggregationArgumentCall
		argument.Function = aggregationArgumentCallName(call)
		if argument.Function == "" {
			argument.Kind = AggregationArgumentOpaque
			argument.Complete = false
		}
	}
	seen := make(map[string]bool)
	var walk func(antlr.Tree)
	walk = func(node antlr.Tree) {
		if node == nil {
			return
		}
		budget.step()
		if _, ok := node.(antlr.ErrorNode); ok {
			argument.Complete = false
			return
		}
		if _, ok := node.(ISubsearchContext); ok {
			argument.Kind = AggregationArgumentOpaque
			argument.Complete = false
		}
		if value, ok := node.(IValueContext); ok && value.IDENTIFIER() != nil {
			name := value.IDENTIFIER().GetText()
			if !isAggregationArgumentLiteralName(name) {
				addNativeAggregationArgumentField(argument, seen, name, budget)
			}
		}
		if field, ok := node.(IFieldNameContext); ok {
			name := splFieldName(field)
			if name == "" || unresolvedSPLFieldName(name) {
				argument.Complete = false
				return
			}
			addNativeAggregationArgumentField(argument, seen, name, budget)
			return
		}
		if rule, ok := node.(antlr.RuleContext); ok && !knownNativeAggregationArgumentRule(rule.GetRuleIndex()) {
			argument.Kind = AggregationArgumentOpaque
			argument.Complete = false
			return
		}
		if terminal, ok := node.(antlr.TerminalNode); ok {
			token := terminal.GetSymbol()
			text := token.GetText()
			for range len(text) {
				budget.step()
			}
			if token.GetTokenType() == SPLParserMACRO {
				argument.Kind = AggregationArgumentOpaque
				argument.Complete = false
				return
			}
			if token.GetTokenType() == SPLParserQUOTED_STRING && len(text) >= 2 && text[0] == '\'' && text[len(text)-1] == '\'' {
				name := decodeSPLQuotedOperand(text[1 : len(text)-1])
				if name == "" || unresolvedSPLFieldName(name) {
					argument.Complete = false
					return
				}
				addNativeAggregationArgumentField(argument, seen, name, budget)
			}
			return
		}
		for i := 0; i < node.GetChildCount(); i++ {
			walk(node.GetChild(i))
		}
	}
	walk(expression)
	return argument
}

func isAggregationArgumentLiteralName(name string) bool {
	switch strings.ToLower(name) {
	case "true", "false", "null":
		return true
	default:
		return false
	}
}

func knownNativeAggregationArgumentRule(rule int) bool {
	switch rule {
	case SPLParserRULE_expression, SPLParserRULE_orExpression, SPLParserRULE_andExpression,
		SPLParserRULE_notExpression, SPLParserRULE_comparisonExpression, SPLParserRULE_additiveExpression,
		SPLParserRULE_multiplicativeExpression, SPLParserRULE_unaryExpression, SPLParserRULE_primaryExpression,
		SPLParserRULE_functionCall, SPLParserRULE_argumentList, SPLParserRULE_value,
		SPLParserRULE_condition, SPLParserRULE_comparisonOp, SPLParserRULE_valueList,
		SPLParserRULE_signedSearchValue, SPLParserRULE_keywordName, SPLParserRULE_colonValue,
		SPLParserRULE_extendedIdentifier, SPLParserRULE_wildcardValue, SPLParserRULE_bareValue,
		SPLParserRULE_bareValuePart, SPLParserRULE_searchListPattern, SPLParserRULE_searchListPatternPart,
		SPLParserRULE_fieldNameSuffix, SPLParserRULE_fieldNameBase:
		return true
	default:
		return false
	}
}

func addNativeAggregationArgumentField(argument *AggregationArgument, seen map[string]bool, field string, budget *parseBudget) {
	if seen[field] {
		return
	}
	budget.reserveOutput(1)
	for range len(field) {
		budget.step()
	}
	seen[field] = true
	argument.ReferencedFields = append(argument.ReferencedFields, field)
}

// topLevelAggregationArgumentCall follows only single-child expression
// wrappers. It cannot mistake a nested call inside a comparison or another
// function for the argument's top-level call.
func topLevelAggregationArgumentCall(expression IExpressionContext, budget *parseBudget) IFunctionCallContext {
	var descend func(antlr.Tree) IFunctionCallContext
	descend = func(node antlr.Tree) IFunctionCallContext {
		if node == nil {
			return nil
		}
		budget.step()
		if call, ok := node.(IFunctionCallContext); ok {
			return call
		}
		if node.GetChildCount() != 1 {
			return nil
		}
		child := node.GetChild(0)
		if _, ok := child.(antlr.RuleContext); !ok {
			return nil
		}
		return descend(child)
	}
	return descend(expression)
}

func aggregationArgumentCallName(call IFunctionCallContext) string {
	if call == nil {
		return ""
	}
	if call.IDENTIFIER() != nil {
		return strings.ToLower(call.IDENTIFIER().GetText())
	}
	for _, candidate := range []struct {
		token antlr.TerminalNode
		name  string
	}{
		{call.EVAL(), "eval"}, {call.IN(), "in"}, {call.MATCH(), "match"}, {call.LIKE(), "like"},
		{call.CIDRMATCH(), "cidrmatch"}, {call.ISNOTNULL(), "isnotnull"}, {call.ISNULL(), "isnull"},
	} {
		if candidate.token != nil {
			return candidate.name
		}
	}
	return ""
}

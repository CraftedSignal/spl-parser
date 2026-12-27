package spl

import (
	"strconv"
	"strings"

	"github.com/antlr4-go/antlr/v4"
)

func appendIdentityPart(builder *strings.Builder, value string) {
	builder.WriteString(strconv.Itoa(len(value)))
	builder.WriteByte(':')
	builder.WriteString(value)
}

func operandIdentity(operand *Operand, budget *parseBudget) string {
	if operand == nil {
		return "0:"
	}
	var builder strings.Builder
	appendIdentityPart(&builder, string(operand.Kind))
	appendIdentityPart(&builder, operand.Value)
	appendIdentityPart(&builder, operand.Source)
	appendIdentityPart(&builder, effectiveFieldBindingIdentity(operand.FieldBinding, operand.pendingFieldBinding))
	for i := range operand.Items {
		budget.step()
		appendIdentityPart(&builder, operandIdentity(&operand.Items[i], budget))
	}
	return builder.String()
}

func cloneOperand(operand *Operand, budget *parseBudget) *Operand {
	if operand == nil {
		return nil
	}
	budget.reserveOutput(1)
	copy := *operand
	copy.FieldBinding = cloneFieldBindingRef(operand.FieldBinding, budget)
	if operand.Items != nil {
		copy.Items = make([]Operand, len(operand.Items))
		for i := range operand.Items {
			budget.step()
			item := cloneOperand(&operand.Items[i], budget)
			copy.Items[i] = *item
		}
	}
	return &copy
}

func operandNodeCount(operand *Operand, budget *parseBudget) int {
	if operand == nil {
		return 0
	}
	count := 1
	for i := range operand.Items {
		budget.step()
		count += operandNodeCount(&operand.Items[i], budget)
	}
	return count
}

// predicateContextFor follows the owning grammar scope. A nested query has its
// own command nodes, so the nearest owner wins.
func predicateContextFor(node antlr.Tree, budget *parseBudget) PredicateContext {
	for parent := node; parent != nil; {
		budget.step()
		switch owner := parent.(type) {
		case IWhereCommandContext:
			return PredicateEval
		case IInputlookupCommandContext, ITstatsCommandContext, IMstatsCommandContext:
			return PredicateSearch
		case ISearchCommandContext:
			if owner.SEARCH() == nil && owner.GetStart().GetTokenIndex() > 0 {
				if !implicitPipelineFieldCondition(node) || !implicitSearchCommandOnlyHasFieldConditions(owner, budget) || searchCommandHasOpaqueExtractStage(owner, budget) {
					return ""
				}
			}
			return PredicateSearch
		}
		context, ok := parent.(antlr.ParserRuleContext)
		if !ok {
			break
		}
		parent = context.GetParent()
	}
	return ""
}

func implicitSearchCommandOnlyHasFieldConditions(owner ISearchCommandContext, budget *parseBudget) bool {
	if budget != nil {
		if allowed, ok := budget.implicitSearchFields[owner]; ok {
			return allowed
		}
	}
	allowed := owner != nil && searchExpressionOnlyHasFieldConditions(owner.SearchExpression(), budget)
	if budget != nil {
		if budget.implicitSearchFields == nil {
			budget.implicitSearchFields = make(map[ISearchCommandContext]bool)
		}
		budget.implicitSearchFields[owner] = allowed
	}
	return allowed
}

// implicitPipelineFieldCondition admits a field predicate parsed by the
// grammar from an otherwise generic implicit pipeline search stage. Command
// operands are excluded separately for recognized opaque extract/kv stages.
func implicitPipelineFieldCondition(node antlr.Tree) bool {
	condition, ok := node.(IConditionContext)
	return ok && conditionHasField(condition) && (condition.ComparisonOp() != nil || condition.IN() != nil)
}

func conditionHasField(ctx IConditionContext) bool {
	return ctx != nil && (ctx.FieldName() != nil || ctx.QUOTED_STRING() != nil)
}

func conditionValueNode(ctx IConditionContext) antlr.ParserRuleContext {
	if ctx == nil {
		return nil
	}
	if value := ctx.Value(); value != nil {
		return value
	}
	if value := ctx.SignedSearchValue(); value != nil {
		return value
	}
	return nil
}

func conditionFieldNode(ctx IConditionContext) antlr.Tree {
	if ctx == nil {
		return nil
	}
	if field := ctx.FieldName(); field != nil {
		return field
	}
	return ctx.QUOTED_STRING()
}

// SearchCommand is also a grammar fallback for otherwise unsupported stages.
// Only inventory an implicit condition when the whole expression consists of
// field conditions (including NOT and parentheses). A leading bare term or
// macro can be an unsupported command with option-like arguments, so leave
// that ambiguous form out of the condition inventory.
func searchExpressionOnlyHasFieldConditions(expression ISearchExpressionContext, budget *parseBudget) bool {
	if expression == nil {
		return false
	}
	terms := expression.AllSearchTerm()
	if len(terms) == 0 {
		return false
	}
	for _, term := range terms {
		budget.step()
		if !searchTermIsFieldCondition(term, budget) {
			return false
		}
	}
	return true
}

func searchTermIsFieldCondition(term ISearchTermContext, budget *parseBudget) bool {
	if term == nil {
		return false
	}
	budget.step()
	if condition := term.Condition(); condition != nil {
		return conditionHasField(condition) && (condition.ComparisonOp() != nil || condition.IN() != nil)
	}
	if nested := term.SearchTerm(); nested != nil {
		return searchTermIsFieldCondition(nested, budget)
	}
	if expression := term.SearchExpression(); expression != nil {
		return searchExpressionOnlyHasFieldConditions(expression, budget)
	}
	return false
}

func searchCommandHasOpaqueExtractStage(owner ISearchCommandContext, budget *parseBudget) bool {
	for parent := antlr.Tree(owner); parent != nil; {
		budget.step()
		if stage, ok := parent.(*PipelineStageContext); ok {
			return splExtractKVStage(stage, budget) != ""
		}
		context, ok := parent.(antlr.ParserRuleContext)
		if !ok {
			return false
		}
		parent = context.GetParent()
	}
	return false
}

func operandFromValue(ctx IValueContext, syntax PredicateContext) *Operand {
	if ctx == nil {
		return nil
	}
	source := ctx.GetText()
	value := source
	if ctx.QUOTED_STRING() != nil {
		value = decodeSPLQuotedOperand(trimMatchingQuotes(source))
		if syntax == PredicateEval && strings.HasPrefix(source, "'") {
			return &Operand{Kind: OperandField, Source: source, Value: value}
		}
		return &Operand{Kind: OperandString, Source: source, Value: value}
	}
	if ctx.NUMBER() != nil {
		return &Operand{Kind: OperandNumber, Source: source, Value: value}
	}
	if syntax == PredicateEval && ctx.IDENTIFIER() != nil {
		if unresolvedEvalName(value) {
			return nil
		}
		return &Operand{Kind: OperandField, Source: source, Value: value}
	}
	if syntax == PredicateEval {
		return nil
	}
	return &Operand{Kind: OperandBare, Source: source, Value: value}
}

func operandFromValueListItem(ctx antlr.ParserRuleContext, syntax PredicateContext) *Operand {
	if ctx == nil {
		return nil
	}
	if patternCtx, ok := ctx.(ISearchListPatternContext); ok {
		pattern := patternCtx
		if syntax == PredicateEval {
			return nil
		}
		source := pattern.GetText()
		parts := pattern.AllSearchListPatternPart()
		if len(parts) == 2 && parts[0].GetStart().GetTokenType() == SPLParserMINUS && parts[1].GetStart().GetTokenType() == SPLParserNUMBER {
			return &Operand{Kind: OperandNumber, Source: source, Value: source}
		}
		return &Operand{Kind: OperandBare, Source: source, Value: source}
	}
	if valueCtx, ok := ctx.(IValueContext); ok {
		return operandFromValue(valueCtx, syntax)
	}
	return nil
}

func valueListEntries(ctx IValueListContext) []antlr.ParserRuleContext {
	if ctx == nil {
		return nil
	}
	entries := make([]antlr.ParserRuleContext, 0, ctx.GetChildCount()/2+1)
	for i := 0; i < ctx.GetChildCount(); i++ {
		child := ctx.GetChild(i)
		if value, ok := child.(IValueContext); ok {
			entries = append(entries, value)
			continue
		}
		if pattern, ok := child.(ISearchListPatternContext); ok {
			entries = append(entries, pattern)
		}
	}
	return entries
}

// Decode one authored escape layer. Unknown escapes remain literal so a path
// cannot silently lose a backslash; legacy Condition.Value stays separate.
func decodeSPLQuotedOperand(source string) string {
	var decoded strings.Builder
	decoded.Grow(len(source))
	for i := 0; i < len(source); i++ {
		if source[i] != '\\' || i+1 >= len(source) {
			decoded.WriteByte(source[i])
			continue
		}
		i++
		switch source[i] {
		case '\\', '"', '\'', '|':
			decoded.WriteByte(source[i])
		case 't':
			decoded.WriteByte('\t')
		case 'n':
			decoded.WriteByte('\n')
		case 'r':
			decoded.WriteByte('\r')
		default:
			decoded.WriteByte('\\')
			decoded.WriteByte(source[i])
		}
	}
	return decoded.String()
}

func operandFromField(ctx IFieldNameContext, syntax PredicateContext) *Operand {
	if ctx == nil {
		return nil
	}
	source := ctx.GetText()
	if syntax == PredicateEval {
		if ctx.NUMBER() != nil {
			return &Operand{Kind: OperandNumber, Source: source, Value: source}
		}
		if unresolvedEvalName(source) {
			return nil
		}
		// The search grammar permits hyphenated names. In eval syntax that
		// spelling is arithmetic unless it is quoted.
		if strings.Contains(source, "-") {
			return nil
		}
	}
	return &Operand{Kind: OperandField, Source: source, Value: source}
}

func unresolvedEvalName(value string) bool {
	switch strings.ToLower(value) {
	case "true", "false", "null":
		return true
	}
	return false
}

func invertComparison(op string) string {
	switch op {
	case "<":
		return ">"
	case "<=":
		return ">="
	case ">":
		return "<"
	case ">=":
		return "<="
	}
	return op
}

func directConditionOperands(ctx IConditionContext, syntax PredicateContext, budget *parseBudget) (lhs, rhs *Operand, scalar bool) {
	if ctx == nil || !conditionHasField(ctx) {
		return nil, nil, false
	}
	if field := ctx.FieldName(); field != nil {
		lhs = operandFromField(field, syntax)
	} else if quoted := ctx.QUOTED_STRING(); quoted != nil {
		source := quoted.GetText()
		lhs = &Operand{Kind: OperandField, Source: source, Value: decodeSPLQuotedOperand(trimMatchingQuotes(source))}
	}
	if ctx.Value() != nil {
		rhs = operandFromValue(ctx.Value(), syntax)
	} else if value := ctx.SignedSearchValue(); value != nil && syntax == PredicateSearch {
		source := value.GetText()
		rhs = &Operand{Kind: OperandNumber, Source: source, Value: source}
	}
	if ctx.IN() != nil && ctx.ValueList() != nil {
		for _, item := range valueListEntries(ctx.ValueList()) {
			budget.step()
			if operandFromValueListItem(item, syntax) == nil {
				return lhs, nil, true
			}
		}
	}
	if syntax == PredicateEval {
		if lhs == nil || (ctx.Value() != nil && rhs == nil) {
			return lhs, rhs, true
		}
		if ctx.ComparisonOp() != nil && lhs.Kind != OperandField && rhs != nil && rhs.Kind != OperandField {
			return lhs, rhs, true
		}
		if ctx.IN() != nil && lhs.Kind != OperandField {
			return lhs, rhs, true
		}
	}
	return lhs, rhs, false
}

func directAdditiveOperand(ctx IAdditiveExpressionContext, budget *parseBudget) *Operand {
	mul, ok := directRuleChild[IMultiplicativeExpressionContext](ctx, budget)
	if !ok {
		return nil
	}
	unary, ok := directRuleChild[IUnaryExpressionContext](mul, budget)
	if !ok {
		return nil
	}
	negative := false
	if unary.MINUS() != nil && unary.GetChildCount() == 2 {
		negative = true
		unary = unary.UnaryExpression()
	}
	primary, ok := directRuleChild[IPrimaryExpressionContext](unary, budget)
	if !ok {
		return nil
	}
	var operand *Operand
	if primary.Value() != nil && primary.GetChildCount() == 1 {
		operand = operandFromValue(primary.Value(), PredicateEval)
	} else if primary.FieldName() != nil && primary.GetChildCount() == 1 {
		operand = operandFromField(primary.FieldName(), PredicateEval)
	}
	if operand == nil {
		return nil
	}
	if negative {
		if operand.Kind != OperandNumber {
			return nil
		}
		operand.Source = "-" + operand.Source
		operand.Value = "-" + operand.Value
	}
	return operand
}

// LIKE accepts direct field/string operands through transparent parentheses.
// Keep this separate from ordinary comparisons: an unquoted dotted spelling
// is eval concatenation, not a literal field name in an infix LIKE predicate.
func directLikeOperand(ctx IAdditiveExpressionContext, budget *parseBudget) *Operand {
	mul, ok := directRuleChild[IMultiplicativeExpressionContext](ctx, budget)
	if !ok {
		return nil
	}
	unary, ok := directRuleChild[IUnaryExpressionContext](mul, budget)
	if !ok {
		return nil
	}
	primary, ok := directRuleChild[IPrimaryExpressionContext](unary, budget)
	if !ok {
		return nil
	}
	return directLikePrimaryOperand(primary, budget)
}

func directLikePrimaryOperand(primary IPrimaryExpressionContext, budget *parseBudget) *Operand {
	budget.step()
	if primary == nil {
		return nil
	}
	if primary.GetChildCount() == 3 && primary.LPAREN() != nil && primary.RPAREN() != nil && primary.Expression() != nil {
		return directLikePrimaryOperand(directArgumentPrimary(primary.Expression(), budget), budget)
	}
	if primary.GetChildCount() != 1 {
		return nil
	}
	var operand *Operand
	if primary.Value() != nil {
		operand = operandFromValue(primary.Value(), PredicateEval)
	} else if primary.FieldName() != nil {
		operand = operandFromField(primary.FieldName(), PredicateEval)
	}
	if operand != nil && operand.Kind == OperandField && !strings.HasPrefix(operand.Source, "'") && strings.Contains(operand.Source, ".") {
		return nil
	}
	return operand
}

func directExpressionOperand(ctx IExpressionContext, budget *parseBudget) *Operand {
	primary := directArgumentPrimary(ctx, budget)
	if primary == nil || primary.GetChildCount() != 1 {
		return nil
	}
	if primary.Value() != nil {
		return operandFromValue(primary.Value(), PredicateEval)
	}
	if primary.FieldName() != nil {
		return operandFromField(primary.FieldName(), PredicateEval)
	}
	return nil
}

package spl

import (
	"strings"
	"unicode"

	"github.com/antlr4-go/antlr/v4"
)

// BooleanOperator represents parsed boolean expression operators.
type BooleanOperator string

const (
	BooleanCondition BooleanOperator = "condition"
	BooleanAnd       BooleanOperator = "and"
	BooleanOr        BooleanOperator = "or"
	BooleanScalar    BooleanOperator = "scalar"
)

// ConditionExpression preserves boolean grouping over extracted Conditions.
// ConditionIndex references ParseResult.Conditions.
type ConditionExpression struct {
	Operator       BooleanOperator        `json:"operator"`
	ConditionIndex int                    `json:"condition_index"`
	Scalar         *ScalarPredicate       `json:"scalar,omitempty"`
	Children       []*ConditionExpression `json:"children,omitempty"`
}

func buildConditionExpression(tree antlr.Tree, conditions []Condition, budget *parseBudget) *ConditionExpression {
	expression, _ := buildConditionExpressionWithCompleteness(tree, conditions, budget, nil)
	return expression
}

// A nil expression can be intentional for a single filter or a command with
// no event predicate. incomplete distinguishes it from a dropped Boolean atom.
func buildConditionExpressionWithCompleteness(tree antlr.Tree, conditions []Condition, budget *parseBudget, sources conditionSourceBindings) (*ConditionExpression, bool) {
	if tree == nil {
		return nil, false
	}
	if expression, incomplete := buildPipelineConditionExpressionWithCompleteness(tree, conditions, budget, sources); incomplete {
		return nil, true
	} else if expression != nil && (len(conditions) >= 2 || containsScalarExpression(expression)) {
		return expression, false
	}
	if sources != nil {
		return nil, false
	}
	if len(conditions) < 2 {
		return nil, false
	}
	for _, candidate := range collectSPLSearchExpressions(tree, budget) {
		builder := &splExpressionBuilder{conditions: conditions, budget: budget}
		expression := builder.searchExpression(candidate)
		if builder.incomplete {
			return nil, true
		}
		if expression != nil && builder.next == len(conditions) {
			return expression, false
		}
	}
	return nil, false
}

func buildPipelineConditionExpressionWithCompleteness(tree antlr.Tree, conditions []Condition, budget *parseBudget, sources conditionSourceBindings) (*ConditionExpression, bool) {
	builder := &splExpressionBuilder{conditions: conditions, budget: budget, sources: sources}
	if sources != nil {
		budget.step()
		builder.used = make([]bool, len(conditions))
	}
	expression := builder.tree(tree)
	if builder.incomplete {
		return nil, true
	}
	if sources != nil {
		for _, used := range builder.used {
			budget.step()
			if !used {
				return nil, true
			}
		}
	}
	if expression != nil && builder.next == len(conditions) {
		return expression, false
	}
	return nil, false
}

type splExpressionBuilder struct {
	budget     *parseBudget
	conditions []Condition
	sources    conditionSourceBindings
	used       []bool
	next       int
	incomplete bool
}

type conditionSourceBinding struct {
	first      int
	count      int
	invalid    bool
	scalar     *ScalarPredicate
	suppressed bool
	searchSpan bool
}

type conditionSourceBindings map[antlr.Tree]conditionSourceBinding

func (b *splExpressionBuilder) tree(node antlr.Tree) *ConditionExpression {
	b.budget.step()
	if node == nil {
		return nil
	}

	switch ctx := node.(type) {
	case ISubsearchContext:
		return nil
	case IAutoregressCommandContext, IAccumCommandContext:
		return nil
	case ISearchCommandContext:
		if stage, ok := ctx.GetParent().(IPipelineStageContext); ok {
			if analysis := cachedOutputcsv(stage); analysis != nil {
				b.incomplete = b.incomplete || analysis.status != "valid"
				return nil
			}
			if analysis := cachedMakeresults(stage); analysis != nil {
				b.incomplete = b.incomplete || analysis.invalid
				return nil
			}
			if recognized, valid := splAddinfoStage(stage, b.budget); recognized {
				if !valid {
					b.incomplete = true
				}
				return nil
			}
			if _, recognized := splAddtotalsStage(stage, b.budget); recognized {
				return nil
			}
			if splFilldownStage(stage, b.budget) {
				return nil
			}
			if splReverseStage(stage, b.budget) {
				return nil
			}
		}
		if implicitPipelineCommand(ctx, b.budget) {
			command := ctx.GetStart().GetText()
			if strings.EqualFold(command, "multisearch") {
				if !splMultisearchStage(ctx, b.budget) {
					b.incomplete = true
				}
			} else if !knownNonPredicatePipelineCommand(command) {
				b.incomplete = true
			}
			return nil
		}
		return b.searchExpression(ctx.SearchExpression())
	case IGenericCommandContext:
		if stage, ok := ctx.GetParent().(IPipelineStageContext); ok {
			if analysis := cachedOutputcsv(stage); analysis != nil {
				b.incomplete = b.incomplete || analysis.status != "valid"
				return nil
			}
			if analysis := cachedMakeresults(stage); analysis != nil {
				b.incomplete = b.incomplete || analysis.invalid
				return nil
			}
			if recognized, valid := splAddinfoStage(stage, b.budget); recognized {
				if !valid {
					b.incomplete = true
				}
				return nil
			}
			if _, recognized := splAddtotalsStage(stage, b.budget); recognized {
				return nil
			}
			if splFilldownStage(stage, b.budget) {
				return nil
			}
		}
		if !knownNonPredicatePipelineCommand(ctx.IDENTIFIER().GetText()) {
			b.incomplete = true
		}
		return nil
	case IHeadCommandContext:
		// A stopping expression can retain a false row; preserve it in the
		// authored stage source rather than as a global Boolean predicate.
		return nil
	case IWhereCommandContext:
		return b.whereExpression(ctx.Expression())
	case ITstatsCommandContext:
		return b.searchExpression(ctx.SearchExpression())
	case IMstatsCommandContext:
		return b.searchExpression(ctx.SearchExpression())
	case IInputlookupCommandContext:
		return b.whereExpression(ctx.Expression())
	}

	var expression *ConditionExpression
	for i := 0; i < node.GetChildCount(); i++ {
		expression = combineConditionExpressions(BooleanAnd, expression, b.tree(node.GetChild(i)))
	}
	return expression
}

// The grammar accepts a later unprefixed searchCommand as a generic pipeline
// command. Only the first stage of a query without a leading pipe is an
// implicit search; this decision is local to each parsed query scope.
func implicitPipelineCommand(ctx ISearchCommandContext, budget *parseBudget) bool {
	budget.step()
	if ctx.SEARCH() != nil {
		return false
	}
	stage, stageOK := ctx.GetParent().(IPipelineStageContext)
	if !stageOK {
		return false
	}
	query, queryOK := stage.GetParent().(IQueryContext)
	if !queryOK {
		return false
	}
	return query.GetChildCount() == 0 || query.GetChild(0) != stage
}

// These known generic stages add no event predicate: resource writes are
// represented by metadata, makeresults generates rows for later stages, and
// appendcols combines columns without adding a parent event predicate.
func knownNonPredicatePipelineCommand(name string) bool {
	switch strings.ToLower(name) {
	case "outputlookup", "collect", "makeresults", "appendcols":
		return true
	}
	return false
}

func splMultisearchStage(ctx ISearchCommandContext, budget *parseBudget) bool {
	if ctx == nil || !implicitPipelineCommand(ctx, budget) || ctx.SearchExpression() == nil {
		return false
	}
	terms := ctx.SearchExpression().AllSearchTerm()
	if len(terms) < 3 || len(ctx.SearchExpression().AllLogicalOp()) != 0 ||
		terms[0].BareWord() == nil || !strings.EqualFold(terms[0].BareWord().GetText(), "multisearch") {
		return false
	}
	for _, term := range terms[1:] {
		budget.step()
		if term.Subsearch() == nil {
			return false
		}
	}
	return true
}

func collectSPLSearchExpressions(tree antlr.Tree, budget *parseBudget) []ISearchExpressionContext {
	var expressions []ISearchExpressionContext
	var visit func(antlr.Tree)
	visit = func(node antlr.Tree) {
		budget.step()
		if node == nil {
			return
		}
		if expression, ok := node.(ISearchExpressionContext); ok {
			expressions = append(expressions, expression)
		}
		for i := 0; i < node.GetChildCount(); i++ {
			visit(node.GetChild(i))
		}
	}
	visit(tree)
	return expressions
}

func (b *splExpressionBuilder) searchExpression(ctx ISearchExpressionContext) *ConditionExpression {
	b.budget.step()
	if ctx == nil {
		// tstats and mstats without a where clause
		return nil
	}
	// Search has higher OR precedence than explicit and implicit AND.
	// Finish each contiguous OR group before joining it to the conjunction.
	// whereExpression uses the separate AND-before-OR expression grammar.
	var expression, orGroup *ConditionExpression
	operator := BooleanAnd
	for _, child := range ctx.GetChildren() {
		switch node := child.(type) {
		case ILogicalOpContext:
			operator = BooleanAnd
			if strings.EqualFold(node.GetText(), "OR") {
				operator = BooleanOr
			}
		case ISearchTermContext:
			for _, next := range b.searchTermExpressions(node) {
				if operator == BooleanOr {
					orGroup = combineConditionExpressions(BooleanOr, orGroup, next)
				} else {
					expression = combineConditionExpressions(BooleanAnd, expression, orGroup)
					orGroup = next
				}
				operator = BooleanAnd
			}
		}
	}
	return combineConditionExpressions(BooleanAnd, expression, orGroup)
}

func (b *splExpressionBuilder) searchTerm(ctx ISearchTermContext) *ConditionExpression {
	var expression *ConditionExpression
	for _, part := range b.searchTermExpressions(ctx) {
		expression = combineConditionExpressions(BooleanAnd, expression, part)
	}
	return expression
}

func (b *splExpressionBuilder) searchTermExpressions(ctx ISearchTermContext) []*ConditionExpression {
	b.budget.step()
	if ctx == nil {
		return nil
	}
	if scalar := b.sources[ctx].scalar; scalar != nil {
		if hasUnsupportedSearchOperand(ctx.Subsearch(), b.budget) {
			b.incomplete = true
			return nil
		}
		b.budget.reserveOutput(1)
		copy := *scalar
		return []*ConditionExpression{{Operator: BooleanScalar, ConditionIndex: -1, Scalar: &copy}}
	}
	if ctx.NOT() != nil {
		parts := b.searchTermExpressions(ctx.SearchTerm())
		if len(parts) > 0 {
			parts[0] = demorganConditionExpression(parts[0])
		}
		return parts
	}
	if nested := ctx.SearchExpression(); nested != nil {
		return []*ConditionExpression{b.searchExpression(nested)}
	}
	if ctx.Condition() != nil {
		shape := classifyCondition(ctx.Condition(), b.budget)
		switch shape.kind {
		case predicateAtom:
			count := 1
			if binding := b.sources[shape.source]; binding.searchSpan {
				count = binding.count
			}
			parts := make([]*ConditionExpression, 0, count)
			for i := 0; i < count; i++ {
				b.budget.step()
				parts = append(parts, b.boundCondition(shape.source, i, count))
			}
			return parts
		case predicateNeutral:
			return nil
		default:
			b.incomplete = true
			return nil
		}
	}
	if bare := ctx.BareWord(); bare != nil && b.sources[bare].suppressed {
		return nil
	}
	if bare := ctx.BareWord(); bare != nil && bareWordIsSearchPredicate(bare, b.budget) {
		var parts []*ConditionExpression
		span := searchBareWordSpan(bare, b.budget)
		for i := range span {
			b.budget.step()
			parts = append(parts, b.boundCondition(bare, i, len(span)))
		}
		return parts
	}
	return nil
}

// searchBareWordSpan joins only physically adjacent unquoted bare-word pieces.
// The grammar can parse key* as two terms, whereas key * is an implicit AND.
// Extraction and expression construction must consume the same single leaf.
func searchBareWordSpan(ctx IBareWordContext, budget *parseBudget) []string {
	parts := searchBareWordParts(ctx, budget)
	values := make([]string, len(parts))
	for i := range parts {
		budget.step()
		values[i] = parts[i].value
	}
	return values
}

type bareSearchPart struct {
	value       string
	start, stop int
}

func splitBareSearchParts(value string, start int, budget *parseBudget) []bareSearchPart {
	runes := []rune(value)
	var parts []bareSearchPart
	partStart := -1
	for i, character := range runes {
		budget.step()
		if unicode.IsSpace(character) {
			if partStart >= 0 {
				parts = append(parts, bareSearchPart{string(runes[partStart:i]), start + partStart, start + i - 1})
				partStart = -1
			}
		} else if partStart < 0 {
			partStart = i
		}
	}
	if partStart >= 0 {
		parts = append(parts, bareSearchPart{string(runes[partStart:]), start + partStart, start + len(runes) - 1})
	}
	return parts
}

// Recovery may create an empty rule whose stop precedes its start token.
func validSearchSourceSpan(ctx antlr.ParserRuleContext) bool {
	return ctx != nil && ctx.GetStart() != nil && ctx.GetStop() != nil && ctx.GetStart().GetInputStream() != nil && ctx.GetStart().GetStart() >= 0 && ctx.GetStop().GetStop() >= ctx.GetStart().GetStart()
}

func searchBareWordParts(ctx IBareWordContext, budget *parseBudget) []bareSearchPart {
	budget.step()
	if !validSearchSourceSpan(ctx) {
		return nil
	}
	start := ctx.GetStart().GetStart()
	stop := ctx.GetStop().GetStop()
	value := ctx.GetStart().GetInputStream().GetText(start, stop)
	if ctx.QUOTED_STRING() != nil {
		return []bareSearchPart{{trimMatchingQuotes(value), start, stop}}
	}
	term, ok := ctx.GetParent().(ISearchTermContext)
	if !ok {
		return splitBareSearchParts(value, start, budget)
	}
	for {
		budget.step()
		parent, nested := term.GetParent().(ISearchTermContext)
		if !nested {
			break
		}
		term = parent
	}
	expression, ok := term.GetParent().(ISearchExpressionContext)
	if !ok {
		return splitBareSearchParts(value, start, budget)
	}
	terms := expression.AllSearchTerm()
	// A whole positive, unquoted search * stage adds no event predicate.
	// Keep wildcard operands inside Boolean expressions and negated terms.
	if len(terms) == 1 && value == "*" && term.NOT() == nil {
		if _, standalone := expression.GetParent().(ISearchCommandContext); standalone {
			return nil
		}
	}
	for i, candidate := range terms {
		budget.step()
		if candidate != term {
			continue
		}
		if i > 0 && adjacentBareSearchTerms(terms[i-1], candidate, budget) {
			return nil
		}
		for j := i + 1; j < len(terms) && adjacentBareSearchTerms(terms[j-1], terms[j], budget); j++ {
			stop = terms[j].GetStop().GetStop()
			value = ctx.GetStart().GetInputStream().GetText(start, stop)
		}
		break
	}
	return splitBareSearchParts(value, start, budget)
}

func adjacentBareSearchTerms(left, right ISearchTermContext, budget *parseBudget) bool {
	budget.step()
	for left != nil && left.NOT() != nil {
		budget.step()
		left = left.SearchTerm()
	}
	return validSearchSourceSpan(left) && validSearchSourceSpan(right) && left.BareWord() != nil && right.BareWord() != nil &&
		left.BareWord().QUOTED_STRING() == nil && right.BareWord().QUOTED_STRING() == nil &&
		left.GetStop().GetStop()+1 == right.GetStart().GetStart()
}

func hasUnsupportedSearchOperand(node antlr.Tree, budget *parseBudget) bool {
	budget.step()
	if search, ok := node.(ISearchCommandContext); ok && search.SEARCH() == nil {
		if stage, ok := search.GetParent().(IPipelineStageContext); ok && cachedOutputcsv(stage) != nil {
			return false
		}
		if search.GetStart().GetTokenIndex() > 0 {
			return false
		}
	}
	if term, ok := node.(ISearchTermContext); ok && term.MACRO() != nil {
		return true
	}
	if condition, ok := node.(IConditionContext); ok {
		if field := condition.FieldName(); field != nil && trimMatchingQuotes(field.GetText()) == "" {
			return true
		}
		if field := condition.QUOTED_STRING(); field != nil && trimMatchingQuotes(field.GetText()) == "" {
			return true
		}
	}
	for i := 0; i < node.GetChildCount(); i++ {
		if hasUnsupportedSearchOperand(node.GetChild(i), budget) {
			return true
		}
	}
	return false
}

// The grammar also accepts unknown pipeline commands as implicit searches.
// Only the initial stage can be an implicit search; subsequent searches use
// SEARCH. Do not turn an unknown command name or its arguments into keywords.
func bareWordIsSearchPredicate(ctx IBareWordContext, budget *parseBudget) bool {
	budget.step()
	for parent := ctx.GetParent(); parent != nil; parent = parent.GetParent() {
		budget.step()
		if search, ok := parent.(ISearchCommandContext); ok {
			return search.SEARCH() != nil || search.GetStart().GetTokenIndex() == 0
		}
	}
	return true
}

func (b *splExpressionBuilder) whereExpression(ctx IExpressionContext) *ConditionExpression {
	b.budget.step()
	if ctx == nil {
		return nil
	}
	if scalar := b.sources[ctx].scalar; scalar != nil {
		b.budget.reserveOutput(1)
		copy := *scalar
		return &ConditionExpression{Operator: BooleanScalar, ConditionIndex: -1, Scalar: &copy}
	}
	// ConditionExpression has no exclusive-or operator.
	if ctx.XOR() != nil {
		b.incomplete = true
		return nil
	}
	return b.orExpression(ctx.OrExpression())
}

func (b *splExpressionBuilder) orExpression(ctx IOrExpressionContext) *ConditionExpression {
	b.budget.step()
	if ctx == nil {
		return nil
	}
	children := ctx.AllAndExpression()
	if len(children) == 0 {
		return nil
	}
	var expression *ConditionExpression
	for _, child := range children {
		childExpression := b.andExpression(child)
		if childExpression == nil {
			if len(children) > 1 {
				return nil
			}
			continue
		}
		expression = combineConditionExpressions(BooleanOr, expression, childExpression)
	}
	return expression
}

func (b *splExpressionBuilder) andExpression(ctx IAndExpressionContext) *ConditionExpression {
	b.budget.step()
	if ctx == nil {
		return nil
	}
	var expression *ConditionExpression
	for _, child := range ctx.AllNotExpression() {
		expression = combineConditionExpressions(BooleanAnd, expression, b.notExpression(child))
	}
	return expression
}

func (b *splExpressionBuilder) notExpression(ctx INotExpressionContext) *ConditionExpression {
	b.budget.step()
	if ctx == nil {
		return nil
	}
	if ctx.NOT() != nil {
		return demorganConditionExpression(b.notExpression(ctx.NotExpression()))
	}
	return b.comparisonExpression(ctx.ComparisonExpression())
}

func (b *splExpressionBuilder) comparisonExpression(ctx IComparisonExpressionContext) *ConditionExpression {
	b.budget.step()
	if ctx == nil {
		return nil
	}
	shape := classifyComparison(ctx, b.budget)
	switch shape.kind {
	case predicateAtom:
		return b.boundCondition(shape.source, 0, 1)
	case predicateScalar:
		if scalar := b.sources[shape.source].scalar; scalar != nil {
			b.budget.reserveOutput(1)
			copy := *scalar
			return &ConditionExpression{Operator: BooleanScalar, ConditionIndex: -1, Scalar: &copy}
		}
		b.incomplete = true
		return nil
	case predicateParenthesis:
		return b.whereExpression(shape.nested)
	case predicateNeutral:
		return nil
	default:
		b.incomplete = true
		return nil
	}
}

func containsScalarExpression(expression *ConditionExpression) bool {
	if expression == nil {
		return false
	}
	if expression.Operator == BooleanScalar {
		return true
	}
	for _, child := range expression.Children {
		if containsScalarExpression(child) {
			return true
		}
	}
	return false
}

// projectFlatLogicalOps updates the legacy flat connector view only when the
// expression is a complete, one-to-one projection of its condition leaves.
// Scalar operands and malformed/duplicate indexes make that projection
// ambiguous, so in those cases the existing flat connectors are retained.
func projectFlatLogicalOps(conditions []Condition, expression *ConditionExpression, budget *parseBudget) {
	if expression == nil || len(conditions) == 0 {
		return
	}
	budget.step() // projected connector scratch space
	logicalOps := make([]string, len(conditions))
	budget.step() // projected condition index set
	seen := make([]bool, len(conditions))
	count := 0
	lastIndex := -1
	var visit func(*ConditionExpression, string) bool
	visit = func(node *ConditionExpression, incoming string) bool {
		budget.step()
		if node == nil {
			return false
		}
		switch node.Operator {
		case BooleanScalar:
			return false
		case BooleanCondition:
			if node.ConditionIndex < 0 || node.ConditionIndex >= len(conditions) || seen[node.ConditionIndex] || node.ConditionIndex <= lastIndex {
				return false
			}
			seen[node.ConditionIndex] = true
			lastIndex = node.ConditionIndex
			logicalOps[node.ConditionIndex] = incoming
			count++
			return true
		case BooleanAnd, BooleanOr:
			if len(node.Children) == 0 {
				return false
			}
			for i, child := range node.Children {
				connector := incoming
				if i > 0 {
					connector = strings.ToUpper(string(node.Operator))
				}
				if !visit(child, connector) {
					return false
				}
			}
			return true
		default:
			return false
		}
	}
	if !visit(expression, "AND") || count != len(conditions) {
		return
	}
	for i := range conditions {
		budget.step()
		if !seen[i] {
			return
		}
	}
	for i := range conditions {
		budget.step()
		conditions[i].LogicalOp = logicalOps[i]
	}
}

type predicateShapeKind uint8

const (
	predicateUnsupported predicateShapeKind = iota
	predicateAtom
	predicateParenthesis
	predicateNeutral
	predicateScalar
)

type predicateShape struct {
	kind   predicateShapeKind
	source antlr.Tree
	nested IExpressionContext
}

func directRuleChild[T antlr.Tree](node antlr.Tree, budget *parseBudget) (T, bool) {
	var zero T
	budget.step()
	if node == nil || node.GetChildCount() != 1 {
		return zero, false
	}
	child, ok := node.GetChild(0).(T)
	return child, ok
}

// classifyComparison descends only through a complete operator-free grammar
// chain. A recognizable descendant of arithmetic or an outer comparison is
// never enough to claim the whole predicate.
func classifyComparison(ctx IComparisonExpressionContext, budget *parseBudget) predicateShape {
	if ctx == nil {
		return predicateShape{}
	}
	if ctx.IN() != nil {
		if representedInfixMembership(ctx, budget) {
			return predicateShape{kind: predicateAtom, source: ctx}
		}
		return eligibleScalarShape(ctx, budget)
	}
	if ctx.LIKE() != nil {
		operands := ctx.AllAdditiveExpression()
		if ctx.GetChildCount() == 3 && len(operands) == 2 {
			lhs := directLikeOperand(operands[0], budget)
			rhs := directLikeOperand(operands[1], budget)
			if lhs != nil && lhs.Kind == OperandField && rhs != nil && rhs.Kind == OperandString {
				return predicateShape{kind: predicateAtom, source: ctx}
			}
		}
		return eligibleScalarShape(ctx, budget)
	}
	if ctx.ArithmeticRhs() != nil {
		return eligibleScalarShape(ctx, budget)
	}
	if condition, ok := directRuleChild[IConditionContext](ctx, budget); ok {
		shape := classifyCondition(condition, budget)
		if shape.kind == predicateScalar {
			shape.source = ctx
		}
		return shape
	}
	if ctx.GetChildCount() == 3 && ctx.ComparisonOp() != nil {
		operands := ctx.AllAdditiveExpression()
		if len(operands) == 2 {
			left := directAdditiveOperand(operands[0], budget)
			right := directAdditiveOperand(operands[1], budget)
			if left != nil && right != nil && (left.Kind == OperandField || right.Kind == OperandField) {
				return predicateShape{kind: predicateAtom, source: ctx}
			}
		}
		return eligibleScalarShape(ctx, budget)
	}
	additive, ok := directRuleChild[IAdditiveExpressionContext](ctx, budget)
	if !ok {
		return predicateShape{}
	}
	multiplicative, ok := directRuleChild[IMultiplicativeExpressionContext](additive, budget)
	if !ok {
		return predicateShape{}
	}
	unary, ok := directRuleChild[IUnaryExpressionContext](multiplicative, budget)
	if !ok {
		return predicateShape{}
	}
	if primary, ok := directRuleChild[IPrimaryExpressionContext](unary, budget); ok && primary.FunctionCall() != nil {
		return eligibleScalarShape(ctx, budget)
	}
	if primary, ok := directRuleChild[IPrimaryExpressionContext](unary, budget); ok && primary.Value() != nil {
		return eligibleScalarShape(ctx, budget)
	}
	primary, ok := directRuleChild[IPrimaryExpressionContext](unary, budget)
	if !ok || primary.GetChildCount() != 3 || primary.LPAREN() == nil || primary.RPAREN() == nil || primary.Expression() == nil {
		return predicateShape{}
	}
	budget.step()
	if primary.GetChild(0) != primary.LPAREN() || primary.GetChild(1) != primary.Expression() || primary.GetChild(2) != primary.RPAREN() {
		return predicateShape{}
	}
	return predicateShape{kind: predicateParenthesis, nested: primary.Expression()}
}

func classifyCondition(ctx IConditionContext, budget *parseBudget) predicateShape {
	budget.step()
	if ctx == nil {
		return predicateShape{}
	}
	if indexTimeModifierSearch(ctx, budget) != nil {
		return predicateShape{}
	}
	if conditionHasField(ctx) {
		value := conditionValueNode(ctx)
		comparison := ctx.ComparisonOp() != nil && value != nil && ctx.GetChildCount() == 3 &&
			ctx.GetChild(0) == conditionFieldNode(ctx) && ctx.GetChild(1) == ctx.ComparisonOp() && ctx.GetChild(2) == value
		literalIN := ctx.IN() != nil && ctx.ValueList() != nil && ctx.Subsearch() == nil && ctx.GetChildCount() == 5 &&
			ctx.GetChild(0) == conditionFieldNode(ctx) && ctx.GetChild(1) == ctx.IN() && ctx.GetChild(2) == ctx.LPAREN() &&
			ctx.GetChild(3) == ctx.ValueList() && ctx.GetChild(4) == ctx.RPAREN()
		if !comparison && !literalIN {
			return predicateShape{}
		}
		syntax := predicateContextFor(ctx, budget)
		if syntax == PredicateEval && evalWildcardInCondition(ctx, budget) {
			return predicateShape{}
		}
		_, _, scalar := directConditionOperands(ctx, syntax, budget)
		if scalar {
			return eligibleScalarShape(ctx, budget)
		}
		if isExcludedConditionField(ctx, syntax, budget) {
			return predicateShape{kind: predicateNeutral}
		}
		return predicateShape{kind: predicateAtom, source: ctx}
	}
	call, ok := directRuleChild[IFunctionCallContext](ctx, budget)
	if !ok {
		return predicateShape{}
	}
	if !representedBareFunction(call, budget) {
		return eligibleScalarShape(ctx, budget)
	}
	return predicateShape{kind: predicateAtom, source: call}
}

func evalWildcardInCondition(ctx IConditionContext, budget *parseBudget) bool {
	if value := ctx.Value(); value != nil && value.WildcardValue() != nil {
		return true
	}
	if ctx.ValueList() != nil {
		for _, item := range valueListEntries(ctx.ValueList()) {
			budget.step()
			if value, ok := item.(IValueContext); ok && value.WildcardValue() != nil {
				return true
			}
		}
	}
	return false
}

// Search wildcard values can consume an arithmetic multiplication token (b*2
// can become b* followed by an adjacent 2). Never certify that partial parse
// as a complete scalar predicate.
func ambiguousArithmeticWildcard(node antlr.Tree, budget *parseBudget) bool {
	budget.step()
	if _, ok := node.(IWildcardValueContext); ok {
		return true
	}
	if field, ok := node.(IFieldNameContext); ok && field.WILDCARD() != nil {
		return true
	}
	for i := 0; i < node.GetChildCount(); i++ {
		if ambiguousArithmeticWildcard(node.GetChild(i), budget) {
			return true
		}
	}
	return false
}

func eligibleScalarShape(node antlr.Tree, budget *parseBudget) predicateShape {
	if ambiguousArithmeticWildcard(node, budget) || unresolvedScalarExpansion(node, budget) {
		return predicateShape{}
	}
	return predicateShape{kind: predicateScalar, source: node}
}

// An enclosing scalar cannot be complete if a macro or subsearch must expand
// before its value is known. The nested query remains independently parsed.
func unresolvedScalarExpansion(node antlr.Tree, budget *parseBudget) bool {
	budget.step()
	if _, nested := node.(ISubsearchContext); nested {
		return true
	}
	if terminal, ok := node.(antlr.TerminalNode); ok {
		return terminal.GetSymbol().GetTokenType() == SPLParserMACRO
	}
	for i := 0; i < node.GetChildCount(); i++ {
		if unresolvedScalarExpansion(node.GetChild(i), budget) {
			return true
		}
	}
	return false
}

func representedBareFunction(call IFunctionCallContext, budget *parseBudget) bool {
	budget.step()
	if call == nil || call.ArgumentList() == nil || call.GetChildCount() != 4 ||
		call.GetChild(1) != call.LPAREN() || call.GetChild(2) != call.ArgumentList() || call.GetChild(3) != call.RPAREN() {
		return false
	}
	args := call.ArgumentList()
	if call.IN() != nil {
		if predicateContextFor(call, budget) != PredicateEval {
			return false
		}
		expressions := args.AllExpression()
		if len(expressions) < 2 || args.GetChildCount() != 2*len(expressions)-1 || !directInFieldArgument(expressions[0], budget) {
			return false
		}
		for _, expression := range expressions[1:] {
			budget.step()
			operand := directExpressionOperand(expression, budget)
			if operand == nil || (operand.Kind != OperandString && operand.Kind != OperandNumber) {
				return false
			}
		}
		return true
	}
	if call.ISNULL() != nil || call.ISNOTNULL() != nil {
		if args.GetChildCount() != 1 {
			return false
		}
		field, ok := args.GetChild(0).(IExpressionContext)
		return ok && directFieldArgument(field, budget)
	}
	if args.GetChildCount() != 3 || args.COMMA(0) == nil {
		return false
	}
	first, firstOK := args.GetChild(0).(IExpressionContext)
	second, secondOK := args.GetChild(2).(IExpressionContext)
	if !firstOK || !secondOK || args.GetChild(1) != args.COMMA(0) {
		return false
	}
	if call.CIDRMATCH() != nil {
		return directQuotedArgument(first, budget) && directFieldArgument(second, budget)
	}
	return (call.MATCH() != nil || call.LIKE() != nil) && directFieldArgument(first, budget) && directQuotedArgument(second, budget)
}

func directArgumentPrimary(ctx IExpressionContext, budget *parseBudget) IPrimaryExpressionContext {
	or, ok := directRuleChild[IOrExpressionContext](ctx, budget)
	if !ok {
		return nil
	}
	and, ok := directRuleChild[IAndExpressionContext](or, budget)
	if !ok {
		return nil
	}
	not, ok := directRuleChild[INotExpressionContext](and, budget)
	if !ok {
		return nil
	}
	comparison, ok := directRuleChild[IComparisonExpressionContext](not, budget)
	if !ok {
		return nil
	}
	additive, ok := directRuleChild[IAdditiveExpressionContext](comparison, budget)
	if !ok {
		return nil
	}
	multiplicative, ok := directRuleChild[IMultiplicativeExpressionContext](additive, budget)
	if !ok {
		return nil
	}
	unary, ok := directRuleChild[IUnaryExpressionContext](multiplicative, budget)
	if !ok {
		return nil
	}
	primary, ok := directRuleChild[IPrimaryExpressionContext](unary, budget)
	if !ok {
		return nil
	}
	return primary
}

func directFieldArgument(ctx IExpressionContext, budget *parseBudget) bool {
	operand := directExpressionOperand(ctx, budget)
	return operand != nil && operand.Kind == OperandField
}

func directQuotedArgument(ctx IExpressionContext, budget *parseBudget) bool {
	primary := directArgumentPrimary(ctx, budget)
	return primary != nil && primary.GetChildCount() == 1 && primary.Value() != nil && primary.GetChild(0) == primary.Value() &&
		primary.Value().GetChildCount() == 1 && primary.Value().QUOTED_STRING() != nil && strings.HasPrefix(primary.Value().GetText(), `"`)
}

func (b *splExpressionBuilder) condition() *ConditionExpression {
	b.budget.step()
	if b.next >= len(b.conditions) {
		b.incomplete = true
		return nil
	}
	index := b.next
	b.next++
	return &ConditionExpression{Operator: BooleanCondition, ConditionIndex: index}
}

func (b *splExpressionBuilder) boundCondition(source antlr.Tree, offset, cardinality int) *ConditionExpression {
	if b.sources == nil {
		return b.condition()
	}
	b.budget.step()
	binding, found := b.sources[source]
	if !found || binding.invalid || binding.count != cardinality || offset < 0 || offset >= cardinality {
		b.incomplete = true
		return nil
	}
	index := binding.first + offset
	if index < 0 || index >= len(b.used) || index != b.next || b.used[index] {
		b.incomplete = true
		return nil
	}
	b.used[index] = true
	b.next++
	return &ConditionExpression{Operator: BooleanCondition, ConditionIndex: index}
}

func remapConditionExpression(expression *ConditionExpression, indexMap []int, budgets ...*parseBudget) *ConditionExpression {
	var budget *parseBudget
	if len(budgets) > 0 {
		budget = budgets[0]
	}
	budget.step()
	if expression == nil || len(indexMap) == 0 {
		return expression
	}
	switch expression.Operator {
	case BooleanScalar:
		if expression.Scalar == nil {
			return nil
		}
		budget.reserveOutput(1)
		copy := *expression.Scalar
		return &ConditionExpression{Operator: BooleanScalar, ConditionIndex: -1, Scalar: &copy}
	case BooleanCondition:
		if expression.ConditionIndex < 0 || expression.ConditionIndex >= len(indexMap) {
			return nil
		}
		mapped := indexMap[expression.ConditionIndex]
		if mapped < 0 {
			return nil
		}
		return &ConditionExpression{Operator: BooleanCondition, ConditionIndex: mapped}
	case BooleanAnd, BooleanOr:
		converted := &ConditionExpression{Operator: expression.Operator}
		for _, child := range expression.Children {
			budget.step()
			remapped := remapConditionExpression(child, indexMap, budget)
			if remapped == nil {
				continue
			}
			if remapped.Operator == expression.Operator {
				for _, grandchild := range remapped.Children {
					budget.step()
					converted.Children = appendUniqueConditionExpression(converted.Children, grandchild, budget)
				}
				continue
			}
			converted.Children = appendUniqueConditionExpression(converted.Children, remapped, budget)
		}
		if len(converted.Children) == 0 {
			return nil
		}
		if len(converted.Children) == 1 {
			return converted.Children[0]
		}
		return converted
	default:
		return nil
	}
}

func appendUniqueConditionExpression(children []*ConditionExpression, child *ConditionExpression, budgets ...*parseBudget) []*ConditionExpression {
	var budget *parseBudget
	if len(budgets) > 0 {
		budget = budgets[0]
	}
	for _, existing := range children {
		budget.step()
		if equalConditionExpression(existing, child, budget) {
			return children
		}
	}
	return append(children, child)
}

func equalConditionExpression(a, b *ConditionExpression, budgets ...*parseBudget) bool {
	var budget *parseBudget
	if len(budgets) > 0 {
		budget = budgets[0]
	}
	budget.step()
	if a == nil || b == nil {
		return a == b
	}
	if a.Operator != b.Operator || a.ConditionIndex != b.ConditionIndex || len(a.Children) != len(b.Children) {
		return false
	}
	if a.Operator == BooleanScalar {
		if a.Scalar == nil || b.Scalar == nil {
			return a.Scalar == b.Scalar
		}
		if *a.Scalar != *b.Scalar {
			return false
		}
	}
	for i := range a.Children {
		budget.step()
		if !equalConditionExpression(a.Children[i], b.Children[i], budget) {
			return false
		}
	}
	return true
}

func combineConditionExpressions(operator BooleanOperator, left, right *ConditionExpression) *ConditionExpression {
	if left == nil {
		return right
	}
	if right == nil {
		return left
	}
	combined := &ConditionExpression{Operator: operator}
	if left.Operator == operator {
		combined.Children = append(combined.Children, left.Children...)
	} else {
		combined.Children = append(combined.Children, left)
	}
	if right.Operator == operator {
		combined.Children = append(combined.Children, right.Children...)
	} else {
		combined.Children = append(combined.Children, right)
	}
	return combined
}

func demorganConditionExpression(expression *ConditionExpression) *ConditionExpression {
	if expression == nil {
		return nil
	}
	switch expression.Operator {
	case BooleanScalar:
		if expression.Scalar == nil {
			return nil
		}
		copy := *expression.Scalar
		copy.Negated = !copy.Negated
		return &ConditionExpression{Operator: BooleanScalar, ConditionIndex: -1, Scalar: &copy}
	case BooleanAnd:
		converted := &ConditionExpression{Operator: BooleanOr}
		for _, child := range expression.Children {
			converted.Children = append(converted.Children, demorganConditionExpression(child))
		}
		return converted
	case BooleanOr:
		converted := &ConditionExpression{Operator: BooleanAnd}
		for _, child := range expression.Children {
			converted.Children = append(converted.Children, demorganConditionExpression(child))
		}
		return converted
	default:
		return expression
	}
}

// Membership follows eval operand roles: unquoted dots concatenate values.
func directInFieldArgument(ctx IExpressionContext, budget *parseBudget) bool {
	operand := directMembershipPrimaryOperand(directArgumentPrimary(ctx, budget), budget)
	return operand != nil && operand.Kind == OperandField
}

func representedInfixMembership(ctx IComparisonExpressionContext, budget *parseBudget) bool {
	operands := ctx.AllAdditiveExpression()
	if len(operands) != 1 || ctx.ArgumentList() == nil {
		return false
	}
	lhs := directMembershipAdditiveOperand(operands[0], budget)
	if lhs == nil || lhs.Kind != OperandField {
		return false
	}
	args := ctx.ArgumentList().AllExpression()
	if len(args) == 0 {
		return false
	}
	for _, arg := range args {
		budget.step()
		operand := directMembershipPrimaryOperand(directArgumentPrimary(arg, budget), budget)
		if operand == nil {
			return false
		}
	}
	return true
}

// Command keywords are legal eval field names. They must not become opaque
// merely because additiveExpression selected value rather than fieldName.
func directMembershipPrimaryOperand(primary IPrimaryExpressionContext, budget *parseBudget) *Operand {
	budget.step()
	if primary == nil {
		return nil
	}
	if primary.GetChildCount() == 3 && primary.Expression() != nil {
		return directMembershipPrimaryOperand(directArgumentPrimary(primary.Expression(), budget), budget)
	}
	if primary.GetChildCount() == 1 && primary.Value() != nil && primary.Value().KeywordName() != nil {
		source := primary.Value().GetText()
		return &Operand{Kind: OperandField, Source: source, Value: source}
	}
	return directLikePrimaryOperand(primary, budget)
}

func directMembershipAdditiveOperand(ctx IAdditiveExpressionContext, budget *parseBudget) *Operand {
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
	return directMembershipPrimaryOperand(primary, budget)
}

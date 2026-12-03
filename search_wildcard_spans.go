package spl

import "strings"

// The native grammar retains legacy edge-wildcard nodes. Their skipped-space
// tokens can absorb a separate word, or leave a contiguous middle-pattern tail
// as a bare term. Normalize only proved search-value spans in the semantic view.
// The raw generated tree and lexer API remain unchanged.
func (e *conditionExtractor) EnterSearchExpression(ctx *SearchExpressionContext) {
	if !e.ownsDataflow(ctx) || predicateContextFor(ctx, e.budget) != PredicateSearch || e.conditionSources == nil {
		return
	}
	terms := ctx.AllSearchTerm()
	for i, term := range terms {
		e.budget.step()
		// Recovery can leave any NOT in the chain without its operand.
		for term != nil && term.NOT() != nil {
			e.budget.step()
			term = term.SearchTerm()
		}
		if !validSearchSourceSpan(term) {
			e.incompleteSearchTerm = true
			continue
		}
		condition := term.Condition()
		if condition == nil || condition.Value() == nil || condition.ComparisonOp() == nil || condition.Value().QUOTED_STRING() != nil || isExcludedConditionField(condition, PredicateSearch, e.budget) || indexTimeModifierSearch(condition, e.budget) != nil {
			continue
		}
		value := condition.Value()
		if value.GetStart() == nil || value.GetStop() == nil {
			e.incompleteSearchTerm = true
			continue
		}
		start, end := value.GetStart().GetStart(), value.GetStop().GetStop()
		// Recovered empty values can have a stop token before their start.
		if start < 0 || end < start || value.GetStart().GetInputStream() == nil {
			e.incompleteSearchTerm = true
			continue
		}
		last := terms[i]
		var claimed []IBareWordContext
		for j := i + 1; j < len(terms); j++ {
			e.budget.step()
			next := terms[j]
			if next == nil || next.GetStart() == nil || next.GetStop() == nil || last == nil || last.GetStop() == nil {
				e.incompleteSearchTerm = true
				break
			}
			bare := next.BareWord()
			if bare == nil || bare.QUOTED_STRING() != nil || last.GetStop().GetStop()+1 != next.GetStart().GetStart() {
				break
			}
			claimed = append(claimed, bare)
			end = next.GetStop().GetStop()
			last = next
		}
		for at := start; at <= end; at++ {
			e.budget.step()
		}
		text := value.GetStart().GetInputStream().GetText(start, end)
		if !strings.Contains(text, "*") {
			continue
		}
		parts := splitBareSearchParts(text, start, e.budget)
		if len(parts) == 0 || len(parts) == 1 && end == value.GetStop().GetStop() {
			continue
		}
		if e.searchWildcardParts == nil {
			e.searchWildcardParts = make(map[IConditionContext][]bareSearchPart)
		}
		e.searchWildcardParts[condition] = parts
		for _, bare := range claimed {
			e.budget.step()
			e.conditionSources[bare] = conditionSourceBinding{suppressed: true}
		}
	}
}

func (e *conditionExtractor) appendWildcardSearchRemainder(ctx *ConditionContext, parts []bareSearchPart) {
	if len(parts) < 2 {
		return
	}
	directNot := false
	for parent := ctx.GetParent(); parent != nil; parent = parent.GetParent() {
		e.budget.step()
		term, ok := parent.(ISearchTermContext)
		if !ok {
			break
		}
		if term.NOT() != nil {
			directNot = !directNot
		}
	}
	for _, part := range parts[1:] {
		e.budget.step()
		source := e.sourceMap.source(part.start, part.stop)
		e.appendSourcedCondition(Condition{Field: "_raw", Context: PredicateSearch, LHS: &Operand{Kind: OperandField, Value: "_raw"}, RHS: &Operand{Kind: OperandBare, Source: source, Value: part.value}, Operator: "contains", Value: part.value, Negated: e.negated != directNot, PipeStage: e.currentStage, LogicalOp: "AND"}, ctx)
	}
	binding := e.conditionSources[ctx]
	binding.searchSpan = true
	e.conditionSources[ctx] = binding
}

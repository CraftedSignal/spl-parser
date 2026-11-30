package spl

import "github.com/antlr4-go/antlr/v4"

type splTokenSpan struct {
	start int
	stop  int
}

// detectCaseModifier recognizes only a field-qualified CASE()/TERM() value in
// a search condition. The public predicate model cannot retain the modifier,
// so the whole authored condition is withheld and the Boolean result fails
// closed. Scanning is limited to the token sequence after the candidate RHS.
func (e *conditionExtractor) detectCaseModifier(ctx *ConditionContext) bool {
	if ctx == nil || ctx.FieldName() == nil || ctx.ComparisonOp() == nil || ctx.Value() == nil || e.tokenStream == nil {
		return false
	}
	value := ctx.Value()
	word := value.GetText()
	if word != "CASE" && word != "TERM" {
		return false
	}
	start := value.GetStart().GetTokenIndex()
	if start < 0 {
		return false
	}
	tokens := e.tokenStream.GetAllTokens()
	if start >= len(tokens) {
		return false
	}
	bound := ctx.GetStop().GetTokenIndex()
	for parent := ctx.GetParent(); parent != nil; parent = parent.GetParent() {
		e.budget.step()
		if search, ok := parent.(ISearchExpressionContext); ok {
			bound = search.GetStop().GetTokenIndex()
			break
		}
	}
	if bound < start || bound >= len(tokens) {
		bound = len(tokens) - 1
	}
	next := start + 1
	for next <= bound && tokens[next].GetChannel() != antlr.TokenDefaultChannel {
		e.budget.step()
		next++
	}
	if next > bound || tokens[next].GetTokenType() != SPLParserLPAREN {
		return false
	}
	depth := 0
	stop := -1
	for i := next; i <= bound; i++ {
		e.budget.step()
		if tokens[i].GetChannel() != antlr.TokenDefaultChannel {
			continue
		}
		switch tokens[i].GetTokenType() {
		case SPLParserLPAREN:
			depth++
		case SPLParserRPAREN:
			depth--
			if depth == 0 {
				stop = i
			}
		}
		if stop >= 0 {
			break
		}
	}
	e.unsupportedCaseModifier = true
	if stop < 0 {
		stop = bound
	}
	if stop >= start {
		e.caseModifierSpans = append(e.caseModifierSpans, splTokenSpan{start: start, stop: stop})
	}
	return true
}

func (e *conditionExtractor) insideCaseModifier(ctx antlr.ParserRuleContext) bool {
	if ctx == nil || len(e.caseModifierSpans) == 0 {
		return false
	}
	start := ctx.GetStart().GetTokenIndex()
	stop := ctx.GetStop().GetTokenIndex()
	for _, span := range e.caseModifierSpans {
		e.budget.step()
		if start <= span.stop && stop >= span.start {
			return true
		}
	}
	return false
}

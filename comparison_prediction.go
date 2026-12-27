package spl

import "github.com/antlr4-go/antlr/v4"

// isStandaloneExpressionFunction selects only a bounded, already-buffered
// call in the current query's eval or where expression. The grammar remains
// responsible for validating the call's arguments and caller.
func (p *SPLParser) isStandaloneExpressionFunction(ctx antlr.ParserRuleContext) bool {
	if ctx == nil {
		return false
	}
	stream, ok := p.GetTokenStream().(*budgetTokenStream)
	if !ok || stream == nil || stream.budget == nil || stream.CommonTokenStream == nil {
		return false
	}
	stream.budget.step()
	if ctx.GetRuleIndex() != SPLParserRULE_comparisonExpression {
		return false
	}
	stream.budget.step()
	startToken := ctx.GetStart()
	if startToken == nil {
		return false
	}
	start := stream.Index()
	if start < 0 || startToken.GetTokenIndex() != start {
		return false
	}
	size := stream.Size()
	if size <= start {
		return false
	}
	last := stream.Get(size - 1)
	if last == nil || last.GetTokenType() != antlr.TokenEOF || last.GetChannel() != antlr.TokenDefaultChannel {
		return false
	}
	eligible := false
	for current := ctx; current != nil; {
		stream.budget.step()
		switch current.GetRuleIndex() {
		case SPLParserRULE_searchTerm:
			return false
		case SPLParserRULE_evalAssignment, SPLParserRULE_whereCommand:
			eligible = true
		case SPLParserRULE_query:
			if !eligible {
				return false
			}
			return standaloneExpressionFunctionAt(stream, start, size)
		}
		parent, ok := current.GetParent().(antlr.ParserRuleContext)
		if !ok {
			return false
		}
		current = parent
	}
	return false
}

func standaloneExpressionFunctionAt(stream *budgetTokenStream, start, size int) bool {
	tokenAt := func(i int) antlr.Token {
		if i < 0 || i >= size {
			return nil
		}
		token := stream.Get(i)
		if token == nil || token.GetChannel() != antlr.TokenDefaultChannel {
			return nil
		}
		return token
	}
	headToken := tokenAt(start)
	if headToken == nil {
		return false
	}
	head := headToken.GetTokenType()
	switch head {
	case SPLParserIDENTIFIER, SPLParserEVAL, SPLParserIN, SPLParserMATCH, SPLParserLIKE, SPLParserCIDRMATCH, SPLParserISNOTNULL, SPLParserISNULL:
	default:
		return false
	}
	open := tokenAt(start + 1)
	if open == nil || open.GetTokenType() != SPLParserLPAREN || stream.budget.limits.maxNestingDepth < 1 {
		return false
	}
	stack := []int{SPLParserLPAREN}
	arguments := 0
	segment := false
	for index := start + 2; index < size; index++ {
		token := tokenAt(index)
		if token == nil {
			return false
		}
		kind := token.GetTokenType()
		switch kind {
		case antlr.TokenEOF:
			return false
		case SPLParserLPAREN, SPLParserLBRACKET, SPLParserLBRACE:
			if len(stack) == 1 {
				segment = true
			}
			if len(stack) >= stream.budget.limits.maxNestingDepth {
				return false
			}
			stack = append(stack, kind)
		case SPLParserRPAREN, SPLParserRBRACKET, SPLParserRBRACE:
			top := stack[len(stack)-1]
			if (kind == SPLParserRPAREN && top != SPLParserLPAREN) || (kind == SPLParserRBRACKET && top != SPLParserLBRACKET) || (kind == SPLParserRBRACE && top != SPLParserLBRACE) {
				return false
			}
			stack = stack[:len(stack)-1]
			if len(stack) != 0 {
				continue
			}
			if segment {
				arguments++
			} else if arguments > 0 {
				return false
			}
			if arguments == 0 && head != SPLParserIDENTIFIER && head != SPLParserEVAL {
				return false
			}
			if head == SPLParserIN && arguments < 2 {
				return false
			}
			next := tokenAt(index + 1)
			if next == nil {
				return false
			}
			switch next.GetTokenType() {
			case SPLParserCOMMA, SPLParserRPAREN, SPLParserRBRACKET, SPLParserPIPE, antlr.TokenEOF:
				return true
			case SPLParserAND:
				return next.GetText() == "AND"
			case SPLParserOR:
				return next.GetText() == "OR"
			case SPLParserXOR:
				return next.GetText() == "XOR"
			default:
				return false
			}
		case SPLParserCOMMA:
			if len(stack) == 1 {
				if !segment {
					return false
				}
				arguments++
				segment = false
			}
		default:
			if len(stack) == 1 {
				segment = true
			}
		}
	}
	return false
}

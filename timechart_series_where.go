package spl

import "strings"

func timechartSeriesWord(p *SPLParser, word string) bool {
	stream := p.GetTokenStream()
	if bounded, ok := stream.(*budgetTokenStream); ok {
		bounded.budget.step()
	}
	token := stream.LT(1)
	return token.GetStop()-token.GetStart()+1 == len(word) && strings.EqualFold(token.GetText(), word)
}

func isTimechartSeriesReducer(p *SPLParser) bool {
	return timechartSeriesWord(p, "count") || timechartSeriesWord(p, "sum") || timechartSeriesWord(p, "min") || timechartSeriesWord(p, "max")
}

// Keep rank numbers as authored text: recognition needs neither integer parsing
// nor an allocation proportional to their magnitude.
func isTimechartSeriesRank(p *SPLParser) bool {
	stream := p.GetTokenStream()
	token := stream.LT(1)
	if bounded, ok := stream.(*budgetTokenStream); ok {
		for i := token.GetStart(); i <= token.GetStop(); i++ {
			bounded.budget.step()
		}
	}
	text := token.GetText()
	prefix := 0
	switch {
	case len(text) > 3 && strings.EqualFold(text[:3], "top"):
		prefix = 3
	case len(text) > 6 && strings.EqualFold(text[:6], "bottom"):
		prefix = 6
	default:
		return false
	}
	for i := prefix; i < len(text); i++ {
		if text[i] < '0' || text[i] > '9' {
			return false
		}
	}
	return true
}

func validateTimechartSeriesReducer(p *SPLParser, ctx ITimechartSeriesReducerContext) {
	if bounded, ok := p.GetTokenStream().(*budgetTokenStream); ok {
		bounded.budget.step()
	}
	if ctx.IDENTIFIER() == nil {
		p.NotifyErrorListeners("timechart series reducer is missing", ctx.GetStart(), nil)
		return
	}
	if ctx.LPAREN() != nil && ctx.FieldName() == nil && ctx.QUOTED_STRING() == nil && !strings.EqualFold(ctx.IDENTIFIER().GetText(), "count") {
		p.NotifyErrorListeners("timechart series reducer requires a field", ctx.GetStart(), nil)
	}
	if field := ctx.FieldName(); field != nil && field.GetStart() != nil && field.GetStop() != nil {
		stream := p.GetTokenStream()
		for i := field.GetStart().GetTokenIndex(); i <= field.GetStop().GetTokenIndex(); i++ {
			if bounded, ok := stream.(*budgetTokenStream); ok {
				bounded.budget.step()
			}
			token := stream.Get(i)
			if token.GetTokenType() == SPLParserWILDCARD {
				p.NotifyErrorListeners("timechart series reducer does not support wildcard fields", token, nil)
				return
			}
		}
	}
	if quoted := ctx.QUOTED_STRING(); quoted != nil {
		token := quoted.GetSymbol()
		if bounded, ok := p.GetTokenStream().(*budgetTokenStream); ok {
			for i := token.GetStart(); i <= token.GetStop(); i++ {
				bounded.budget.step()
			}
		}
		if strings.ContainsAny(token.GetText(), "*?") {
			p.NotifyErrorListeners("timechart series reducer does not support wildcard fields", token, nil)
		} else if token.GetStop()-token.GetStart()+1 == 2 {
			p.NotifyErrorListeners("timechart series reducer requires a nonempty field", token, nil)
		}
	}
}

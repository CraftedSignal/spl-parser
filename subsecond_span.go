package spl

import (
	"strings"

	"github.com/antlr4-go/antlr/v4"
)

// The bin, chart and timechart references explicitly disallow 1000ms in a
// span-length. Keep this contextual: TIME_SPAN also represents relative times
// and alignment values, and the documentation's divisibility wording does not
// establish a broader rejection policy here.
func validateSubsecondSpan(p *SPLParser, token antlr.Token) {
	if token == nil {
		return
	}
	if bounded, ok := p.GetTokenStream().(*budgetTokenStream); ok {
		for i := token.GetStart(); i <= token.GetStop(); i++ {
			bounded.budget.step()
		}
	}
	if strings.TrimLeft(token.GetText(), "0") == "1000ms" {
		p.NotifyErrorListeners("span=1000ms is not allowed; use 1s", token, nil)
	}
}

func validateTimechartSpan(p *SPLParser, ctx ITimechartOptionContext) {
	name := ctx.GetStart()
	if name != nil && name.GetStop()-name.GetStart()+1 == len("span") && strings.EqualFold(name.GetText(), "span") && ctx.TIME_SPAN() != nil {
		validateSubsecondSpan(p, ctx.TIME_SPAN().GetSymbol())
	}
	if name == nil {
		return
	}
	nameLength := name.GetStop() - name.GetStart() + 1
	if nameLength != len("usenull") && nameLength != len("useother") {
		return
	}
	nameText := strings.ToLower(name.GetText())
	if nameText != "usenull" && nameText != "useother" {
		return
	}
	var valueEnd int
	switch {
	case ctx.QUOTED_STRING() != nil:
		valueEnd = ctx.QUOTED_STRING().GetSymbol().GetStop()
	case ctx.FieldName() != nil && ctx.FieldName().GetStop() != nil:
		valueEnd = ctx.FieldName().GetStop().GetStop()
	case ctx.NUMBER() != nil:
		valueEnd = ctx.NUMBER().GetSymbol().GetStop()
	case ctx.TIME_SPAN() != nil:
		valueEnd = ctx.TIME_SPAN().GetSymbol().GetStop()
	default:
		p.NotifyErrorListeners("invalid timechart boolean option", name, nil)
		return
	}
	if bounded, ok := p.GetTokenStream().(*budgetTokenStream); ok {
		for i := name.GetStart(); i <= valueEnd; i++ {
			bounded.budget.step()
		}
	}
	value := ""
	switch {
	case ctx.QUOTED_STRING() != nil:
		value = decodeSPLQuotedOperand(trimMatchingQuotes(ctx.QUOTED_STRING().GetText()))
	case ctx.FieldName() != nil:
		value = ctx.FieldName().GetText()
	case ctx.NUMBER() != nil:
		value = ctx.NUMBER().GetText()
	case ctx.TIME_SPAN() != nil:
		value = ctx.TIME_SPAN().GetText()
	}
	if !statsOptionBool(value) {
		p.NotifyErrorListeners("invalid timechart boolean option", name, nil)
	}
}

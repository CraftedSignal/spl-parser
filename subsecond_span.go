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
}

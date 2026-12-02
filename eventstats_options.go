package spl

import "strings"

// Native parsing also serves the stage classifier, which does not walk the
// extraction listener where aggregation options receive semantic validation.
func validateEventstatsOptions(p *SPLParser, ctx IEventstatsCommandContext) {
	for i, option := range ctx.AllStreamstatsOption() {
		value := ""
		switch {
		case option.QUOTED_STRING() != nil:
			value = decodeSPLQuotedOperand(trimMatchingQuotes(option.QUOTED_STRING().GetText()))
		case option.FieldName() != nil:
			value = option.FieldName().GetText()
		case option.NUMBER() != nil:
			value = option.NUMBER().GetText()
		}
		if option.IDENTIFIER() == nil {
			return
		}
		if i > 0 || !strings.EqualFold(option.IDENTIFIER().GetText(), "allnum") || !statsOptionBool(value) {
			p.NotifyErrorListeners("invalid or unsupported eventstats option", option.GetStart(), nil)
			return
		}
	}
}

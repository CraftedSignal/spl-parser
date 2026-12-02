package spl

// SPL1's optional dedup count is a positive integer. Validate natively so
// extraction, semantic conversion and pipeline classification share the rule.
func validateDedupCount(p *SPLParser, ctx IDedupCommandContext) {
	if fields := ctx.FieldList(); ctx.NUMBER() == nil && fields != nil {
		first := fields.GetStart()
		if first != nil && first.GetTokenType() == SPLParserNUMBER {
			options := ctx.AllDedupOption()
			leadingOption := len(options) > 0 && options[0].GetStart().GetTokenIndex() < first.GetTokenIndex()
			if !leadingOption {
				p.NotifyErrorListeners("dedup count requires a following field", first, nil)
			}
		}
	}
	if count := ctx.NUMBER(); count != nil {
		positive := false
		for _, digit := range count.GetText() {
			if digit < '0' || digit > '9' {
				p.NotifyErrorListeners("dedup count must be a positive integer", count.GetSymbol(), nil)
				return
			}
			positive = positive || digit != '0'
		}
		if !positive {
			p.NotifyErrorListeners("dedup count must be greater than zero", count.GetSymbol(), nil)
		}
	}
}

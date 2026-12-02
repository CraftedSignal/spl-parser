package spl

import "strings"

// Validate the count in native parsing as well as extraction, so classifiers
// cannot label an unsupported count form as a complete sort stage.
func validateSortCount(p *SPLParser, ctx ISortCommandContext) {
	// An initial unquoted number denotes the count. If prediction instead
	// used it as a field, the mandatory sort field after that count is absent.
	if first := ctx.SortField(0); ctx.NUMBER() == nil && first != nil && first.GetStart().GetTokenType() == SPLParserNUMBER {
		p.NotifyErrorListeners("sort count requires a following field", first.GetStart(), nil)
	}
	if name := ctx.IDENTIFIER(); name != nil && !strings.EqualFold(name.GetText(), "limit") {
		p.NotifyErrorListeners("sort count label must be limit", name.GetSymbol(), nil)
	}
	if count := ctx.NUMBER(); count != nil {
		for _, digit := range count.GetText() {
			if digit < '0' || digit > '9' {
				p.NotifyErrorListeners("sort count must be a nonnegative integer", count.GetSymbol(), nil)
				return
			}
		}
	}
}

package spl

import (
	"strconv"
	"strings"

	"github.com/antlr4-go/antlr/v4"
)

// validateStatsAliasReuse rejects only repeated authored stats calculations
// assigned distinct explicit aliases. It deliberately does not equate shorthand,
// function synonyms, quote spellings, or different expression token streams.
// The native result is cached on the context for every extraction consumer.
func validateStatsAliasReuse(p *SPLParser, ctx IStatsCommandContext) bool {
	var budget *parseBudget
	stream := p.GetTokenStream()
	if bounded, ok := stream.(*budgetTokenStream); ok {
		budget = bounded.budget
	}
	budget.step()
	aliases := make(map[string]string)
	for _, function := range ctx.AllStatsFunction() {
		budget.step()
		fn, ok := function.(*StatsFunctionContext)
		if !ok || fn.IDENTIFIER() == nil || fn.AS() == nil || fn.GetStart() == nil || fn.GetStop() == nil {
			continue
		}
		if fn.FieldName() == nil && fn.QUOTED_STRING() == nil {
			continue // AS without an actual alias node is recovery, not an alias.
		}
		from, through := fn.GetStart().GetTokenIndex(), fn.GetStop().GetTokenIndex()
		aliasAt := fn.AS().GetSymbol().GetTokenIndex()
		if from < 0 || through < from || aliasAt <= from || aliasAt >= through {
			continue // Recovered/synthetic tokens cannot establish this shape.
		}
		var calculation strings.Builder
		for i := from; i <= through; i++ {
			budget.step()
			token := stream.Get(i)
			// Reserve the complete authored token before materializing its text,
			// including alias tokens consumed by statsFunctionAuthoredAlias below.
			for j := token.GetStart(); j <= token.GetStop(); j++ {
				budget.step()
			}
			if i >= aliasAt || token.GetChannel() != antlr.TokenDefaultChannel {
				continue
			}
			text := token.GetText()
			if i == from {
				text = strings.ToLower(text)
			}
			// Lengths and token types preserve boundaries even when removing
			// whitespace would otherwise concatenate different expressions.
			calculation.WriteString(strconv.Itoa(token.GetTokenType()))
			calculation.WriteByte(':')
			calculation.WriteString(strconv.Itoa(len(text)))
			calculation.WriteByte(':')
			calculation.WriteString(text)
		}
		alias := statsFunctionAuthoredAlias(fn, nil) // Entire token range charged above.
		key := calculation.String()
		if previous, exists := aliases[key]; exists && previous != alias {
			p.NotifyErrorListeners("stats calculation cannot have multiple distinct aliases", fn.AS().GetSymbol(), nil)
			return true
		}
		budget.step()
		aliases[key] = alias
	}
	return false
}

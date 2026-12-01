package spl

import (
	"strings"

	"github.com/antlr4-go/antlr/v4"
)

func spathParent(p *SPLParser) *SpathCommandContext {
	for ctx := p.GetParserRuleContext(); ctx != nil; {
		if bounded, ok := p.GetTokenStream().(*budgetTokenStream); ok {
			bounded.budget.step()
		}
		if stage, ok := ctx.(*SpathCommandContext); ok {
			return stage
		}
		parent, ok := ctx.GetParent().(antlr.ParserRuleContext)
		if !ok {
			return nil
		}
		ctx = parent
	}
	return nil
}

// SPL1 presents path= and the unlabeled path as alternatives.
func spathMayUsePositional(p *SPLParser) bool {
	stage := spathParent(p)
	if stage == nil {
		return false
	}
	for i := 0; i < stage.GetChildCount(); i++ {
		if bounded, ok := p.GetTokenStream().(*budgetTokenStream); ok {
			bounded.budget.step()
		}
		option, ok := stage.GetChild(i).(ISpathOptionContext)
		if !ok {
			continue
		}
		if option.IDENTIFIER() != nil && strings.EqualFold(option.IDENTIFIER().GetText(), "path") {
			return false
		}
	}
	return true
}

func spathMayUseNamedOption(p *SPLParser) bool {
	if !strings.EqualFold(p.GetTokenStream().LT(1).GetText(), "path") {
		return true
	}
	stage := spathParent(p)
	if stage == nil {
		return true
	}
	for i := 0; i < stage.GetChildCount(); i++ {
		if bounded, ok := p.GetTokenStream().(*budgetTokenStream); ok {
			bounded.budget.step()
		}
		if _, ok := stage.GetChild(i).(ISpathPathContext); ok {
			return false
		}
	}
	return true
}

// A path is one contiguous argument; skipped whitespace must not join tokens.
func validateSpathPath(p *SPLParser, ctx ISpathPathContext) {
	stream := p.GetTokenStream()
	first, last := ctx.GetStart(), stream.LT(-1)
	if first == nil || last == nil {
		return
	}
	previous := first
	for i := first.GetTokenIndex() + 1; i <= last.GetTokenIndex(); i++ {
		if bounded, ok := stream.(*budgetTokenStream); ok {
			bounded.budget.step()
		}
		next := stream.Get(i)
		if previous.GetTokenType() == SPLParserLBRACE && next.GetTokenType() == SPLParserNUMBER && strings.Contains(next.GetText(), ".") {
			p.NotifyErrorListeners("spath array index must be an integer", next, nil)
			return
		}
		if previous.GetStop()+1 != next.GetStart() {
			p.NotifyErrorListeners("spath path must be a single contiguous argument", next, nil)
			return
		}
		previous = next
	}
}

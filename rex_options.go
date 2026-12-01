package spl

import (
	"strings"

	"github.com/antlr4-go/antlr/v4"
)

// Validate rex arguments before deriving any named capture or offset fields.
// A regexp is kept opaque: SPL accepts PCRE, not Go's regexp syntax.
func (e *conditionExtractor) validateRex(ctx *RexCommandContext) bool {
	fail := func() bool {
		e.invalidRex = true
		e.errors = append(e.errors, "invalid or unsupported rex expression or option")
		return false
	}
	// Error recovery can retain the pattern while leaving malformed option
	// tokens as error nodes on this command. Do not derive captures from it.
	for _, child := range ctx.GetChildren() {
		e.budget.step()
		if _, ok := child.(antlr.ErrorNode); ok {
			return fail()
		}
	}
	if ctx.QUOTED_STRING() == nil {
		return fail()
	}
	// A malformed suffix can be left outside the rex parse node by recovery.
	// Only the next pipeline separator or enclosing query boundary may follow
	// a completed rex command. This does not inspect later pipeline stages.
	if ctx.GetStop() == nil || ctx.GetStop().GetTokenIndex() < 0 {
		return fail()
	}
	stream := ctx.GetParser().GetTokenStream()
	for i := ctx.GetStop().GetTokenIndex() + 1; ; i++ {
		e.budget.step()
		token := stream.Get(i)
		if token == nil {
			return fail()
		}
		if token.GetChannel() != antlr.TokenDefaultChannel {
			continue
		}
		switch token.GetTokenType() {
		case antlr.TokenEOF, SPLParserPIPE, SPLParserRBRACKET:
		default:
			return fail()
		}
		break
	}
	var seen uint8
	for _, opt := range ctx.AllRexOption() {
		e.budget.step()
		if opt == nil || opt.IDENTIFIER() == nil || opt.GetStart() == nil || opt.GetStop() == nil {
			return fail()
		}
		for i := opt.GetStart().GetStart(); i <= opt.GetStop().GetStop(); i++ {
			e.budget.step()
		}
		name := strings.ToLower(opt.IDENTIFIER().GetText())
		value := rexOptionValue(opt)
		var bit uint8
		valid := false
		switch name {
		case "field":
			bit, valid = 1, value != ""
		case "mode":
			bit, valid = 2, strings.EqualFold(value, "sed")
		case "max_match":
			bit, valid = 4, statsOptionNonnegativeInteger(value)
		case "offset_field":
			bit, valid = 8, value != ""
		}
		if !valid || seen&bit != 0 {
			return fail()
		}
		seen |= bit
	}
	return true
}

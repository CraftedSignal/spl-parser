package spl

import (
	"strings"

	"github.com/antlr4-go/antlr/v4"
)

// Recognize complete, contiguous weekly snap spans only in a span option.
// Token widths are bounded or charged before reading their text.
func isTimechartWeekSnap(p *SPLParser) bool {
	s := p.GetTokenStream()
	option, eq := s.LT(-2), s.LT(-1)
	if eq.GetTokenType() != SPLParserEQ || option.GetStop()-option.GetStart()+1 != 4 || !strings.EqualFold(option.GetText(), "span") {
		return false
	}
	first := 1
	signType := s.LT(first).GetTokenType()
	if sign := s.LT(first); signType == SPLParserPLUS || signType == SPLParserMINUS {
		first++
		if sign.GetStop()+1 != s.LT(first).GetStart() {
			return false
		}
	}
	unit, snap := s.LT(first), s.LT(first+1)
	if signType == SPLParserPLUS && unit.GetTokenType() == SPLParserTIME_SPAN {
		if stream, ok := s.(*budgetTokenStream); ok {
			for n := unit.GetStart(); n <= unit.GetStop(); n++ {
				stream.budget.step()
			}
		}
		text := unit.GetText()
		prefix, suffix, hasSnap := strings.Cut(text, "@")
		validSnap := suffix == "w" || suffix == "week" || len(suffix) == 2 && suffix[0] == 'w' && suffix[1] >= '0' && suffix[1] <= '7'
		if !hasSnap || !validSnap {
			return false
		}
		i := 0
		for i < len(prefix) && prefix[i] >= '0' && prefix[i] <= '9' {
			i++
		}
		validUnit := prefix[i:] == "w" || prefix[i:] == "week" || prefix[i:] == "weeks"
		if i == 0 || !validUnit {
			return false
		}
		return snap.GetTokenType() == antlr.TokenEOF || snap.GetTokenType() == SPLParserPIPE || snap.GetTokenType() == SPLParserRBRACKET || unit.GetStop()+1 < snap.GetStart()
	}
	if unit.GetTokenType() != SPLParserIDENTIFIER || unit.GetStop()-unit.GetStart()+1 > 5 || unit.GetStop()+1 != snap.GetStart() || snap.GetTokenType() != SPLParserTIME_MODIFIER || snap.GetStop()-snap.GetStart()+1 > 5 {
		return false
	}
	switch unit.GetText() {
	case "w", "week", "weeks":
	default:
		return false
	}
	switch snap.GetText() {
	case "@w", "@week":
	default:
		return false
	}
	last := snap
	next := s.LT(first + 2)
	if next.GetTokenType() == SPLParserNUMBER && last.GetStop()+1 == next.GetStart() {
		if snap.GetText() != "@w" || next.GetStop() != next.GetStart() || next.GetText() < "0" || next.GetText() > "7" {
			return false
		}
		last = next
		next = s.LT(first + 3)
	}
	return next.GetTokenType() == antlr.TokenEOF || next.GetTokenType() == SPLParserPIPE || next.GetTokenType() == SPLParserRBRACKET || last.GetStop()+1 < next.GetStart()
}

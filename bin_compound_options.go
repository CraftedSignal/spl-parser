package spl

import (
	"strings"

	"github.com/antlr4-go/antlr/v4"
)

// binOptionName is only called from a bucketOption immediately after '='.
func binOptionName(p *SPLParser, name string) bool {
	s := p.GetTokenStream()
	token := s.LT(-2)
	return s.LT(-1).GetTokenType() == SPLParserEQ && token.GetStop()-token.GetStart()+1 == len(name) && strings.EqualFold(token.GetText(), name)
}

// isBinLogSpan recognizes only a contiguous complete numeric log-span. It
// keeps logarithmic syntax local to the span option rather than the lexer.
func isBinLogSpan(p *SPLParser, count int) bool {
	if !binOptionName(p, "span") {
		return false
	}
	s := p.GetTokenStream()
	var b strings.Builder
	var previous antlr.Token
	for i := 1; i <= count; i++ {
		token := s.LT(i)
		if token.GetTokenType() == antlr.TokenEOF || previous != nil && previous.GetStop()+1 != token.GetStart() {
			return false
		}
		text := token.GetText()
		for range text {
			if stream, ok := s.(*budgetTokenStream); ok {
				stream.budget.step()
			}
		}
		b.WriteString(text)
		previous = token
	}
	next := s.LT(count + 1)
	if next.GetTokenType() != antlr.TokenEOF && previous.GetStop()+1 == next.GetStart() && next.GetTokenType() != SPLParserPIPE && next.GetTokenType() != SPLParserRBRACKET {
		return false
	}
	raw := b.String()
	if strings.Count(raw, "log") != 1 {
		return false
	}
	coeff, base, _ := strings.Cut(raw, "log")
	if coeff != "" && (!binDecimal(coeff) || binCompareDecimal(coeff, "1") < 0) {
		return false
	}
	if base != "" && (!binDecimal(base) || binCompareDecimal(base, "1") <= 0) {
		return false
	}
	return coeff == "" || base == "" || binCompareDecimal(coeff, base) < 0
}

func binDecimal(s string) bool {
	if s == "" {
		return false
	}
	dot := false
	digits := 0
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] >= '0' && s[i] <= '9':
			digits++
		case s[i] == '.' && !dot:
			dot = true
		default:
			return false
		}
	}
	return digits > 0 && s[len(s)-1] != '.'
}

// Compare nonnegative decimal strings without float rounding or big-number
// allocations. Work for the source digits was charged by the caller.
func binCompareDecimal(a, b string) int {
	ai, af, _ := strings.Cut(a, ".")
	bi, bf, _ := strings.Cut(b, ".")
	ai = strings.TrimLeft(ai, "0")
	bi = strings.TrimLeft(bi, "0")
	if len(ai) != len(bi) {
		if len(ai) < len(bi) {
			return -1
		}
		return 1
	}
	if ai != bi {
		if ai < bi {
			return -1
		}
		return 1
	}
	for i := 0; i < len(af) || i < len(bf); i++ {
		ac, bc := byte('0'), byte('0')
		if i < len(af) {
			ac = af[i]
		}
		if i < len(bf) {
			bc = bf[i]
		}
		if ac < bc {
			return -1
		}
		if ac > bc {
			return 1
		}
	}
	return 0
}

func isBinAlignment(p *SPLParser) bool {
	if !binOptionName(p, "aligntime") {
		return false
	}
	t := p.GetTokenStream().LT(1)
	if t.GetTokenType() != SPLParserTIME_MODIFIER || t.GetStop()-t.GetStart()+1 > 9 {
		return false
	}
	switch strings.ToLower(t.GetText()) {
	case "@s", "@sec", "@secs", "@second", "@seconds", "@m", "@min", "@mins", "@minute", "@minutes", "@h", "@hr", "@hrs", "@hour", "@hours", "@d", "@day", "@days", "@w", "@week", "@weeks", "@mon", "@month", "@months", "@q", "@qtr", "@qtrs", "@quarter", "@quarters", "@y", "@yr", "@yrs", "@year", "@years":
		return true
	}
	return false
}

func isBinAlignOffset(p *SPLParser) bool {
	s := p.GetTokenStream()
	prev, next := s.LT(-1), s.LT(1)
	if prev.GetStop()+1 != next.GetStart() {
		return false
	}
	if next.GetTokenType() == SPLParserPLUS {
		tail := s.LT(2)
		return tail.GetTokenType() == SPLParserTIME_SPAN && next.GetStop()+1 == tail.GetStart() && s.GetTokenSource().GetInputStream().GetText(tail.GetStart(), tail.GetStart()) != "-"
	}
	return next.GetTokenType() == SPLParserTIME_SPAN && s.GetTokenSource().GetInputStream().GetText(next.GetStart(), next.GetStart()) == "-"
}

// A partial numeric span cannot silently turn its attached suffix into a field.
func validateBinOptionBoundary(p *SPLParser, ctx IBucketOptionContext) {
	name := ctx.IDENTIFIER(0)
	if name == nil {
		return
	}
	token := name.GetSymbol()
	if token.GetStop()-token.GetStart()+1 == len("span") && strings.EqualFold(name.GetText(), "span") && ctx.TIME_SPAN() != nil {
		validateSubsecondSpan(p, ctx.TIME_SPAN().GetSymbol())
	}
	s := p.GetTokenStream()
	last, next := s.LT(-1), s.LT(1)
	if last.GetStop()+1 != next.GetStart() {
		return
	}
	width := token.GetStop() - token.GetStart() + 1
	if width == len("span") && strings.EqualFold(name.GetText(), "span") && ((last.GetTokenType() == SPLParserNUMBER && (next.GetTokenType() == SPLParserIDENTIFIER || next.GetTokenType() == SPLParserDIGIT_WORD)) || (last.GetTokenType() == SPLParserIDENTIFIER && next.GetTokenType() == SPLParserNUMBER)) {
		p.NotifyErrorListeners("invalid contiguous bin span", next, nil)
	}
	if width == len("aligntime") && strings.EqualFold(name.GetText(), "aligntime") && ctx.BucketAlignment() != nil && next.GetTokenType() != SPLParserPIPE && next.GetTokenType() != SPLParserRBRACKET && next.GetTokenType() != antlr.TokenEOF {
		p.NotifyErrorListeners("invalid contiguous bin alignment", next, nil)
	}
}

package spl

import "strings"

func chartWord(p *SPLParser, names ...string) bool {
	if bounded, ok := p.GetTokenStream().(*budgetTokenStream); ok {
		bounded.budget.step()
	}
	t := p.GetTokenStream().LT(1)
	for _, name := range names {
		if t.GetStop()-t.GetStart()+1 == len(name) && strings.EqualFold(t.GetText(), name) {
			return true
		}
	}
	return false
}

func chartValidOption(p *SPLParser, ctx IChartOptionContext) {
	if bounded, ok := p.GetTokenStream().(*budgetTokenStream); ok {
		for i := ctx.GetStart().GetStart(); i <= p.GetTokenStream().LT(-1).GetStop(); i++ {
			bounded.budget.step()
		}
	}
	name := strings.ToLower(ctx.GetStart().GetText())
	raw := strings.TrimPrefix(ctx.GetText(), ctx.GetStart().GetText()+"=")
	valid := true
	switch name {
	case "cont":
		raw = strings.ToLower(raw)
		valid = raw == "true" || raw == "false" || raw == "t" || raw == "f" || raw == "1" || raw == "0"
	case "limit":
		raw = strings.ToLower(raw)
		if strings.HasPrefix(raw, "top") {
			raw = raw[3:]
		} else if strings.HasPrefix(raw, "bottom") {
			raw = raw[6:]
		}
		valid = raw != ""
		for _, c := range raw {
			valid = valid && c >= '0' && c <= '9'
		}
	}
	if !valid {
		p.NotifyErrorListeners("invalid chart option", ctx.GetStart(), nil)
	}
}

func chartInteger(p *SPLParser) bool {
	t := p.GetTokenStream().LT(1)
	if bounded, ok := p.GetTokenStream().(*budgetTokenStream); ok {
		for i := t.GetStart(); i <= t.GetStop(); i++ {
			bounded.budget.step()
		}
	}
	raw := t.GetText()
	if raw == "" {
		return false
	}
	for _, c := range raw {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func chartValidBin(p *SPLParser, ctx IBucketOptionContext) {
	if bounded, ok := p.GetTokenStream().(*budgetTokenStream); ok {
		for i := ctx.GetStart().GetStart(); i <= ctx.GetStop().GetStop(); i++ {
			bounded.budget.step()
		}
	}
	name := strings.ToLower(ctx.GetStart().GetText())
	raw := strings.ToLower(ctx.GetText())
	_, raw, _ = strings.Cut(raw, "=")
	valid := true
	if name == "span" {
		coeff, base, log := strings.Cut(raw, "log")
		validLog := log && (coeff == "" || binDecimal(coeff) && binCompareDecimal(coeff, "1") >= 0) && (base == "" || binDecimal(base) && binCompareDecimal(base, "1") > 0) && (coeff == "" || base == "" || binCompareDecimal(coeff, base) < 0)
		valid = validLog || ctx.NUMBER() != nil || ctx.TIME_SPAN() != nil
	}
	if name == "aligntime" {
		valid = ctx.BucketAlignment() != nil || ctx.NUMBER() != nil || ctx.TIME_SPAN() != nil || raw == "earliest" || raw == "latest"
	}
	if !valid {
		p.NotifyErrorListeners("invalid chart bin option", ctx.GetStart(), nil)
	}
}

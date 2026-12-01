package spl

import "github.com/antlr4-go/antlr/v4"

// Keep digit-leading wildcard patterns local to a search IN list. Eval's
// argument lists must retain multiplication, including 4*2 and *-like errors.
func searchListNumericWildcard(p *SPLParser) bool {
	stream := p.GetTokenStream()
	inList := false
	for ctx := p.GetParserRuleContext(); ctx != nil; {
		if bounded, ok := stream.(*budgetTokenStream); ok {
			bounded.budget.step()
		}
		switch ctx.GetRuleIndex() {
		case SPLParserRULE_valueList:
			inList = true
		case SPLParserRULE_whereCommand, SPLParserRULE_evalCommand, SPLParserRULE_subsearch:
			return false
		case SPLParserRULE_searchCommand:
			if !inList {
				return false
			}
			return contiguousNumericWildcard(stream)
		}
		parent, ok := ctx.GetParent().(antlr.ParserRuleContext)
		if !ok {
			return false
		}
		ctx = parent
	}
	return false
}

func contiguousNumericWildcard(stream antlr.TokenStream) bool {
	first, second := stream.LT(1), stream.LT(2)
	if first.GetStop()+1 != second.GetStart() {
		return false
	}
	end := 2
	if first.GetTokenType() == SPLParserWILDCARD && stream.LA(3) == SPLParserWILDCARD {
		if second.GetStop()+1 != stream.LT(3).GetStart() {
			return false
		}
		end = 3
	}
	switch stream.LA(end + 1) {
	case SPLParserCOMMA, SPLParserRPAREN:
		return true
	}
	return false
}

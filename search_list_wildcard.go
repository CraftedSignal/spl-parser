package spl

import "github.com/antlr4-go/antlr/v4"

// searchListPattern is deliberately limited to valueList nodes owned by a
// search command. Eval/where IN lists use argumentList and keep arithmetic.
func searchListPattern(p *SPLParser) bool {
	stream := p.GetTokenStream()
	inList := false
	for ctx := p.GetParserRuleContext(); ctx != nil; {
		chargeSearchListLookahead(stream)
		switch ctx.GetRuleIndex() {
		case SPLParserRULE_valueList:
			inList = true
		case SPLParserRULE_searchListPattern, SPLParserRULE_searchListPatternPart:
			return false
		case SPLParserRULE_whereCommand, SPLParserRULE_evalCommand, SPLParserRULE_transactionCommand, SPLParserRULE_subsearch:
			return false
		case SPLParserRULE_searchCommand:
			if !inList {
				return false
			}
			return cachedSearchListPattern(stream)
		}
		parent, ok := ctx.GetParent().(antlr.ParserRuleContext)
		if !ok {
			return false
		}
		ctx = parent
	}
	return false
}

func cachedSearchListPattern(stream antlr.TokenStream) bool {
	bounded, ok := stream.(*budgetTokenStream)
	if !ok {
		return contiguousSearchListPattern(stream)
	}
	start := stream.LT(1)
	if result, cached := bounded.searchListPatterns[start]; cached {
		return result
	}
	result := contiguousSearchListPattern(stream)
	if bounded.searchListPatterns == nil {
		bounded.searchListPatterns = make(map[antlr.Token]bool)
	}
	bounded.searchListPatterns[start] = result
	return result
}

// Search IN list patterns are opaque values only when their punctuation is
// contiguous and they end at a comma or closing parenthesis. This avoids
// turning spaced arithmetic, comments, boolean operators, or pipes into one
// value. A leading minus is accepted only for a contiguous numeric literal.
func contiguousSearchListPattern(stream antlr.TokenStream) bool {
	containsWildcard := false
	negativeNumber := false
	firstType := stream.LA(1)
	previous := antlr.Token(nil)
	for i := 1; ; i++ {
		chargeSearchListLookahead(stream)
		token := stream.LT(i)
		if token.GetTokenType() == antlr.TokenEOF {
			return false
		}
		if token.GetTokenType() == SPLParserCOMMA || token.GetTokenType() == SPLParserRPAREN {
			if previous == nil {
				return false
			}
			return (containsWildcard && firstType != SPLParserMINUS) || (negativeNumber && i == 3)
		}
		if !isSearchListPatternPart(token.GetTokenType()) {
			return false
		}
		if previous != nil && previous.GetStop()+1 != token.GetStart() {
			return false
		}
		if i == 1 && token.GetTokenType() == SPLParserMINUS {
			negativeNumber = true
		} else if i == 2 && negativeNumber && token.GetTokenType() != SPLParserNUMBER {
			negativeNumber = false
		}
		containsWildcard = containsWildcard || token.GetTokenType() == SPLParserWILDCARD
		previous = token
	}
}

func isSearchListPatternPartAdjacent(p *SPLParser) bool {
	stream := p.GetTokenStream()
	chargeSearchListLookahead(stream)
	previous, next := stream.LT(-1), stream.LT(1)
	return isSearchListPatternPart(next.GetTokenType()) && previous.GetStop()+1 == next.GetStart()
}

func isSearchListPatternPart(tokenType int) bool {
	switch tokenType {
	case SPLParserIDENTIFIER, SPLParserNUMBER, SPLParserDOTTED_NUMBER, SPLParserDIGIT_WORD, SPLParserTIME_SPAN,
		SPLParserWILDCARD, SPLParserMINUS, SPLParserDOT, SPLParserSLASH, SPLParserCOLON,
		SPLParserDOLLAR, SPLParserTIME_MODIFIER, SPLParserREST_PATH,
		SPLParserSEARCH, SPLParserWHERE, SPLParserEVAL, SPLParserSTATS, SPLParserTABLE, SPLParserFIELDS,
		SPLParserRENAME, SPLParserREX, SPLParserDEDUP, SPLParserSORT, SPLParserHEAD, SPLParserTAIL,
		SPLParserTOP, SPLParserRARE, SPLParserLOOKUP, SPLParserJOIN, SPLParserAPPEND, SPLParserTRANSACTION,
		SPLParserSPATH, SPLParserEVENTSTATS, SPLParserSTREAMSTATS, SPLParserTIMECHART, SPLParserCHART,
		SPLParserFILLNULL, SPLParserMAKEMV, SPLParserMVEXPAND, SPLParserFORMAT, SPLParserCONVERT,
		SPLParserBUCKET, SPLParserBIN, SPLParserREST, SPLParserTSTATS, SPLParserMSTATS,
		SPLParserINPUTLOOKUP, SPLParserFIELDFORMAT, SPLParserACCUM, SPLParserAUTOREGRESS,
		SPLParserLIKE, SPLParserMATCH, SPLParserCIDRMATCH, SPLParserISNOTNULL, SPLParserISNULL:
		return true
	default:
		return false
	}
}

func chargeSearchListLookahead(stream antlr.TokenStream) {
	if bounded, ok := stream.(*budgetTokenStream); ok {
		bounded.budget.step()
	}
}

// Keep the generated grammar's historical predicate method as a wrapper.
func searchListNumericWildcard(p *SPLParser) bool {
	return searchListPattern(p)
}

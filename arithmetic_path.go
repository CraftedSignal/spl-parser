package spl

import (
	"strings"

	"github.com/antlr4-go/antlr/v4"
)

// Preserve REST/search lexer behavior while interpreting a legacy path token
// after an eval operand. Each token is validated once per bounded parse. The
// validation is a linear lexer pass and a two-state arithmetic recognizer;
// adding spaces around slashes prevents another REST_PATH token from forming.
func validArithmeticPathSuffix(stream antlr.TokenStream) bool {
	token := stream.LT(1)
	if token == nil || token.GetTokenType() != SPLParserREST_PATH {
		return false
	}
	var budget *parseBudget
	if bounded, ok := stream.(*budgetTokenStream); ok {
		budget = bounded.budget
	}
	budget.step()
	if budget != nil {
		if valid, ok := budget.arithmeticPaths[token]; ok {
			return valid
		}
	}
	valid := validateArithmeticPathText(token.GetText(), budget, stream.LT(2).GetTokenType() == SPLParserLPAREN, stream.LT(3).GetTokenType() == SPLParserRPAREN)
	if budget != nil {
		if budget.arithmeticPaths == nil {
			budget.arithmeticPaths = make(map[antlr.Token]bool)
		}
		budget.arithmeticPaths[token] = valid
	}
	return valid
}

func validateArithmeticPathText(raw string, budget *parseBudget, call, emptyCall bool) bool {
	if len(raw) == 0 || raw[0] != '/' {
		return false
	}
	for range raw {
		budget.step()
	}
	var expanded strings.Builder
	expanded.Grow(len(raw) * 3)
	for _, c := range raw {
		if c == '/' {
			expanded.WriteString(" / ")
		} else {
			expanded.WriteRune(c)
		}
	}
	var input antlr.CharStream = antlr.NewInputStream(expanded.String())
	if budget != nil {
		input = &budgetCharStream{CharStream: input, budget: budget}
	}
	lexer := NewSPLLexer(input)
	listener := &errorListener{}
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(listener)
	var source antlr.Lexer = lexer
	if budget != nil {
		source = &budgetLexer{Lexer: lexer, budget: budget, charge: false}
	}
	wantOperand := false // The outer arithmetic expression supplies the first operand.
	first := true
	lastAtom := antlr.TokenInvalidType
	for token := source.NextToken(); token.GetTokenType() != antlr.TokenEOF; token = source.NextToken() {
		budget.step()
		kind := token.GetTokenType()
		if first && kind != SPLLexerSLASH {
			return false
		}
		first = false
		if wantOperand {
			if kind == SPLLexerMINUS {
				continue
			}
			if !arithmeticPathAtom(kind) {
				return false
			}
			wantOperand = false
			lastAtom = kind
		} else {
			switch kind {
			case SPLLexerSLASH, SPLLexerWILDCARD, SPLLexerPERCENT, SPLLexerMINUS:
				wantOperand = true
			default:
				return false
			}
		}
	}
	return !first && !wantOperand && len(listener.errors) == 0 && (!call || arithmeticPathFunction(lastAtom, emptyCall))
}

// Match the unquoted atoms in evalArithmeticPrimary, including contextual
// command-name fields, but excluding Boolean operators and search patterns.
func arithmeticPathAtom(kind int) bool {
	switch kind {
	case SPLLexerIDENTIFIER, SPLLexerNUMBER, SPLLexerFROM,
		SPLLexerSEARCH, SPLLexerWHERE, SPLLexerEVAL, SPLLexerSTATS, SPLLexerTABLE, SPLLexerFIELDS, SPLLexerRENAME, SPLLexerREX, SPLLexerDEDUP, SPLLexerSORT,
		SPLLexerHEAD, SPLLexerTAIL, SPLLexerTOP, SPLLexerRARE, SPLLexerLOOKUP, SPLLexerJOIN, SPLLexerAPPEND, SPLLexerTRANSACTION, SPLLexerSPATH,
		SPLLexerEVENTSTATS, SPLLexerSTREAMSTATS, SPLLexerTIMECHART, SPLLexerCHART, SPLLexerFILLNULL, SPLLexerMAKEMV, SPLLexerMVEXPAND,
		SPLLexerFORMAT, SPLLexerCONVERT, SPLLexerBUCKET, SPLLexerBIN, SPLLexerREST, SPLLexerTSTATS, SPLLexerMSTATS, SPLLexerINPUTLOOKUP, SPLLexerFIELDFORMAT,
		SPLLexerLIKE, SPLLexerMATCH, SPLLexerCIDRMATCH, SPLLexerISNOTNULL, SPLLexerISNULL:
		return true
	}
	return false
}

func arithmeticPathFunction(kind int, empty bool) bool {
	if empty {
		return kind == SPLLexerIDENTIFIER || kind == SPLLexerEVAL
	}
	switch kind {
	case SPLLexerIDENTIFIER, SPLLexerEVAL, SPLLexerMATCH, SPLLexerLIKE, SPLLexerCIDRMATCH, SPLLexerISNOTNULL, SPLLexerISNULL:
		return true
	}
	return false
}

// Newly interpreted division paths and infix LIKE/IN need this certification.
// Legacy SPL permits implicit conjunctions in several contexts; do not change
// unrelated expression trees.
// Each query checks its own expressions, leaving nested queries to their action.
func validateArithmeticExpressionBoundaries(parser *SPLParser, root IQueryContext) {
	var budget *parseBudget
	if bounded, ok := parser.GetTokenStream().(*budgetTokenStream); ok {
		budget = bounded.budget
	}
	contains := make(map[antlr.Tree]bool)
	var mark func(antlr.Tree) bool
	mark = func(node antlr.Tree) bool {
		budget.step()
		if query, ok := node.(IQueryContext); ok && query != root {
			return false
		}
		_, found := node.(IArithmeticPathSuffixContext)
		if comparison, ok := node.(IComparisonExpressionContext); ok && (comparison.LIKE() != nil || comparison.IN() != nil) {
			found = true
		}
		for _, child := range node.GetChildren() {
			found = mark(child) || found
		}
		contains[node] = found
		return found
	}
	if !mark(root) {
		return
	}
	var check func(antlr.Tree, bool) bool
	check = func(node antlr.Tree, active bool) bool {
		budget.step()
		if query, ok := node.(IQueryContext); ok && query != root {
			return false
		}
		if _, ok := node.(IExpressionContext); ok && contains[node] {
			active = true
		}
		if _, ok := node.(IAndExpressionContext); ok && active {
			var previous INotExpressionContext
			explicit := false
			for _, child := range node.GetChildren() {
				if terminal, ok := child.(antlr.TerminalNode); ok && terminal.GetSymbol().GetTokenType() == SPLParserAND {
					explicit = true
				}
				if term, ok := child.(INotExpressionContext); ok {
					if previous != nil && !explicit && previous.GetStop() != nil && term.GetStart() != nil && previous.GetStop().GetStop()+1 == term.GetStart().GetStart() {
						parser.NotifyErrorListeners("missing separator between operands in eval expression", term.GetStart(), nil)
						return true
					}
					previous, explicit = term, false
				}
			}
		}
		for _, child := range node.GetChildren() {
			if check(child, active) {
				return true
			}
		}
		return false
	}
	check(root, false)
}

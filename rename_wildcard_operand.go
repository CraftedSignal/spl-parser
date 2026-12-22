package spl

import "github.com/antlr4-go/antlr/v4"

const renameWildcardOperandDiagnostic = "rename wildcard operand requires contiguous ASCII words with optional internal hyphens"

// Only the new rename-local arm needs this authentication. Existing fieldName
// and quoted alternatives retain their own ownership and decoding behavior.
func validateRenameWildcardOperand(p *SPLParser, node antlr.Tree, budget *parseBudget) bool {
	pattern, ok := node.(IRenameWildcardOperandContext)
	if !ok {
		return true
	}
	stream := p.GetTokenStream()
	first, last := pattern.GetStart(), pattern.GetStop()
	previous := first
	backslashes := 0
	for index := first.GetTokenIndex() + 1; index <= last.GetTokenIndex(); index++ {
		budget.step()
		next := stream.Get(index)
		if previous.GetStop()+1 != next.GetStart() {
			nativeCommandError(p, renameWildcardOperandDiagnostic, next)
			return false
		}
		if next.GetTokenType() == SPLParserBACKSLASH {
			backslashes++
		} else if backslashes > 0 {
			if backslashes%2 != 0 {
				nativeCommandError(p, renameWildcardOperandDiagnostic, next)
				return false
			}
			backslashes = 0
		}
		previous = next
	}
	if backslashes%2 != 0 {
		nativeCommandError(p, renameWildcardOperandDiagnostic, last)
		return false
	}
	for _, segment := range pattern.AllFieldNameBase() {
		budget.step()
		text := segment.GetText()
		wordStart := true
		for index := 0; index < len(text); index++ {
			budget.step()
			c := text[index]
			if c == '-' && !wordStart && index+1 < len(text) {
				wordStart = true
				continue
			}
			if c == '_' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || !wordStart && c >= '0' && c <= '9' {
				wordStart = false
				continue
			}
			nativeCommandError(p, renameWildcardOperandDiagnostic, segment.GetStart())
			return false
		}
	}
	return true
}

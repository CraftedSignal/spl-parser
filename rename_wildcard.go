package spl

import (
	"strings"

	"github.com/antlr4-go/antlr/v4"
)

// validateRenameWildcardCounts enforces only the authored asterisk-count rule
// over an authenticated decoded pair. Expansion and lineage remain separate.
func validateRenameWildcardCounts(p *SPLParser, oldName, newName string, budget *parseBudget, as antlr.Token) bool {
	// The decoder charges materialization; charge the additional count scans.
	for range len(oldName) + len(newName) {
		budget.step()
	}
	if strings.Count(oldName, "*") != strings.Count(newName, "*") {
		nativeCommandError(p, "rename wildcard count mismatch", as)
		return false
	}
	return true
}

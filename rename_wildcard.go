package spl

import "strings"

// validateRenameWildcardCounts enforces only the authored asterisk-count rule.
// Wildcard expansion and field lineage remain separate, conservative concerns.
func validateRenameWildcardCounts(p *SPLParser, ctx IRenameCommandContext) {
	var budget *parseBudget
	if stream, ok := p.GetTokenStream().(*budgetTokenStream); ok {
		budget = stream.budget
	}
	for _, spec := range ctx.AllRenameSpec() {
		budget.step()
		if spec.GetChildCount() != 3 || spec.AS() == nil || fromCommandHasErrorNode(spec, budget) {
			continue // Recovered operands cannot establish an authored mismatch.
		}
		as := spec.AS().GetSymbol()
		if spec.GetStart() == nil || spec.GetStop() == nil || as.GetTokenIndex() < 0 ||
			spec.GetStart().GetTokenIndex() < 0 || spec.GetStart().GetTokenIndex() >= as.GetTokenIndex() ||
			spec.GetStop().GetTokenIndex() <= as.GetTokenIndex() {
			continue
		}
		oldName, newName := renameSpecNames(spec, budget)
		// The decoder charges materialization; charge the additional count scans.
		for range len(oldName) + len(newName) {
			budget.step()
		}
		if strings.Count(oldName, "*") != strings.Count(newName, "*") {
			nativeCommandError(p, "rename wildcard count mismatch", as)
			return // One native diagnostic, at the first authenticated mismatch.
		}
	}
}

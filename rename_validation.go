package spl

// validateRenameCommand owns one authenticated traversal of authored rename
// pairs. Each policy consumes the same decoded names; no runtime expansion or
// selector normalization is performed here.
func validateRenameCommand(p *SPLParser, ctx IRenameCommandContext) {
	var budget *parseBudget
	if stream, ok := p.GetTokenStream().(*budgetTokenStream); ok {
		budget = stream.budget
	}
	destinations := make(map[string]string)
	for _, spec := range ctx.AllRenameSpec() {
		budget.step()
		if spec.GetChildCount() != 3 || spec.AS() == nil || fromCommandHasErrorNode(spec, budget) {
			continue // Recovered operands cannot establish an authored violation.
		}
		as := spec.AS().GetSymbol()
		if spec.GetStart() == nil || spec.GetStop() == nil || as.GetTokenIndex() < 0 ||
			spec.GetStart().GetTokenIndex() < 0 || spec.GetStart().GetTokenIndex() >= as.GetTokenIndex() ||
			spec.GetStop().GetTokenIndex() <= as.GetTokenIndex() {
			continue
		}
		if !validateRenameWildcardOperand(p, spec.GetChild(0), budget) || !validateRenameWildcardOperand(p, spec.GetChild(2), budget) {
			return // Operand authentication precedes count and concrete-name policy.
		}
		oldName, newName := renameSpecNames(spec, budget)
		if !validateRenameWildcardCounts(p, oldName, newName, budget, as) {
			return
		}
		// Bound all three unresolved-selector scans, separately from decoding.
		for range 3 * (len(oldName) + len(newName)) {
			budget.step()
		}
		if unresolvedSPLFieldName(oldName) || unresolvedSPLFieldName(newName) {
			continue
		}
		// Bound source lookup/insertion hashing and destination comparison work.
		for range 2*len(oldName) + len(newName) {
			budget.step()
		}
		if first, exists := destinations[oldName]; exists {
			if first != newName {
				nativeCommandError(p, "rename source has multiple distinct destinations", as)
				return // The first authenticated violation owns the diagnostic.
			}
		} else {
			destinations[oldName] = newName
		}
	}
}

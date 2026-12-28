package spl

import "strings"

// Validate command-specific options without reserving their names as lexer
// keywords: they must remain valid field and aggregate-alias names elsewhere.
func (e *conditionExtractor) validateStatsOptions(command string, options []IStreamstatsOptionContext, functions []IStatsFunctionContext, byToken int) {
	if len(options) == 0 {
		return
	}
	if len(functions) == 0 || functions[0].GetStart() == nil {
		e.errors = append(e.errors, "invalid stats option placement")
		e.invalidStatsOption = true
		return
	}
	firstFunction := functions[0].GetStart().GetTokenIndex()
	var seen uint8
	for _, option := range options {
		e.budget.step()
		if option == nil || option.IDENTIFIER() == nil || option.GetStart() == nil || option.GetStop() == nil {
			e.errors = append(e.errors, "invalid stats option")
			e.invalidStatsOption = true
			return
		}
		// Charge the authored range before materializing option text.
		for i := option.GetStart().GetStart(); i <= option.GetStop().GetStop(); i++ {
			e.budget.step()
		}
		name := strings.ToLower(option.IDENTIFIER().GetText())
		value := ""
		switch {
		case option.QUOTED_STRING() != nil:
			value = decodeSPLQuotedOperand(trimMatchingQuotes(option.QUOTED_STRING().GetText()))
		case option.FieldName() != nil:
			value = option.FieldName().GetText()
		case option.NUMBER() != nil:
			value = option.NUMBER().GetText()
		case option.TIME_SPAN() != nil:
			value = option.TIME_SPAN().GetText()
		}
		prefix := option.GetStart().GetTokenIndex() < firstFunction
		suffix := byToken >= 0 && option.GetStart().GetTokenIndex() > byToken
		valid := false
		var optionBit uint8
		switch name {
		case "allnum":
			optionBit = 1
			if prefix {
				valid = statsOptionBool(value)
				if !valid {
					appendStatisticalOptionDiagnostic(e, command, name, value, option)
				}
			}
		case "partitions":
			optionBit = 2
			valid = command == "stats" && prefix && statsOptionNonnegativeInteger(value)
		case "delim":
			optionBit = 4
			valid = command == "stats" && prefix
		case "dedup_splitvals":
			optionBit = 8
			if command == "stats" && suffix {
				valid = statsOptionBool(value)
				if !valid {
					appendStatisticalOptionDiagnostic(e, command, name, value, option)
				}
			}
		}
		if seen&optionBit != 0 {
			valid = false
		}
		seen |= optionBit
		if !valid {
			// eventstats reports this diagnostic in the native parser as well,
			// so classifiers and extraction share syntax validation. Retain
			// the incompleteness flag without repeating that diagnostic.
			if command != "eventstats" {
				e.errors = append(e.errors, "invalid or unsupported "+command+" option")
			}
			e.invalidStatsOption = true
			return
		}
	}
}

func statsOptionBool(value string) bool {
	switch strings.ToLower(value) {
	case "true", "t", "yes", "1", "false", "f", "no", "0":
		return true
	default:
		return false
	}
}

func statsOptionNonnegativeInteger(value string) bool {
	if value == "" {
		return false
	}
	for _, c := range value {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

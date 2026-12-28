package spl

import "strings"

// Validate only the options belonging to a streamstats stage; their names stay
// ordinary field names everywhere else. A parsed reset expression remains
// opaque because reset_after can reference fields produced by the same stage.
func (e *conditionExtractor) validateStreamstatsOptions(options []IStreamstatsOptionContext) {
	for _, option := range options {
		e.budget.step()
		if option == nil || option.IDENTIFIER() == nil || option.GetStart() == nil || option.GetStop() == nil {
			e.errors = append(e.errors, "invalid or unsupported streamstats option")
			e.invalidStatsOption = true
			e.invalidStreamstatsOption = true
			return
		}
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
		valid := false
		switch name {
		case "current", "global", "allnum", "reset_on_change":
			valid = statsOptionBool(value)
			if !valid {
				appendStatisticalOptionDiagnostic(e, "streamstats", name, value, option)
			}
		case "window":
			valid = statsOptionNonnegativeInteger(value)
		case "time_window":
			valid = streamstatsSpan(value)
		case "reset_before", "reset_after":
			// Do not attempt to validate or evaluate the contents as a predicate.
			// The dataflow builder treats all recognized reset expressions as opaque.
			value = strings.TrimSpace(value)
			valid = option.QUOTED_STRING() != nil && len(value) > 2 && value[0] == '(' && value[len(value)-1] == ')'
			if valid {
				e.unsupportedStreamstatsReset = true
			}
		}
		if !valid {
			e.errors = append(e.errors, "invalid or unsupported streamstats option")
			e.invalidStatsOption = true
			e.invalidStreamstatsOption = true
			return
		}
	}
}

// Accept positive-unit forms recognized by the shared SPL lexer. The command
// may impose additional deployment-specific window limits.
func streamstatsSpan(value string) bool {
	i := 0
	for i < len(value) && value[i] >= '0' && value[i] <= '9' {
		i++
	}
	if i == 0 || i == len(value) {
		return false
	}
	quantity := strings.TrimLeft(value[:i], "0")
	if quantity == "" {
		return false
	}
	switch value[i:] {
	case "mon", "month", "months":
		return quantity == "1" || quantity == "2" || quantity == "3" || quantity == "4" || quantity == "6" || quantity == "12"
	case "q", "qtr", "qtrs", "quarter", "quarters":
		return quantity == "1" || quantity == "2" || quantity == "4"
	case "s", "sec", "secs", "second", "seconds", "m", "min", "mins", "minute", "minutes", "h", "hr", "hrs", "hour", "hours", "d", "day", "days", "w", "week", "weeks", "y", "yr", "yrs", "year", "years", "us", "ms", "cs", "ds", "M":
		return true
	default:
		return false
	}
}

func streamstatsHasReset(options []IStreamstatsOptionContext, budget *parseBudget) bool {
	for _, option := range options {
		budget.step()
		if option == nil || option.IDENTIFIER() == nil {
			continue
		}
		token := option.IDENTIFIER().GetSymbol()
		for i := token.GetStart(); i <= token.GetStop(); i++ {
			budget.step()
		}
		name := token.GetText()
		if strings.EqualFold(name, "reset_before") || strings.EqualFold(name, "reset_after") {
			return true
		}
	}
	return false
}

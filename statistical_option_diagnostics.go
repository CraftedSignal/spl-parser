package spl

import "github.com/antlr4-go/antlr/v4"

// StatisticalOptionDiagnosticKind identifies a bounded native option-check
// fact. It does not claim general vendor validity or execution behavior.
type StatisticalOptionDiagnosticKind string

const StatisticalOptionBooleanValue StatisticalOptionDiagnosticKind = "boolean-value"

// StatisticalOptionDiagnostic retains an authored Boolean-option rejection
// on the query result that owns the option.
type StatisticalOptionDiagnostic struct {
	Kind    StatisticalOptionDiagnosticKind `json:"kind"`
	Command string                          `json:"command"`
	Option  string                          `json:"option"`
	Value   string                          `json:"value"`
	Source  string                          `json:"source"`
}

func appendStatisticalOptionDiagnostic(extractor *conditionExtractor, command, option, value string, context antlr.ParserRuleContext) {
	extractor.budget.step()
	source := extractor.sourceOf(context)
	extractor.budget.reserveOutput(1)
	extractor.statisticalOptionDiagnostics = append(extractor.statisticalOptionDiagnostics, StatisticalOptionDiagnostic{
		Kind: StatisticalOptionBooleanValue, Command: command, Option: option, Value: value, Source: source,
	})
}

func cloneStatisticalOptionDiagnostics(values []StatisticalOptionDiagnostic, budget *parseBudget) []StatisticalOptionDiagnostic {
	if len(values) == 0 {
		return nil
	}
	budget.step()
	budget.reserveOutput(len(values))
	out := make([]StatisticalOptionDiagnostic, len(values))
	for i, value := range values {
		budget.step()
		out[i] = value
	}
	return out
}

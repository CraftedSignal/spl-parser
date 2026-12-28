package spl

import "github.com/antlr4-go/antlr/v4"

// StatisticalOptionDiagnosticKind identifies a bounded native option-check
// fact. It does not claim general vendor validity or execution behavior.
type StatisticalOptionDiagnosticKind string

const StatisticalOptionBooleanValue StatisticalOptionDiagnosticKind = "boolean-value"

// StatisticalOptionValueSyntax identifies the native AST/token shape selected
// for a rejected statistical option value. It makes no runtime or expansion
// claim.
type StatisticalOptionValueSyntax string

const (
	StatisticalOptionValueFieldName    StatisticalOptionValueSyntax = "field-name"
	StatisticalOptionValueTemplate     StatisticalOptionValueSyntax = "template"
	StatisticalOptionValueQuotedString StatisticalOptionValueSyntax = "quoted-string"
	StatisticalOptionValueNumber       StatisticalOptionValueSyntax = "number"
	StatisticalOptionValueTimeSpan     StatisticalOptionValueSyntax = "time-span"
)

// StatisticalOptionDiagnostic retains an authored Boolean-option rejection
// on the query result that owns the option.
type StatisticalOptionDiagnostic struct {
	Kind        StatisticalOptionDiagnosticKind `json:"kind"`
	Command     string                          `json:"command"`
	Option      string                          `json:"option"`
	Value       string                          `json:"value"`
	Source      string                          `json:"source"`
	ValueSyntax StatisticalOptionValueSyntax    `json:"value_syntax,omitempty"`
}

type statisticalOptionValueContext interface {
	QUOTED_STRING() antlr.TerminalNode
	FieldName() IFieldNameContext
	NUMBER() antlr.TerminalNode
}

type statisticalOptionTimeSpanContext interface {
	TIME_SPAN() antlr.TerminalNode
}

func statisticalOptionValueSyntax(context antlr.ParserRuleContext) StatisticalOptionValueSyntax {
	option, ok := context.(statisticalOptionValueContext)
	if !ok {
		return ""
	}
	if fieldName := option.FieldName(); fieldName != nil {
		if fieldName.TEMPLATE_VAR() != nil {
			return StatisticalOptionValueTemplate
		}
		if fieldName.NUMBER() != nil {
			return StatisticalOptionValueNumber
		}
		return StatisticalOptionValueFieldName
	}
	if option.QUOTED_STRING() != nil {
		return StatisticalOptionValueQuotedString
	}
	if option.NUMBER() != nil {
		return StatisticalOptionValueNumber
	}
	if span, ok := context.(statisticalOptionTimeSpanContext); ok && span.TIME_SPAN() != nil {
		return StatisticalOptionValueTimeSpan
	}
	return ""
}

func appendStatisticalOptionDiagnostic(extractor *conditionExtractor, command, option, value string, context antlr.ParserRuleContext) {
	extractor.budget.step()
	source := extractor.sourceOf(context)
	extractor.budget.reserveOutput(1)
	extractor.statisticalOptionDiagnostics = append(extractor.statisticalOptionDiagnostics, StatisticalOptionDiagnostic{
		Kind: StatisticalOptionBooleanValue, Command: command, Option: option, Value: value, Source: source,
		ValueSyntax: statisticalOptionValueSyntax(context),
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

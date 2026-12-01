package spl

import (
	"strings"

	"github.com/antlr4-go/antlr/v4"
)

// Parser actions run for native consumers too. Charge source scans before
// materializing token/context text when a public API supplies a shared budget.
func chartChargeContext(p *SPLParser, ctx antlr.ParserRuleContext) {
	if bounded, ok := p.GetTokenStream().(*budgetTokenStream); ok && ctx.GetStart() != nil {
		stop := p.GetTokenStream().LT(-1).GetStop()
		if ctx.GetStop() != nil {
			stop = ctx.GetStop().GetStop()
		}
		for i := ctx.GetStart().GetStart(); i <= stop; i++ {
			bounded.budget.step()
		}
	}
}

func chartValidEvaluations(p *SPLParser, ctx IChartCommandContext) {
	// Unlike stats, chart permits an implicit all-fields operand only for count.
	// These are direct output terms, excluding eval/sparkline/selector bodies.
	for _, output := range ctx.AllStatsFunction() {
		chartChargeContext(p, output)
		if output.Expression() == nil && output.IDENTIFIER() != nil && !strings.EqualFold(output.IDENTIFIER().GetText(), "count") && !strings.EqualFold(output.IDENTIFIER().GetText(), "c") {
			p.NotifyErrorListeners("chart output function requires a field", output.GetStart(), nil)
		}
	}
	// A split field permits unnamed expression output; otherwise Splunk requires AS.
	if ctx.ChartRowSplit() != nil || ctx.ChartColumnSplit() != nil {
		return
	}
	for _, output := range ctx.AllChartEval() {
		chartChargeContext(p, output)
		if output.AS() == nil {
			p.NotifyErrorListeners("chart evaluation without a split field requires AS", output.GetStart(), nil)
		}
	}
}

func chartValidSparkline(p *SPLParser, ctx IChartSparklineContext) {
	chartChargeContext(p, ctx)
	reducer := ctx.ChartSparklineReducer()
	if reducer == nil || reducer.IDENTIFIER() == nil {
		return
	} // syntax recovery already reports it
	name := strings.ToLower(reducer.IDENTIFIER().GetText())
	switch name {
	case "c", "count", "dc", "mean", "avg", "stdev", "stdevp", "var", "varp", "sum", "sumsq", "min", "max", "range":
	default:
		p.NotifyErrorListeners("unsupported chart sparkline function", reducer.GetStart(), nil)
		return
	}
	if name != "c" && name != "count" && (reducer.LPAREN() == nil || reducer.FieldName() == nil && reducer.QUOTED_STRING() == nil && reducer.WILDCARD() == nil) {
		p.NotifyErrorListeners("chart sparkline function requires a field", reducer.GetStart(), nil)
	}
	if quoted := reducer.QUOTED_STRING(); quoted != nil && len(quoted.GetText()) == 2 {
		p.NotifyErrorListeners("chart sparkline requires a nonempty field", quoted.GetSymbol(), nil)
	}
	if text := ctx.NUMBER(); text != nil {
		raw := text.GetText()
		if !chartPositiveInteger(raw) {
			p.NotifyErrorListeners("chart sparkline span requires a positive integer", text.GetSymbol(), nil)
		}
	}
	if text := ctx.TIME_SPAN(); text != nil {
		validateSubsecondSpan(p, text.GetSymbol())
		raw := text.GetText()
		i := 0
		for i < len(raw) && raw[i] >= '0' && raw[i] <= '9' {
			i++
		}
		if i == 0 || !chartPositiveInteger(raw[:i]) || strings.Contains(raw, "@") {
			p.NotifyErrorListeners("invalid chart sparkline span", text.GetSymbol(), nil)
		}
	}
}

func chartPositiveInteger(raw string) bool {
	positive := false
	for _, c := range raw {
		if c < '0' || c > '9' {
			return false
		}
		positive = positive || c != '0'
	}
	return positive
}

// Keep the selector's complete stats term together. Without a field only the
// count function applies to all events; other reducers require an explicit field.
func chartValidAggregator(p *SPLParser, ctx IChartAggregatorContext) {
	chartChargeContext(p, ctx)
	names := ctx.AllIDENTIFIER()
	if len(names) < 2 {
		return
	}
	if ctx.Expression() == nil && ctx.ChartEvaluatedField() == nil && !strings.EqualFold(names[1].GetText(), "count") && !strings.EqualFold(names[1].GetText(), "c") {
		p.NotifyErrorListeners("chart aggregator requires a field", names[1].GetSymbol(), nil)
	}
}

func chartValidSeriesReducer(p *SPLParser, ctx IChartSeriesReducerContext) {
	chartChargeContext(p, ctx)
	if ctx.IDENTIFIER() == nil {
		return
	}
	hasField := ctx.FieldName() != nil || ctx.QUOTED_STRING() != nil || ctx.ChartEvaluatedField() != nil
	if !hasField && !strings.EqualFold(ctx.IDENTIFIER().GetText(), "count") {
		p.NotifyErrorListeners("chart series reducer requires a field", ctx.GetStart(), nil)
	}
	if field := ctx.FieldName(); field != nil {
		stream := p.GetTokenStream()
		for i := field.GetStart().GetTokenIndex(); i <= field.GetStop().GetTokenIndex(); i++ {
			if bounded, ok := stream.(*budgetTokenStream); ok {
				bounded.budget.step()
			}
			token := stream.Get(i)
			if token.GetTokenType() == SPLParserWILDCARD {
				p.NotifyErrorListeners("chart series reducer does not support wildcard fields", token, nil)
				return
			}
		}
	}
	if quoted := ctx.QUOTED_STRING(); quoted != nil {
		raw := quoted.GetText()
		if len(raw) == 2 || strings.ContainsAny(raw, "*?") {
			p.NotifyErrorListeners("chart series reducer requires a nonempty field without wildcards", quoted.GetSymbol(), nil)
		}
	}
}

// These bodies compute chart outputs or select series. Their nested conditions
// are never pipeline predicates, and nested functions are never output metrics.
// The agg option selects series; its evaluated fields are not row predicates.
func (e *conditionExtractor) EnterChartAggregator(_ *ChartAggregatorContext) { e.inStatsFunction++ }
func (e *conditionExtractor) ExitChartAggregator(_ *ChartAggregatorContext)  { e.inStatsFunction-- }

func (e *conditionExtractor) EnterChartEval(_ *ChartEvalContext) { e.inStatsFunction++ }
func (e *conditionExtractor) ExitChartEval(ctx *ChartEvalContext) {
	e.inStatsFunction--
	// Error recovery can stop an incomplete selector and recover its remaining
	// body as an output. It is still the invalid selector body.
	if chart, ok := ctx.GetParent().(*ChartCommandContext); ok {
		if selector := chart.ChartAggregator(); selector != nil && !selector.GetComplete() && selector.GetStop() != nil {
			adjacent := true
			stream := ctx.GetParser().GetTokenStream()
			for i := selector.GetStop().GetTokenIndex() + 1; i < ctx.GetStart().GetTokenIndex(); i++ {
				e.budget.step()
				if stream.Get(i).GetChannel() == antlr.TokenDefaultChannel {
					adjacent = false
					break
				}
			}
			if adjacent && selector.GetStop().GetTokenIndex() < ctx.GetStart().GetTokenIndex() {
				return
			}
		}
	}
	e.addChartOutput(ctx, "eval", ctx.FieldName(), ctx.QUOTED_STRING(), false, false)
}
func (e *conditionExtractor) EnterChartSparkline(_ *ChartSparklineContext) { e.inStatsFunction++ }
func (e *conditionExtractor) ExitChartSparkline(ctx *ChartSparklineContext) {
	e.inStatsFunction--
	wildcard := false
	if reducer := ctx.ChartSparklineReducer(); reducer != nil {
		wildcard = reducer.WILDCARD() != nil
		if field := reducer.FieldName(); field != nil {
			wildcard = wildcard || unresolvedSPLFieldName(splFieldName(field))
		}
		if quoted := reducer.QUOTED_STRING(); quoted != nil {
			wildcard = wildcard || unresolvedSPLFieldName(decodeSPLQuotedOperand(trimMatchingQuotes(quoted.GetText())))
		}
	}
	e.addChartOutput(ctx, "sparkline", ctx.FieldName(), ctx.QUOTED_STRING(), true, wildcard)
}
func (e *conditionExtractor) EnterChartSeriesReducer(_ *ChartSeriesReducerContext) {
	e.inStatsFunction++
}
func (e *conditionExtractor) ExitChartSeriesReducer(_ *ChartSeriesReducerContext) {
	e.inStatsFunction--
}

func (e *conditionExtractor) addChartOutput(ctx antlr.ParserRuleContext, function string, field IFieldNameContext, quoted antlr.TerminalNode, defaultName, wildcard bool) {
	if !e.ownsDataflow(ctx) {
		return
	}
	e.budget.step()
	column := ""
	if field != nil {
		column = splFieldName(field)
	} else if quoted != nil {
		column = decodeSPLQuotedOperand(trimMatchingQuotes(quoted.GetText()))
	} else if defaultName {
		column = ctx.GetText()
	}
	aggregation := Aggregation{Command: "chart", Function: function, Column: column, PipeStage: e.currentStage}
	if wildcard || unresolvedSPLFieldName(column) {
		if field != nil || quoted != nil {
			aggregation.AuthoredAlias = column
		}
		aggregation.Column = ""
	} else if field != nil || quoted != nil {
		// The legacy map has only one source slot. An expression or sparkline does
		// not prove one source field, so retain the alias with unknown provenance.
		e.setComputedField(column, "")
	}
	e.budget.outputSize(len(e.aggregations) + 1)
	e.aggregations = append(e.aggregations, aggregation)
}

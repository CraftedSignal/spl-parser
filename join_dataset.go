package spl

import (
	"strings"

	"github.com/antlr4-go/antlr/v4"
)

// JoinDatasetInfo preserves a named right-hand input. It does not assert that
// the resource exists, expose its fields, or invent an executable subquery.
type JoinDatasetInfo struct {
	Type   string `json:"type"`
	Name   string `json:"name"`
	Source string `json:"source"`
}

func isJoinOperand(rule antlr.ParserRuleContext) bool {
	switch typed := rule.(type) {
	case ISubsearchContext:
		return true
	case IJoinDatasetContext:
		return typed.COLON() != nil && typed.COLON().GetSymbol().GetTokenIndex() >= 0
	}
	return false
}

func (e *conditionExtractor) extractJoinDataset(ctx *JoinCommandContext) *JoinDatasetInfo {
	d := ctx.JoinDataset()
	if d == nil {
		return nil
	}
	valid := joinAliasRuleComplete(d, e.budget) && d.FromDatasetName() != nil && fromDatasetNameIsContiguous(d.FromDatasetName(), e.sourceMap, e.budget)
	kind := ""
	if d.IDENTIFIER() != nil {
		kind = strings.ToLower(d.IDENTIFIER().GetText())
	} else if d.INPUTLOOKUP() != nil {
		kind = "inputlookup"
	}
	valid = valid && (kind == "datamodel" || kind == "savedsearch" || kind == "inputlookup")
	valid = valid && e.joinOperandCleanBoundary(d)
	name := fromDatasetNameValue(d.FromDatasetName(), e.budget)
	if !valid || name == "" {
		e.budget.reserveOutput(1)
		e.invalidJoin = true
		e.errors = append(e.errors, "invalid or unsupported join dataset source")
		return nil
	}
	source := e.sourceOf(d)
	joinAliasScan(e.budget, source)
	e.budget.reserveOutput(1)
	return &JoinDatasetInfo{Type: kind, Name: name, Source: source}
}

func cloneJoinDataset(d *JoinDatasetInfo, budget *parseBudget) *JoinDatasetInfo {
	if d == nil {
		return nil
	}
	budget.reserveOutput(1)
	clone := *d
	return &clone
}

// A valid operand must own the complete right-hand input, including recovered
// subsearches followed by an illegal second named operand.
func (e *conditionExtractor) joinOperandCleanBoundary(d antlr.ParserRuleContext) bool {
	if d == nil || d.GetStop() == nil || e.tokenStream == nil {
		return false
	}
	tokens := e.tokenStream.GetAllTokens()
	for i := d.GetStop().GetTokenIndex() + 1; i < len(tokens); i++ {
		e.budget.step()
		if tokens[i].GetChannel() != antlr.TokenDefaultChannel {
			continue
		}
		t := tokens[i].GetTokenType()
		if t == SPLParserRBRACKET {
			for parent := d.GetParent(); parent != nil; parent = parent.GetParent() {
				e.budget.step()
				if _, ok := parent.(ISubsearchContext); ok {
					return true
				}
			}
			return false
		}
		return t == SPLParserPIPE || t == antlr.TokenEOF
	}
	return false
}

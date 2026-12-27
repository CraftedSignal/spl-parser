package spl

import (
	"context"
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

func TestBalancedCallNativeTrustedTree(t *testing.T) {
	for _, tc := range []struct{ name, query, call string }{
		{"eval", `| eval alias=f((a=b),a+1,g(-2),a b)`, `f((a=b),a+1,g(-2),a b)`},
		{"where", `| where match(path,"^" . replace(root,"x","y"))`, `match(path,"^" . replace(root,"x","y"))`},
	} {
		if !t.Run(tc.name, func(t *testing.T) {
			budget, cancel := newParseBudget(context.Background(), defaultParseLimits())
			defer cancel()
			budget.input(tc.query)
			preflight(tc.query, budget, false, nil)
			normalized, mapping := normalizeSPLQueryMapped(tc.query, budget)
			budget.input(normalized)
			lexErrors := &errorListener{budget: budget}
			stream := preflight(normalized, budget, true, lexErrors)
			native := &budgetTokenStream{CommonTokenStream: stream, budget: budget, reparsedChild: false}
			parser := NewSPLParser(native)
			parser.RemoveErrorListeners()
			parserErrors := &errorListener{budget: budget}
			parser.AddErrorListener(parserErrors)
			root := parser.Root()
			budget.check()
			if root == nil || root.EOF() == nil || parser.HasError() || len(lexErrors.errors) != 0 || len(parserErrors.errors) != 0 {
				t.Fatalf("native syntax incomplete: lexer=%q parser=%q", lexErrors.errors, parserErrors.errors)
			}
			found := 0
			var walk func(antlr.Tree)
			walk = func(node antlr.Tree) {
				if c, ok := node.(IComparisonExpressionContext); ok && c.Condition() != nil {
					if call := c.Condition().FunctionCall(); call != nil && call.GetStart() != nil && call.GetStop() != nil && mapping.source(call.GetStart().GetStart(), call.GetStop().GetStop()) == tc.call {
						found++
					}
				}
				for _, child := range node.GetChildren() {
					walk(child)
				}
			}
			walk(root)
			if found != 1 {
				t.Fatalf("expected one direct condition/function owner for %q, got %d", tc.call, found)
			}
			t.Logf("trusted native tree: %s", root.ToStringTree(parser.GetRuleNames(), parser))
		}) {
			return
		}
	}
}

package spl_test

import (
	"testing"

	antlr "github.com/antlr4-go/antlr/v4"

	spl "github.com/craftedsignal/spl-parser"
)

type standaloneSyntaxListener struct {
	*antlr.DefaultErrorListener
	count int
}

func (l *standaloneSyntaxListener) SyntaxError(_ antlr.Recognizer, _ interface{}, _, _ int, _ string, _ antlr.RecognitionException) {
	l.count++
}
func TestStandaloneFunctionUnbufferedParser(t *testing.T) {
	for _, query := range []string{`| eval alias=f(a)`, `| eval alias=f(g(a,1,"x,()"))`} {
		if !t.Run(query, func(t *testing.T) {
			listener := &standaloneSyntaxListener{DefaultErrorListener: antlr.NewDefaultErrorListener()}
			lexer := spl.NewSPLLexer(antlr.NewInputStream(query))
			lexer.RemoveErrorListeners()
			lexer.AddErrorListener(listener)
			stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
			parser := spl.NewSPLParser(stream)
			parser.RemoveErrorListeners()
			parser.AddErrorListener(listener)
			root := parser.Root()
			if listener.count != 0 || root == nil || root.EOF() == nil {
				t.Fatalf("direct unbuffered syntax did not complete: errors=%d", listener.count)
			}
		}) {
			return
		}
	}
}

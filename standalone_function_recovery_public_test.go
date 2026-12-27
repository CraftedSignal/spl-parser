package spl_test

import (
	spl "github.com/craftedsignal/spl-parser"
	"testing"
)

func TestStandaloneFunctionExtraCloserNotComplete(t *testing.T) {
	q := spl.AnalyzeQuery(`| eval alias=f())`)
	if q.Expression != nil || (len(q.Errors) == 0 && len(q.Warnings) == 0 && !q.ExpressionIncomplete) {
		t.Fatalf("extra closer certified as complete: %#v", q)
	}
}

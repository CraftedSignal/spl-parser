package spl_test

import (
	"context"
	"os"
	"strings"
	"testing"

	spl "github.com/craftedsignal/spl-parser"
)

// The full source is a public API regression for an observed race timeout.
// Expectations come from its authored stages and field ownership, not parsing output.
func TestComparisonPredictionPublicQuery(t *testing.T) {
	input, err := os.ReadFile("testdata/comparison-prediction-regression.spl")
	if err != nil {
		t.Fatal(err)
	}
	q := spl.AnalyzeQueryContext(context.Background(), string(input))
	if len(q.Errors) != 0 {
		t.Fatalf("query errors: %q", q.Errors)
	}
	if len(q.Warnings) == 0 {
		t.Error("opaque dataflow warnings missing")
	}
	for _, warning := range q.Warnings {
		if !strings.HasPrefix(warning, "dataflow:") {
			t.Errorf("unexpected warning: %q", warning)
		}
	}
	if q.Dataflow == nil {
		t.Fatal("missing dataflow")
	}
	if q.Dataflow.Complete {
		t.Error("opaque joins must not claim complete dataflow")
	}
	wantStages := []string{"search", "where", "where", "search", "table", "join", "where", "where", "fillnull", "sort", "dedup", "join", "eval", "eval", "eval", "table", "eval", "sort", "fields"}
	if len(q.Dataflow.Stages) != len(wantStages) {
		t.Fatalf("stages: got %d, want %d", len(q.Dataflow.Stages), len(wantStages))
	}
	for i, want := range wantStages {
		if got := q.Dataflow.Stages[i].Command; got != want {
			t.Errorf("stage %d: got %q, want %q", i, got, want)
		}
	}
	if len(q.Joins) != 2 {
		t.Fatalf("join count: got %d, want 2", len(q.Joins))
	}
	for i, stageIndex := range []int{5, 11} {
		stage := q.Dataflow.Stages[stageIndex]
		if stage.Effect != "opaque" {
			t.Errorf("join stage %d effect = %q, want opaque", i, stage.Effect)
		}
		found := false
		for _, diagnostic := range q.Dataflow.Diagnostics {
			if diagnostic.Code == "unsupported_stage_dataflow" && diagnostic.StageID == stage.ID {
				found = true
			}
		}
		if !found {
			t.Errorf("join stage %d missing opaque dataflow diagnostic", i)
		}
	}
	for i, want := range []string{"DeviceId", "ProductName"} {
		join := q.Joins[i]
		if len(join.JoinFields) != 1 || join.JoinFields[0] != want || join.Subquery == nil {
			t.Errorf("join %d: want child keyed %s, got %+v", i, want, join)
		}
	}
	for i, field := range map[int]string{12: "HostName", 13: "DnsDomain", 14: "FileHashAlgorithm", 16: "sort_key"} {
		stage := q.Dataflow.Stages[i]
		if !strings.Contains(stage.Source, field+"=") {
			t.Errorf("stage %d lost authored assignment %s", i, field)
		}
		found := false
		for _, binding := range q.Dataflow.Bindings {
			if binding.StageID == stage.ID && binding.Field == field {
				found = true
			}
		}
		if !found {
			t.Errorf("stage %d lost binding for %s", i, field)
		}
	}
	if !strings.Contains(q.Dataflow.Stages[18].Source, "fields - sort_key") {
		t.Errorf("final fields source lost: %q", q.Dataflow.Stages[18].Source)
	}
	for _, condition := range q.Conditions {
		switch condition.Field {
		case "DiskInstancePath", "DiskSerial", "UsbSerial", "UsbVID_PID", "ParsedFields", "Pnp":
			t.Errorf("child or eval field leaked to root condition: %+v", condition)
		}
	}
}

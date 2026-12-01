package spl

import (
	"reflect"
	"testing"
)

func TestDedupLeadingOptionsAndSortby(t *testing.T) {
	for _, tc := range []struct {
		command string
		fields  []string
		opaque  bool
	}{
		{`dedup consecutive=true source host`, []string{"source", "host"}, false},
		{`dedup 2 keepevents=false keepempty=true consecutive=false source, host`, []string{"source", "host"}, false},
		{`dedup source sortby +_time`, []string{"source"}, true},
		{`dedup source sortby -num(size), +str("fresh name") +ip(src_ip) -auto(host)`, []string{"source"}, true},
		{`dedup keepevents=true source sortby -_time`, []string{"source"}, true},
		{`dedup keepevents=true source`, []string{"source"}, true},
		{`dedup source sortby host`, []string{"source", "sortby", "host"}, false},
		{`dedup sortby host`, []string{"sortby", "host"}, false},
		{`dedup consecutive keepempty keepevents sortby`, []string{"consecutive", "keepempty", "keepevents", "sortby"}, false},
		{`dedup "sortby" "consecutive" sortby +"sortby"`, []string{"sortby", "consecutive"}, true},
	} {
		t.Run(tc.command, func(t *testing.T) {
			query := `search index=main | eval alias=source | ` + tc.command + ` | where alias="x"`
			p, s := ExtractConditions(query), AnalyzeQuery(query)
			if len(p.Errors)+len(s.Errors) != 0 || !reflect.DeepEqual(p.GroupByFields, tc.fields) || !reflect.DeepEqual(s.GroupByFields, tc.fields) {
				t.Fatalf("errors=%v/%v fields=%q/%q", p.Errors, s.Errors, p.GroupByFields, s.GroupByFields)
			}
			if p.Dataflow == nil || len(p.Dataflow.Stages) != 4 || len(p.Conditions) != 2 {
				t.Fatalf("lost downstream pipeline: %+v", p)
			}
			wantEffect, wantKind := "retain", "binding"
			if tc.opaque {
				wantEffect, wantKind = "opaque", "unknown"
			}
			if p.Dataflow.Stages[2].Effect != wantEffect || p.Conditions[1].FieldBinding == nil || p.Conditions[1].FieldBinding.Kind != wantKind {
				t.Fatalf("bad dedup scope: %+v / %+v", p.Dataflow.Stages[2], p.Conditions[1])
			}
			if !reflect.DeepEqual(p.Dataflow, s.Dataflow) {
				t.Fatal("public APIs disagree")
			}
		})
	}
}

func TestDedupMalformedSortbyDoesNotClaimComplete(t *testing.T) {
	for _, suffix := range []string{`sortby +`, `sortby -num()`, `sortby +bogus(host)`, `sortby +_time -`, `sortby +_time num(size)`} {
		query := `search index=main | dedup source ` + suffix + ` | where source="x"`
		p, s := ExtractConditions(query), AnalyzeQuery(query)
		if len(p.Errors) == 0 && p.Dataflow != nil && p.Dataflow.Complete {
			t.Errorf("extract claims complete for %q: %+v", suffix, p)
		}
		if len(s.Errors) == 0 && s.Dataflow != nil && s.Dataflow.Complete {
			t.Errorf("semantic claims complete for %q: %+v", suffix, s)
		}
	}
}

func TestDedupOptionValidationBothPlacements(t *testing.T) {
	for _, option := range []string{`consecutive=bogus`, `keepempty=setting.value`, `unknown=true`, `keepempty="false"`, `consecutive=2`} {
		for _, command := range []string{`dedup ` + option + ` source`, `dedup source ` + option} {
			p := ExtractConditions(`search index=main | ` + command + ` | where source="x"`)
			if len(p.Errors) != 0 || !reflect.DeepEqual(p.GroupByFields, []string{"source"}) || p.Dataflow == nil || p.Dataflow.Complete || p.Dataflow.Stages[1].Effect != "opaque" {
				t.Errorf("invalid option claims field retention for %q: %+v", command, p)
			}
		}
	}
	for _, name := range []string{"consecutive", "keepempty"} {
		for _, value := range []string{"true", "True", "t", "T", "yes", "Yes", "1", "false", "False", "f", "F", "no", "No", "0"} {
			option := name + "=" + value
			for _, command := range []string{`dedup ` + option + ` source`, `dedup source ` + option} {
				p := ExtractConditions(`search index=main | ` + command + ` | where source="x"`)
				if len(p.Errors) != 0 || !reflect.DeepEqual(p.GroupByFields, []string{"source"}) || p.Dataflow == nil || !p.Dataflow.Complete || p.Dataflow.Stages[1].Effect != "retain" {
					t.Errorf("valid boolean changed scope for %q: %+v", command, p)
				}
			}
		}
	}
}

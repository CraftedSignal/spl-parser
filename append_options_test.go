package spl

import "testing"

// SPL (not SPL2) accepts subsearch options before the append subsearch.
// https://help.splunk.com/en/splunk-enterprise/spl-search-reference/10.6/search-commands/append
func TestAppendSubsearchOptions(t *testing.T) {
	for _, options := range []string{"maxtime=30 maxout=1000", "extendtimerange=true", "maxout=0 maxtime=60 extendtimerange=false", ""} {
		t.Run(options, func(t *testing.T) {
			command := "append " + options + " [search index=child status=500 | table status]"
			query := "search index=main host=outer | " + command
			stages := ClassifyPipelineStages(query)
			if len(stages) != 2 || stages[1].CommandType != "append" || stages[1].OriginalText != command {
				t.Fatalf("append classification: %+v", stages)
			}
			parsed := ExtractConditions(query)
			if len(parsed.Errors) != 0 || len(parsed.Joins) != 1 || !parsed.Joins[0].IsAppend || parsed.Joins[0].Subsearch == nil {
				t.Fatalf("append extraction: %+v", parsed)
			}
			if len(parsed.Conditions) != 2 {
				t.Fatalf("append options or child predicates leaked: %+v", parsed.Conditions)
			}
			assertHasCondition(t, parsed.Conditions, ExpectedCondition{Field: "index", Value: "main"})
			assertHasCondition(t, parsed.Joins[0].Subsearch.Conditions, ExpectedCondition{Field: "status", Value: "500"})
			semantic := AnalyzeQuery(query)
			if len(semantic.Errors) != 0 || len(semantic.Joins) != 1 || !semantic.Joins[0].IsAppend || semantic.Joins[0].Subquery == nil {
				t.Fatalf("append semantic ownership: %+v", semantic)
			}
			if parsed.Dataflow == nil || len(parsed.Dataflow.Stages) != 2 || len(parsed.Dataflow.Stages[1].Inputs) != 2 {
				t.Fatalf("append child dataflow missing: %+v", parsed.Dataflow)
			}
		})
	}
}

func TestAppendOptionsRequireSubsearch(t *testing.T) {
	for _, command := range []string{"append maxtime=30", "append maxout= [search index=child]", "append arbitrary=1 [search index=child]", "append [search index=child] maxout=1000"} {
		if stages := ClassifyPipelineStages("search index=main | " + command); stages != nil {
			t.Errorf("malformed append classified: %+v", stages)
		}
	}
}

package spl

import (
	"context"
	"reflect"
	"sort"
	"testing"
)

// stats returns its grouping fields and aggregate columns, not pre-stats
// filter fields. Subsequent commands determine the final child output.
// https://help.splunk.com/en/splunk-enterprise/search/spl-search-reference/9.4/search-commands/stats
func TestClosedScopeSubsearchExposureAcrossAPIs(t *testing.T) {
	cases := []struct {
		name, tail string
		want       []string
	}{
		{"named aggregate", `stats count AS failures BY user`, []string{"failures", "user"}},
		{"default aggregate", `stats count BY user`, []string{"count", "user"}},
		{"successive aggregates", `stats count AS failures BY user | stats count AS groups BY failures`, []string{"failures", "groups"}},
		{"renamed outputs", `stats count AS failures BY user | rename user AS account failures AS total`, []string{"account", "total"}},
		{"removed aggregate", `stats count AS failures BY user | fields - failures`, []string{"user"}},
		{"restore removed name", `stats count AS failures BY user | fields - failures | eval failures=user`, []string{"failures", "user"}},
		{"keyword input projection", `table count sum earliest latest splunk_server`, []string{"count", "sum", "earliest", "latest", "splunk_server"}},
		{"removed join key", `stats count AS failures BY user | fields - user`, []string{"failures"}},
		{"rewrite and remove", `stats count AS failures BY user | eval user="new", extra=user | fields - user`, []string{"extra", "failures"}},
		{"projection then assignment", `stats count AS failures BY user | table failures | eval copy=failures | fields - failures`, []string{"copy"}},
		{"discard earlier assignment", `table user | eval stale=1 | stats count AS failures BY user`, []string{"failures", "user"}},
		{"direct input projection", `table rawuser`, []string{"rawuser"}},
		{"empty output", `stats count AS failures | fields - failures`, nil},
		{"projection after opaque stage", `stats count AS failures BY user | mvexpand user | table user`, []string{"user"}},
	}
	for _, tc := range cases {
		for _, command := range []string{"append", "join user"} {
			t.Run(tc.name+"/"+command, func(t *testing.T) {
				childQuery := `search index=other action=failure | ` + tc.tail
				baseline := ExtractConditions(childQuery)
				query := `index=main | ` + command + ` [` + childQuery + `]`
				want := append([]string(nil), tc.want...)
				sort.Strings(want)
				check := func(api string, errors, exposed, keys []string, flow *QueryDataflow, conditions []Condition, aggregations []Aggregation) {
					t.Helper()
					if len(errors) != 0 {
						t.Fatalf("%s errors: %v", api, errors)
					}
					if len(exposed) != len(want) || (len(want) > 0 && !reflect.DeepEqual(exposed, want)) {
						t.Errorf("%s exposed=%q, want %q", api, exposed, want)
					}
					if command == "join user" && !reflect.DeepEqual(keys, []string{"user"}) {
						t.Errorf("%s lost authored join key: %q", api, keys)
					}
					if !reflect.DeepEqual(flow, baseline.Dataflow) || !reflect.DeepEqual(conditions, baseline.Conditions) || !reflect.DeepEqual(aggregations, baseline.Aggregations) {
						t.Errorf("%s changed child bindings or metadata", api)
					}
				}
				for api, result := range map[string]*ParseResult{"extract": ExtractConditions(query), "extract context": ExtractConditionsContext(context.Background(), query)} {
					if len(result.Joins) != 1 || result.Joins[0].Subsearch == nil {
						t.Fatalf("%s missing child", api)
					}
					join := result.Joins[0]
					check(api, result.Errors, join.ExposedFields, join.JoinFields, join.Subsearch.Dataflow, join.Subsearch.Conditions, join.Subsearch.Aggregations)
				}
				for api, result := range map[string]*SemanticQuery{"semantic": AnalyzeQuery(query), "semantic context": AnalyzeQueryContext(context.Background(), query)} {
					if len(result.Joins) != 1 || result.Joins[0].Subquery == nil {
						t.Fatalf("%s missing child", api)
					}
					join := result.Joins[0]
					check(api, result.Errors, join.ExposedFields, join.JoinFields, join.Subquery.Dataflow, join.Subquery.Conditions, join.Subquery.Aggregations)
				}
			})
		}
	}
}

func TestOpenAndOpaqueSubsearchExposureKeepsFallback(t *testing.T) {
	for _, tc := range []struct {
		tail string
		want []string
	}{
		{`eval extra=1`, []string{"action", "extra", "user"}},
		{`stats count AS failures BY user | mvexpand user`, []string{"action", "failures", "user"}},
		{`fields + user`, []string{"user"}},
		{`fields - action`, []string{"user"}},
	} {
		query := `index=main | join user [search index=other action=failure | ` + tc.tail + `]`
		result := ExtractConditions(query)
		if len(result.Errors) != 0 || len(result.Joins) != 1 || !reflect.DeepEqual(result.Joins[0].ExposedFields, tc.want) {
			t.Errorf("%s: %+v", query, result)
		}
	}
}

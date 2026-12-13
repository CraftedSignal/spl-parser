package spl

import (
	"fmt"
	"strings"
	"testing"
)

type splSmokeRecipe struct{ name, query string }
type splSmokeCase struct {
	recipes []string
	query   string
}

// This is an authored recipe inventory, not random sampling or an oracle for
// arbitrary generated SPL. Exact duplicate queries run once, retaining all
// recipe names. The independent Boolean/scope fixtures remain separate.
func splStructuredSmokeCases() []splSmokeCase {
	recipes := []splSmokeRecipe{}
	add := func(name, query string) { recipes = append(recipes, splSmokeRecipe{name, query}) }
	for _, field := range []string{"status", "3"} {
		for opID, op := range []string{"=", "!=", ">", "<", ">=", "<="} {
			for valueID, value := range []string{"007", `"*test*"`} {
				add(fmt.Sprintf("condition/%s/operator%d/value%d", field, opID, valueID), field+op+value)
			}
		}
	}
	for _, r := range []splSmokeRecipe{
		{"condition/not", `NOT status=200`},
		{"condition/mixed_in", `status IN (007, "success", "*")`},
		{"condition/same_field_or", `(status=200 OR status=404)`},
		{"condition/four_with_index", `index=main status=200 host=web01 user=admin bytes>100`},
		{"child/join", `index=main | join type=left user [search index=other user=admin]`},
		{"child/append", `index=main | append [search index=other user=admin]`},
		{"child/direct", `index=main [search index=other user=admin]`},
		{"interaction/rename_project_filter", `index=main | rename Old AS New | table New | where Old="a" AND New="b"`},
		{"interaction/eval_stats_filter", `index=main | eval alias=bytes | stats sum(alias) AS total by user | where total>10`},
		{"interaction/five_stages", `index=main status=200 | eval alias=host | rename alias AS name | table name | search name="web01" | head 10`},
		{"command/numeric_operand", `index=main | table 3 host`},
		{"command/numeric_assignment", `index=main | eval 3=len(host)`},
	} {
		add(r.name, r.query)
	}
	// All fourteen generateRandomCommand recipes, with fixed operands.
	for i, command := range []string{
		"stats count by host", "table host status", "where status>100", "eval size=len(host)",
		"dedup host", "sort -host", "head 10", "tail 10", `rex field=host "(?<x>.*)"`,
		"rename host AS renamed", "fields host", "fillnull value=0", "timechart span=1h count", "top host",
	} {
		add(fmt.Sprintf("random_command/%02d", i), "index=main | "+command)
	}
	// All eighteen TestPipelineVariations templates, including fields exclusion,
	// both sort signs, tail and transaction. Shared with the explicit stress lane.
	for i, template := range pipelineVariationCommands {
		args := make([]any, strings.Count(template, "%s"))
		for j := range args {
			args[j] = "host"
		}
		add(fmt.Sprintf("pipeline_template/%02d", i), "index=main | "+fmt.Sprintf(template, args...))
	}
	// All twelve randomPipeCommand recipes. Duplicate queries merge above.
	for i, command := range []string{
		"stats count by host", "stats sum(host)", "where host > 10", `where host = "admin"`,
		`search host="admin"`, "eval new_host=lower(host)", "table host", "fields host", "dedup host",
		"sort - host", "head 1", "rename host as renamed_host",
	} {
		add(fmt.Sprintf("stress_command/%02d", i), "index=main | "+command)
	}
	for i, query := range stressEdgeCases {
		add(fmt.Sprintf("finite_edge/%02d", i), query)
	}
	for i, template := range stressRealWorldTemplates {
		add(fmt.Sprintf("real_world/%02d", i), strings.NewReplacer("%d", "200", "%s", "admin").Replace(template))
	}
	// Deterministic grammar-valid depth boundaries retain structured exploration
	// that native byte mutation does not promise to visit in each run.
	var balanced func(int) string
	balanced = func(depth int) string {
		if depth == 0 {
			return "status=200"
		}
		return "(" + balanced(depth-1) + " OR " + balanced(depth-1) + ")"
	}
	add("boolean/balanced_depth5", balanced(5))
	add("boolean/not_implicit_depth5", "NOT (host=web01 "+balanced(4)+")")
	byQuery := map[string]int{}
	cases := []splSmokeCase{}
	for _, r := range recipes {
		if i, ok := byQuery[r.query]; ok {
			cases[i].recipes = append(cases[i].recipes, r.name)
		} else {
			byQuery[r.query] = len(cases)
			cases = append(cases, splSmokeCase{[]string{r.name}, r.query})
		}
	}
	return cases
}

func TestSPLStructuredSmoke(t *testing.T) {
	cases := splStructuredSmokeCases()
	names := map[string]bool{}
	for _, tc := range cases {
		for _, name := range tc.recipes {
			if names[name] {
				t.Fatalf("duplicate recipe name %q", name)
			}
			names[name] = true
		}
		t.Run(tc.recipes[0], func(t *testing.T) {
			if _, err := runSPLRobustness(tc.query); err != nil {
				t.Fatalf("recipes=%v query=%q: %v", tc.recipes, tc.query, err)
			}
		})
	}
	t.Logf("retained %d named recipes in %d distinct queries", len(names), len(cases))
}

func TestSPLStructuredSmokeAuthoredProperties(t *testing.T) {
	// Authored independently: all three predicates must survive numeric-field
	// parsing. This is bounded exact shape evidence, not execution equivalence.
	query := `index=main 3=3 host=web01`
	parsed, err := runSPLRobustness(query)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []struct{ field, operator, value string }{{"index", "=", "main"}, {"3", "=", "3"}, {"host", "=", "web01"}} {
		found := false
		for _, c := range parsed.Conditions {
			if c.Field == want.field && c.Operator == want.operator && c.Value == want.value {
				found = true
			}
		}
		if !found {
			t.Fatalf("query=%q: missing authored predicate %+v in %+v", query, want, parsed.Conditions)
		}
	}
	// Rename then closed projection makes Old absent while New stays bound.
	query = `index=main | rename Old AS New | table New | where Old="a" AND New="b"`
	parsed, err = runSPLRobustness(query)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []struct{ field, kind string }{{"Old", "absent"}, {"New", "binding"}} {
		found := false
		for _, c := range parsed.Conditions {
			if c.Field == want.field && c.FieldBinding != nil && c.FieldBinding.Kind == want.kind {
				found = true
			}
		}
		if !found {
			t.Fatalf("query=%q: missing authored ownership %+v", query, want)
		}
	}
}

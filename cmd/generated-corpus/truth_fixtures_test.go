package main

import (
	"context"
	"fmt"
	"math/big"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	sigma "github.com/craftedsignal/sigma-parser"
)

// These expected truth values are authored independently of both converters.
// The domain is present scalar strings and exact bounded integer fields.
func TestFaithfulIndependentEventTruth(t *testing.T) {
	cases := []struct {
		query string
		event map[string]any
		want  bool
	}{
		{`| where User="Admin"`, map[string]any{"User": "Admin"}, true},
		{`| where User="Admin"`, map[string]any{"User": "admin"}, false},
		{`| where User="a*b?c"`, map[string]any{"User": "a*b?c"}, true},
		{`| where User="a*b?c"`, map[string]any{"User": "axbyc"}, false},
		{`| where like(User,"a_b%")`, map[string]any{"User": "aXbtail"}, true},
		{`| where like(User,"a_b%")`, map[string]any{"User": "abtail"}, false},
		{`| where like(User,"a*b%")`, map[string]any{"User": "a*b tail"}, true},
		{`| where like(User,"a*b%")`, map[string]any{"User": "axxb tail"}, false},
		{`| where User="100%_done"`, map[string]any{"User": "100%_done"}, true},
		{`| where User=" C:\\Temp\\\"x\" "`, map[string]any{"User": ` C:\Temp\"x" `}, true},
		{`| where User=""`, map[string]any{"User": ""}, true},
		{`| where (a="yes" OR b="yes") AND c="yes"`, map[string]any{"a": "yes", "b": "no", "c": "yes"}, true},
		{`| where (a="yes" OR b="yes") AND c="yes"`, map[string]any{"a": "yes", "b": "no", "c": "no"}, false},
		{`| where NOT (a="yes" OR b="yes")`, map[string]any{"a": "no", "b": "no"}, true},
		{`| where NOT (a="yes" AND b="yes")`, map[string]any{"a": "no", "b": "yes"}, true},
		{`| where User="Admin" AND user="root"`, map[string]any{"User": "Admin", "user": "root"}, true},
		{`| where User="Admin" AND user="root"`, map[string]any{"User": "root", "user": "Admin"}, false},
		{`| where bytes>=180 AND bytes<200`, map[string]any{"bytes": int64(180)}, true},
		{`| where bytes>=180 AND bytes<200`, map[string]any{"bytes": int64(200)}, false},
		{`| where bytes IN (10,20,30)`, map[string]any{"bytes": int64(20)}, true},
		{`| where User IN ("Admin","Root")`, map[string]any{"User": "admin"}, false},
		{`| where match(User,"(?ims)Admin")`, map[string]any{"User": "prefixADMINsuffix"}, true},
	}
	for i, tc := range cases {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			result := faithfulProcess(int64(i), tc.query)
			if result.Failure != nil {
				t.Fatalf("%s: %+v", tc.query, result.Failure)
			}
			parsed := sigma.ExtractConditions(result.SigmaYAML)
			if got := fixtureSigmaTruth(t, parsed.Expression, tc.event); got != tc.want {
				t.Errorf("Sigma witness got%t want%t: %s", got, tc.want, result.SigmaYAML)
			}
			target, err := faithfulSigma(parsed)
			if err != nil {
				t.Fatal(err)
			}
			if got := fixtureTargetTruth(t, target, tc.event, false); got != tc.want {
				t.Errorf("target witness got%t want%t: %s", got, tc.want, result.BackSPL)
			}
		})
	}
}

func TestSigmaWildcardTargetTruthAndFlags(t *testing.T) {
	for _, tc := range []struct {
		modifiers, pattern, event string
		want                      bool
	}{
		{"", `a?b*c`, "A\nb\nc", true},
		{"|cased", `a?b*c`, "A\nb\nc", false},
		{"|cased", `a?b*c`, "a😀b\nc", true},
		{"|cased", `a?b*c`, "a😀😀bc", false},
		{"|cased", `literal\*\?end`, "literal*?end", true},
		{"|cased", `literal\*\?end`, "literalXXend", false},
		{"|re|i|m|s", `admin`, "prefixADMIN\nsuffix", true},
	} {
		t.Run(tc.modifiers+tc.pattern+tc.event, func(t *testing.T) {
			raw := fmt.Sprintf("title: Fixture\nlogsource: {category: test}\ndetection:\n  sel:\n    User%s: '%s'\n  condition: sel\n", tc.modifiers, tc.pattern)
			parsed := sigma.ExtractConditions(raw)
			if len(parsed.Errors) > 0 {
				t.Fatal(parsed.Errors)
			}
			node, err := faithfulSigma(parsed)
			if err != nil {
				t.Fatal(err)
			}
			event := map[string]any{"User": tc.event}
			if got := fixtureSigmaTruth(t, parsed.Expression, event); got != tc.want {
				t.Fatalf("independent token oracle got%t want%t", got, tc.want)
			}
			if got := fixtureTargetTruth(t, node, event, false); got != tc.want {
				t.Fatalf("restricted target regex got%t want%t", got, tc.want)
			}
		})
	}
}

func TestNativePCRETargetTruth(t *testing.T) {
	if _, err := exec.LookPath("pcre2grep"); err != nil {
		t.Skip("optional native target check requires pcre2grep; token and restricted-regex fixtures still run")
	}
	for _, tc := range []struct {
		pattern, event string
		want           bool
	}{
		{`a?b*c`, "A\nb\nc", true}, {`a?b*c`, "a😀b\nc", true}, {`a?b*c`, "a😀😀bc", false},
		{`literal\*\?end`, "literal*?end", true}, {`literal\*\?end`, "literalXXend", false},
	} {
		raw := fmt.Sprintf("title: Native fixture\nlogsource: {category: test}\ndetection:\n  sel:\n    User: '%s'\n  condition: sel\n", tc.pattern)
		node, err := faithfulSigma(sigma.ExtractConditions(raw))
		if err != nil {
			t.Fatal(err)
		}
		if got := fixtureTargetTruth(t, node, map[string]any{"User": tc.event}, true); got != tc.want {
			t.Errorf("PCRE pattern%q event%q got%t want%t", node.leaf.value, tc.event, got, tc.want)
		}
	}
}

func fixtureSigmaTruth(t *testing.T, node *sigma.Expression, event map[string]any) bool {
	t.Helper()
	switch node.Kind {
	case sigma.ExpressionNot:
		return !fixtureSigmaTruth(t, node.Children[0], event)
	case sigma.ExpressionAnd:
		for _, c := range node.Children {
			if !fixtureSigmaTruth(t, c, event) {
				return false
			}
		}
		return true
	case sigma.ExpressionOr:
		for _, c := range node.Children {
			if fixtureSigmaTruth(t, c, event) {
				return true
			}
		}
		return false
	case sigma.ExpressionCondition:
		c := node.Condition
		var hit bool
		if c.NumberText != "" {
			n, ok := event[c.Field].(int64)
			if !ok {
				t.Fatalf("fixture requires integer %s", c.Field)
			}
			r, ok := new(big.Rat).SetString(c.NumberText)
			if !ok {
				t.Fatal(c.NumberText)
			}
			cmp := new(big.Rat).SetInt64(n).Cmp(r)
			hit = fixtureComparison(t, c.Operator, cmp)
		} else {
			value, ok := event[c.Field].(string)
			if !ok {
				t.Fatalf("fixture requires string %s", c.Field)
			}
			values := []string{c.Value}
			if len(c.Alternatives) > 0 {
				values = c.Alternatives
			}
			for _, pattern := range values {
				subject := value
				if !c.CaseSensitive {
					subject = strings.ToLower(subject)
					pattern = strings.ToLower(pattern)
				}
				if c.WildcardValue != nil {
					hit = fixtureWildcard(c.WildcardValue.Tokens, []rune(value), c.CaseSensitive)
				} else {
					switch c.Operator {
					case "=":
						hit = subject == pattern
					case "contains":
						hit = strings.Contains(subject, pattern)
					case "startswith":
						hit = strings.HasPrefix(subject, pattern)
					case "endswith":
						hit = strings.HasSuffix(subject, pattern)
					case "matches":
						flags := ""
						if !c.CaseSensitive {
							flags += "i"
						}
						if c.Multiline {
							flags += "m"
						}
						if c.DotAll {
							flags += "s"
						}
						re, err := regexp.Compile("(?" + flags + ":" + c.Value + ")")
						if err != nil {
							t.Fatal(err)
						}
						hit = re.MatchString(value)
					default:
						t.Fatalf("unsupported fixture condition%+v", c)
					}
				}
				if hit {
					break
				}
			}
		}
		if c.Negated {
			hit = !hit
		}
		return hit
	default:
		t.Fatalf("unsupported fixture node%s", node.Kind)
	}
	return false
}
func fixtureComparison(t *testing.T, op string, cmp int) bool {
	t.Helper()
	switch op {
	case "=":
		return cmp == 0
	case ">":
		return cmp > 0
	case ">=":
		return cmp >= 0
	case "<":
		return cmp < 0
	case "<=":
		return cmp <= 0
	default:
		t.Fatalf("unsupported comparison%s", op)
	}
	return false
}
func fixtureWildcard(tokens []sigma.WildcardToken, text []rune, sensitive bool) bool {
	var walk func(int, int) bool
	walk = func(i, j int) bool {
		if i == len(tokens) {
			return j == len(text)
		}
		token := tokens[i]
		switch token.Kind {
		case "star":
			for end := j; end <= len(text); end++ {
				if walk(i+1, end) {
					return true
				}
			}
		case "any":
			return j < len(text) && walk(i+1, j+1)
		case "literal":
			literal := []rune(token.Value)
			if len(text)-j < len(literal) {
				return false
			}
			a, b := string(text[j:j+len(literal)]), token.Value
			if sensitive && a != b || !sensitive && !strings.EqualFold(a, b) {
				return false
			}
			return walk(i+1, j+len(literal))
		}
		return false
	}
	return walk(0, 0)
}
func fixtureTargetTruth(t *testing.T, node *faithfulNode, event map[string]any, native bool) bool {
	t.Helper()
	if node.kind != "leaf" {
		for _, c := range node.children {
			hit := fixtureTargetTruth(t, c, event, native)
			if node.kind == "and" && !hit {
				return false
			}
			if node.kind == "or" && hit {
				return true
			}
		}
		return node.kind == "and"
	}
	var hit bool
	if node.leaf.numeric {
		n := event[node.leaf.field].(int64)
		want, err := strconv.ParseInt(node.leaf.value, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		cmp := 0
		if n < want {
			cmp = -1
		} else if n > want {
			cmp = 1
		}
		hit = fixtureComparison(t, node.leaf.op, cmp)
	} else {
		value := event[node.leaf.field].(string)
		if native {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, "pcre2grep", "-M", "-u", "-q", "-e", node.leaf.value)
			cmd.Stdin = strings.NewReader(value)
			err := cmd.Run()
			if err == nil {
				hit = true
			} else if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 {
				t.Fatalf("native PCRE failed: %v", err)
			}
		} else {
			pattern := strings.TrimPrefix(node.leaf.value, `(*UTF)`)
			re, err := regexp.Compile(pattern)
			if err != nil {
				t.Fatal(err)
			}
			hit = re.MatchString(value)
		}
	}
	if node.negated {
		hit = !hit
	}
	return hit
}

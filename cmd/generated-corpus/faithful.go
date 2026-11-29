package main

import (
	"fmt"
	"math/big"
	"math/rand"
	"regexp"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"

	sigma "github.com/craftedsignal/sigma-parser"
	"gopkg.in/yaml.v3"

	spl "github.com/craftedsignal/spl-parser"
)

const faithfulLevel = "faithful_where_subset_v1"

var verificationMode = "faithful"
var faithfulField = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.]*$`)
var faithfulDecimal = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]+)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$`)

// The leaf's target is an explicit PCRE UTF predicate, or a bounded integer
// comparison. Keys retain exact field case, types and regex flags.
type faithfulLeaf struct {
	field, op, value string
	numeric          bool
}
type faithfulNode struct {
	kind     string
	leaf     faithfulLeaf
	negated  bool
	children []*faithfulNode
}

const sigmaModuleSum = "h1:X5D99gfbQpALgzHgGrTMnTz8R5h8PatCyZwE9N4JCwQ="

func checkSigmaDependency(info *debug.BuildInfo) error {
	if info != nil {
		for _, dep := range info.Deps {
			if dep.Path == "github.com/craftedsignal/sigma-parser" {
				if dep.Version == "v0.4.24" && dep.Sum == sigmaModuleSum && dep.Replace == nil {
					return nil
				}
				return fmt.Errorf("requires the checksum-pinned sigma-parser v0.4.24 module without replacements; use GOWORK=off")
			}
		}
	}
	return fmt.Errorf("compiled sigma-parser dependency identity is unavailable")
}

func faithfulQuote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`, "\t", `\t`).Replace(s) + `"`
}
func faithfulRegex(tokens []sigma.WildcardToken, sensitive bool) (string, error) {
	var b strings.Builder
	b.WriteString(`(*UTF)(?s`)
	if !sensitive {
		b.WriteByte('i')
	}
	b.WriteString(`:\A(?:`)
	for _, token := range tokens {
		switch token.Kind {
		case "literal":
			b.WriteString(regexp.QuoteMeta(token.Value))
		case "star", "any":
			if token.Value != "" {
				return "", fmt.Errorf("wildcard %s token cannot carry literal text", token.Kind)
			}
			if token.Kind == "star" {
				b.WriteString(`.*`)
			} else {
				b.WriteByte('.')
			}
		default:
			return "", fmt.Errorf("unknown wildcard token kind %q", token.Kind)
		}
	}
	b.WriteString(`)\z)`)
	return b.String(), nil
}
func sigmaEscapeLiteral(s string) string {
	return strings.NewReplacer(`\`, `\\`, `*`, `\*`, `?`, `\?`).Replace(s)
}
func ascii(s string) bool {
	for _, r := range s {
		if r > 127 || r == 0 {
			return false
		}
	}
	return true
}
func boundedInteger(s string) (string, error) {
	// Bound both coefficient work and powers before invoking arbitrary precision.
	if len(s) > 128 || !faithfulDecimal.MatchString(s) {
		return "", fmt.Errorf("numeric text is outside the bounded decimal subset")
	}
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		exponent, err := strconv.ParseInt(s[i+1:], 10, 16)
		if err != nil || exponent < -128 || exponent > 128 {
			return "", fmt.Errorf("numeric exponent is outside +/-128")
		}
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok || !r.IsInt() || !r.Num().IsInt64() {
		return "", fmt.Errorf("only exact integers within +/- (2^53-1) are supported")
	}
	n := r.Num().Int64()
	if n < -(1<<53-1) || n > 1<<53-1 {
		return "", fmt.Errorf("only exact integers within +/- (2^53-1) are supported")
	}
	return strconv.FormatInt(n, 10), nil
}

// Authored regex support is deliberately literal substring matching only.
// General PCRE/RE2 syntax, anchors and classes are not certified by this tool.
func literalRegex(pattern string, sensitive, multiline, dotall bool) (string, error) {
	if strings.HasPrefix(pattern, "(?") {
		end := strings.IndexByte(pattern, ')')
		if end < 3 {
			return "", fmt.Errorf("unsupported authored regex flags")
		}
		for _, flag := range pattern[2:end] {
			switch flag {
			case 'i':
				sensitive = false
			case 'm':
				multiline = true
			case 's':
				dotall = true
			default:
				return "", fmt.Errorf("unsupported authored regex flag %q", flag)
			}
		}
		pattern = pattern[end+1:]
	}
	var literal strings.Builder
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		if c == '\\' {
			i++
			if i >= len(pattern) || !strings.ContainsRune(`\.*+?()[]{}^$|`, rune(pattern[i])) {
				return "", fmt.Errorf("authored regex escapes outside literal subset")
			}
			literal.WriteByte(pattern[i])
			continue
		}
		if strings.ContainsRune(`.*+?()[]{}^$|`, rune(c)) {
			return "", fmt.Errorf("authored regex is not a proved literal substring")
		}
		literal.WriteByte(c)
	}
	if !ascii(literal.String()) {
		return "", fmt.Errorf("non-ASCII authored regex literal is outside the case-policy subset")
	}
	flags := ""
	if !sensitive {
		flags += "i"
	}
	if multiline {
		flags += "m"
	}
	if dotall {
		flags += "s"
	}
	return `(*UTF)(?` + flags + `:` + regexp.QuoteMeta(literal.String()) + `)`, nil
}
func (n *faithfulNode) signature() string {
	if n.kind == "leaf" {
		return fmt.Sprintf("%t:%q:%t:%q:%q", n.negated, n.leaf.field, n.leaf.numeric, n.leaf.op, n.leaf.value)
	}
	var children []string
	var collect func(*faithfulNode)
	collect = func(c *faithfulNode) {
		if c.kind == n.kind {
			for _, x := range c.children {
				collect(x)
			}
		} else {
			children = append(children, c.signature())
		}
	}
	for _, c := range n.children {
		collect(c)
	}
	sort.Strings(children)
	return n.kind + "(" + strings.Join(children, ",") + ")"
}
func (n *faithfulNode) target() string {
	if n.kind == "leaf" {
		body := ""
		if n.leaf.numeric {
			body = "'" + n.leaf.field + "'" + n.leaf.op + n.leaf.value
		} else {
			body = "match('" + n.leaf.field + "'," + faithfulQuote(n.leaf.value) + ")"
		}
		if n.negated {
			return "NOT (" + body + ")"
		}
		return body
	}
	parts := make([]string, 0, len(n.children))
	for _, c := range n.children {
		parts = append(parts, c.target())
	}
	return "(" + strings.Join(parts, " "+strings.ToUpper(n.kind)+" ") + ")"
}
func faithfulSPL(result *spl.ParseResult, known map[string]faithfulLeaf) (*faithfulNode, error) {
	if result == nil || len(result.Errors) > 0 {
		return nil, fmt.Errorf("SPL parse did not succeed")
	}
	if result.ExpressionIncomplete || result.Dataflow == nil || len(result.Dataflow.Stages) != 1 || result.Dataflow.Stages[0].Command != "where" || len(result.Joins)+len(result.Subsearches) != 0 {
		return nil, fmt.Errorf("faithful mode requires one complete WHERE filter without pipelines or subqueries")
	}
	var walk func(*spl.ConditionExpression) (*faithfulNode, error)
	walk = func(expr *spl.ConditionExpression) (*faithfulNode, error) {
		if expr == nil {
			if len(result.Conditions) != 1 {
				return nil, fmt.Errorf("missing complete Boolean expression")
			}
			expr = &spl.ConditionExpression{Operator: spl.BooleanCondition, ConditionIndex: 0}
		}
		if expr.Operator == spl.BooleanCondition {
			if expr.ConditionIndex < 0 || expr.ConditionIndex >= len(result.Conditions) {
				return nil, fmt.Errorf("invalid condition reference")
			}
			return faithfulSPLCondition(result.Conditions[expr.ConditionIndex], known)
		}
		if expr.Operator != spl.BooleanAnd && expr.Operator != spl.BooleanOr {
			return nil, fmt.Errorf("opaque/scalar predicates are outside the faithful subset")
		}
		node := &faithfulNode{kind: string(expr.Operator)}
		for _, child := range expr.Children {
			c, err := walk(child)
			if err != nil {
				return nil, err
			}
			node.children = append(node.children, c)
		}
		return node, nil
	}
	return walk(result.Expression)
}
func faithfulSPLCondition(c spl.Condition, known map[string]faithfulLeaf) (*faithfulNode, error) {
	if c.Context != spl.PredicateEval || c.LHS == nil || c.LHS.Kind != spl.OperandField || c.RHS == nil || c.ValueReference != "" || !faithfulField.MatchString(c.Field) {
		return nil, fmt.Errorf("only direct named eval fields with typed literal operands are supported")
	}
	// In eval/WHERE, a period is an operator unless a field name is
	// explicitly single-quoted. The parser preserves that authored role in
	// LHS.Source even though both forms share the compatibility Field value.
	if strings.Contains(c.Field, ".") && c.LHS.Source != "'"+c.Field+"'" {
		return nil, fmt.Errorf("unquoted dotted eval field %q is outside the direct-field subset", c.Field)
	}
	op := c.Operator
	neg := c.Negated
	if op == "!=" {
		op = "="
		neg = !neg
	}
	if op == "==" {
		op = "="
	}
	operands := []spl.Operand{*c.RHS}
	if c.RHS.Kind == spl.OperandList {
		operands = c.RHS.Items
		if op == "in" {
			op = "="
		}
	}
	if len(operands) == 0 {
		return nil, fmt.Errorf("empty operand list")
	}
	var nodes []*faithfulNode
	for _, operand := range operands {
		leaf := faithfulLeaf{field: c.Field, op: op}
		switch operand.Kind {
		case spl.OperandNumber:
			if op != "=" && op != "<" && op != ">" && op != "<=" && op != ">=" {
				return nil, fmt.Errorf("unsupported numeric operator %q", op)
			}
			value, err := boundedInteger(operand.Value)
			if err != nil {
				return nil, err
			}
			leaf.numeric = true
			leaf.value = value
		case spl.OperandString:
			if !ascii(operand.Value) {
				return nil, fmt.Errorf("non-ASCII authored strings are outside the case-policy subset")
			}
			leaf.op = "matches"
			switch op {
			case "=":
				value, err := faithfulRegex([]sigma.WildcardToken{{Kind: "literal", Value: operand.Value}}, true)
				if err != nil {
					return nil, err
				}
				leaf.value = value
			case "like":
				if strings.Contains(operand.Value, `\`) {
					return nil, fmt.Errorf("LIKE backslash escapes are outside the proved subset")
				}
				var tokens []sigma.WildcardToken
				for _, r := range operand.Value {
					switch r {
					case '%':
						tokens = append(tokens, sigma.WildcardToken{Kind: "star"})
					case '_':
						tokens = append(tokens, sigma.WildcardToken{Kind: "any"})
					default:
						tokens = append(tokens, sigma.WildcardToken{Kind: "literal", Value: string(r)})
					}
				}
				value, err := faithfulRegex(tokens, true)
				if err != nil {
					return nil, err
				}
				leaf.value = value
			case "matches":
				if k, ok := known[c.Field+"\x00"+operand.Value]; ok {
					leaf = k
				} else {
					value, err := literalRegex(operand.Value, true, false, false)
					if err != nil {
						return nil, err
					}
					leaf.value = value
				}
			default:
				return nil, fmt.Errorf("unsupported string operator %q", op)
			}
		default:
			return nil, fmt.Errorf("field references, nulls and unresolved operands are excluded")
		}
		nodes = append(nodes, &faithfulNode{kind: "leaf", leaf: leaf, negated: neg})
	}
	if len(nodes) == 1 {
		return nodes[0], nil
	}
	kind := "or"
	if neg {
		kind = "and"
	}
	return &faithfulNode{kind: kind, children: nodes}, nil
}
func faithfulSigma(result *sigma.ParseResult) (*faithfulNode, error) {
	if result == nil || len(result.Errors) > 0 || result.Expression == nil {
		return nil, fmt.Errorf("sigma did not produce a complete expression")
	}
	var walk func(*sigma.Expression, bool) (*faithfulNode, error)
	walk = func(expr *sigma.Expression, neg bool) (*faithfulNode, error) {
		if expr.Kind == sigma.ExpressionNot {
			if len(expr.Children) != 1 {
				return nil, fmt.Errorf("invalid NOT")
			}
			return walk(expr.Children[0], !neg)
		}
		if expr.Kind == sigma.ExpressionCondition {
			if expr.Condition == nil {
				return nil, fmt.Errorf("missing condition")
			}
			return faithfulSigmaCondition(*expr.Condition, neg)
		}
		if expr.Kind != sigma.ExpressionAnd && expr.Kind != sigma.ExpressionOr {
			return nil, fmt.Errorf("sigma threshold or unknown Boolean node is excluded")
		}
		kind := string(expr.Kind)
		if neg {
			if kind == "and" {
				kind = "or"
			} else {
				kind = "and"
			}
		}
		node := &faithfulNode{kind: kind}
		for _, child := range expr.Children {
			c, err := walk(child, neg)
			if err != nil {
				return nil, err
			}
			node.children = append(node.children, c)
		}
		return node, nil
	}
	return walk(result.Expression, false)
}
func faithfulSigmaCondition(c sigma.Condition, neg bool) (*faithfulNode, error) {
	if !faithfulField.MatchString(c.Field) || c.RequiresExpansion || c.ValueReference != "" || c.BinaryValue != nil || c.NullTest || c.BoolValue != "" || c.DatePart != "" {
		return nil, fmt.Errorf("sigma expansion, reference, binary, null, Boolean or date semantics are excluded")
	}
	if len(c.Alternatives) > 0 {
		copy := c
		copy.Alternatives = nil
		kind := "or"
		if neg != c.Negated {
			kind = "and"
		}
		node := &faithfulNode{kind: kind}
		for _, value := range c.Alternatives {
			copy.Value = value
			child, err := faithfulSigmaCondition(copy, neg)
			if err != nil {
				return nil, err
			}
			node.children = append(node.children, child)
		}
		return node, nil
	}
	leaf := faithfulLeaf{field: c.Field, op: c.Operator}
	if c.NumberText != "" {
		if c.Operator != "=" && c.Operator != "<" && c.Operator != ">" && c.Operator != "<=" && c.Operator != ">=" {
			return nil, fmt.Errorf("unsupported numeric operator %q", c.Operator)
		}
		value, err := boundedInteger(c.NumberText)
		if err != nil {
			return nil, err
		}
		leaf.numeric = true
		leaf.value = value
	} else {
		leaf.op = "matches"
		if c.WildcardValue != nil {
			for _, token := range c.WildcardValue.Tokens {
				if token.Kind != "literal" && token.Kind != "star" && token.Kind != "any" {
					return nil, fmt.Errorf("unknown wildcard token")
				}
				if !ascii(token.Value) {
					return nil, fmt.Errorf("non-ASCII case policy is excluded")
				}
			}
			value, err := faithfulRegex(c.WildcardValue.Tokens, c.CaseSensitive)
			if err != nil {
				return nil, err
			}
			leaf.value = value
		} else {
			if !ascii(c.Value) {
				return nil, fmt.Errorf("non-ASCII case policy is excluded")
			}
			tokens := []sigma.WildcardToken{{Kind: "literal", Value: c.Value}}
			switch c.Operator {
			case "=":
			case "contains":
				tokens = append([]sigma.WildcardToken{{Kind: "star"}}, append(tokens, sigma.WildcardToken{Kind: "star"})...)
			case "startswith":
				tokens = append(tokens, sigma.WildcardToken{Kind: "star"})
			case "endswith":
				tokens = append([]sigma.WildcardToken{{Kind: "star"}}, tokens...)
			case "matches":
				value, err := literalRegex(c.Value, c.CaseSensitive, c.Multiline, c.DotAll)
				if err != nil {
					return nil, err
				}
				leaf.value = value
			default:
				return nil, fmt.Errorf("unsupported Sigma operator %q", c.Operator)
			}
			if leaf.value == "" {
				value, err := faithfulRegex(tokens, c.CaseSensitive)
				if err != nil {
					return nil, err
				}
				leaf.value = value
			}
		}
	}
	return &faithfulNode{kind: "leaf", leaf: leaf, negated: neg != c.Negated}, nil
}

// Emit each source predicate separately and preserve its Boolean tree, rather
// than attempting to reconstruct grouping from legacy LogicalOp fields.
func faithfulYAML(result *spl.ParseResult) (string, error) {
	detection := make(map[string]any)
	next := 0
	var walk func(*spl.ConditionExpression) (string, error)
	walk = func(expr *spl.ConditionExpression) (string, error) {
		if expr == nil {
			expr = &spl.ConditionExpression{Operator: spl.BooleanCondition, ConditionIndex: 0}
		}
		if expr.Operator != spl.BooleanCondition {
			parts := []string{}
			for _, child := range expr.Children {
				part, err := walk(child)
				if err != nil {
					return "", err
				}
				parts = append(parts, part)
			}
			return "(" + strings.Join(parts, " "+string(expr.Operator)+" ") + ")", nil
		}
		c := result.Conditions[expr.ConditionIndex]
		name := fmt.Sprintf("selection_%06d", next)
		next++
		op := c.Operator
		neg := c.Negated
		if op == "!=" {
			op = "="
			neg = !neg
		}
		key := c.Field
		operands := []spl.Operand{*c.RHS}
		if c.RHS.Kind == spl.OperandList {
			operands = c.RHS.Items
			if op == "in" {
				op = "="
			}
		}
		values := []any{}
		for _, operand := range operands {
			if operand.Kind == spl.OperandNumber {
				canonical, _ := boundedInteger(operand.Value)
				n, _ := strconv.ParseInt(canonical, 10, 64)
				values = append(values, n)
			} else {
				value := sigmaEscapeLiteral(operand.Value)
				if op == "matches" {
					value = operand.Value
				}
				if op == "like" {
					value = strings.NewReplacer("%", "*", "_", "?").Replace(value)
				}
				values = append(values, value)
			}
		}
		if c.RHS.Kind == spl.OperandString && op != "matches" {
			key += "|cased"
		}
		// Lists are admitted only when all members have the same operand kind.
		if c.RHS.Kind == spl.OperandList && operands[0].Kind == spl.OperandString && op != "matches" {
			key += "|cased"
		}
		switch op {
		case ">":
			key += "|gt"
		case ">=":
			key += "|gte"
		case "<":
			key += "|lt"
		case "<=":
			key += "|lte"
		case "matches":
			key += "|re"
			// Each regex alternative already retains its authored source.
		}
		value := values[0]
		if len(values) > 1 {
			value = values
		}
		detection[name] = map[string]any{key: value}
		if neg {
			name = "not " + name
		}
		return name, nil
	}
	condition, err := walk(result.Expression)
	if err != nil {
		return "", err
	}
	detection["condition"] = condition
	data, err := yaml.Marshal(sigmaRule{Title: "Faithful WHERE subset", Status: "test", Logsource: sigmaLogsource{Category: "test"}, Detection: detection})
	return string(data), err
}
func faithfulProcess(id int64, query string) runResult {
	out := runResult{ID: id, Query: query}
	exclude := func(err error) runResult {
		out.Failure = &failure{Stage: "semantic_exclusion", Reason: err.Error()}
		return out
	}
	parsed := spl.ExtractConditions(query)
	if parsed == nil || len(parsed.Errors) > 0 {
		out.Failure = &failure{Stage: "spl_parse", Reason: "SPL parsing failed"}
		if parsed != nil {
			out.Failure.Errors = parsed.Errors
		}
		return out
	}
	before, err := faithfulSPL(parsed, nil)
	if err != nil {
		return exclude(err)
	}
	// A mixed-type IN list would require multiple separately typed selectors.
	for _, c := range parsed.Conditions {
		if c.RHS.Kind == spl.OperandList {
			for _, item := range c.RHS.Items {
				if item.Kind != c.RHS.Items[0].Kind {
					return exclude(fmt.Errorf("mixed-type IN lists are excluded"))
				}
			}
		}
	}
	text, err := faithfulYAML(parsed)
	if err != nil {
		return exclude(err)
	}
	out.SigmaYAML = text
	sig := sigma.ExtractConditions(text)
	after, err := faithfulSigma(sig)
	if err != nil {
		return exclude(err)
	}
	if before.signature() != after.signature() {
		out.Failure = &failure{Stage: "sigma_mismatch", Reason: "typed Boolean predicate trees differ", Expected: []string{before.signature()}, Actual: []string{after.signature()}}
		return out
	}
	out.BackSPL = "| where " + after.target()
	known := map[string]faithfulLeaf{}
	var collect func(*faithfulNode)
	collect = func(n *faithfulNode) {
		if n.kind == "leaf" && !n.leaf.numeric {
			known[n.leaf.field+"\x00"+n.leaf.value] = n.leaf
		}
		for _, child := range n.children {
			collect(child)
		}
	}
	collect(after)
	back, err := faithfulSPL(spl.ExtractConditions(out.BackSPL), known)
	if err != nil {
		out.Failure = &failure{Stage: "back_spl_parse", Reason: err.Error()}
		return out
	}
	if after.signature() != back.signature() {
		out.Failure = &failure{Stage: "back_spl_mismatch", Reason: "back-converted typed Boolean tree differs", Expected: []string{after.signature()}, Actual: []string{back.signature()}}
		return out
	}
	out.Entry = &queryEntry{Source: "generated_spl_sigma_faithful_subset", Name: fmt.Sprintf("generated_%09d", id), Query: query, VerificationLevel: faithfulLevel}
	out.Verification = &verification{Level: faithfulLevel, ParserConditions: len(parsed.Conditions), SigmaConditions: len(sig.Conditions), BackConditions: len(spl.ExtractConditions(out.BackSPL).Conditions)}
	return out
}
func generateFaithfulCase(seed, id int64) generatedCase {
	caseSeed := seedForCase(seed, id)
	if seed < 0 {
		caseSeed = (cryptoSemanticPicker{}).Int63()
	}
	rng := rand.New(rand.NewSource(caseSeed))
	var expr func(int) string
	expr = func(depth int) string {
		if depth == 0 || rng.Intn(3) == 0 {
			switch rng.Intn(3) {
			case 0:
				return "User=" + faithfulQuote([]string{"Admin", "a*b?c", "a_b%", `C:\Temp\"file"`}[rng.Intn(4)])
			case 1:
				return "like(message," + faithfulQuote([]string{"a_b%", "%Error%", "a*b%", "%?end"}[rng.Intn(4)]) + ")"
			default:
				return fmt.Sprintf("bytes%s%d", []string{"=", ">", "<="}[rng.Intn(3)], rng.Intn(1000))
			}
		}
		left, right := expr(depth-1), expr(depth-1)
		op := []string{" AND ", " OR "}[rng.Intn(2)]
		body := "(" + left + op + right + ")"
		if rng.Intn(4) == 0 {
			body = "NOT " + body
		}
		return body
	}
	return generatedCase{ID: id, Seed: caseSeed, Query: "| where " + expr(1+rng.Intn(3))}
}

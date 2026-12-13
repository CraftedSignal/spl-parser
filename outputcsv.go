package spl

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/antlr4-go/antlr/v4"
)

type outputcsvAnalysis struct {
	status                      string
	mode                        string
	filenameStart, filenameStop int
	filenameValue               string
	filenameQuoted              bool
	owned                       [][2]int
	children                    []*SubsearchContext
}

func cachedOutputcsv(stage IPipelineStageContext) *outputcsvAnalysis {
	ctx, ok := stage.(*PipelineStageContext)
	if !ok {
		return nil
	}
	if stream, ok := ctx.GetParser().GetTokenStream().(*budgetTokenStream); ok {
		return stream.outputcsv[ctx]
	}
	return nil
}

func outputcsvOwnsNode(node antlr.Tree, budget *parseBudget) bool {
	for node != nil {
		budget.step()
		if stage, ok := node.(IPipelineStageContext); ok {
			return cachedOutputcsv(stage) != nil
		}
		if _, ok := node.(ISubsearchContext); ok {
			return false
		}
		node = node.GetParent()
	}
	return false
}

func analyzeOutputcsvStage(p *SPLParser, stage *PipelineStageContext) {
	query, ok := stage.GetParent().(IQueryContext)
	if !ok {
		return
	}
	var budget *parseBudget
	stream, bounded := p.GetTokenStream().(*budgetTokenStream)
	if bounded {
		budget = stream.budget
	}
	if search := stage.SearchCommand(); search != nil {
		if search.SEARCH() != nil || search.SearchExpression() == nil {
			return
		}
		terms := search.SearchExpression().AllSearchTerm()
		if len(terms) == 0 || terms[0].BareWord() == nil || !strings.EqualFold(terms[0].BareWord().GetText(), "outputcsv") {
			return
		}
	} else if generic := stage.GenericCommand(); generic == nil || generic.IDENTIFIER() == nil || !strings.EqualFold(generic.IDENTIFIER().GetText(), "outputcsv") {
		return
	}
	first := query.GetChildCount() > 0 && query.GetChild(0) == stage
	_, child := query.GetParent().(*SubsearchContext)
	if bounded && stream.reparsedChild {
		if _, root := query.GetParent().(*RootContext); root {
			child = true
		}
	}
	if first && !child {
		return
	}
	a := &outputcsvAnalysis{status: "valid", mode: "xml"}
	if bounded {
		if stream.outputcsv == nil {
			budget.step()
			stream.outputcsv = make(map[*PipelineStageContext]*outputcsvAnalysis)
		}
		budget.reserveOutput(1)
		stream.outputcsv[stage] = a
	}
	fail := func() { a.status = "invalid"; nativeCommandError(p, "invalid outputcsv arguments", stage.GetStart()) }
	start := stage.GetStart().GetStart()
	stop := p.GetTokenStream().LT(-1).GetStop()
	// Include a native-unconsumed suffix up to this query's next delimiter.
	for i := 1; ; i++ {
		// CommonTokenStream.LT walks from the current token on every call.
		// Charge that traversal as well as the token inspected.
		for n := 0; n < i; n++ {
			budget.step()
		}
		tok := p.GetTokenStream().LT(i)
		if tok.GetTokenType() == antlr.TokenEOF || tok.GetTokenType() == SPLParserPIPE || tok.GetTokenType() == SPLParserRBRACKET {
			break
		}
		stop = tok.GetStop()
	}
	if stop < start {
		fail()
		return
	}
	for i := start; i <= stop; i++ {
		budget.step()
	}
	// Acquire syntax ownership before validating any argument. Descendant
	// subsearches are independently parsed queries and must remain visible.
	var collect func(antlr.Tree)
	collect = func(node antlr.Tree) {
		budget.step()
		if sub, ok := node.(*SubsearchContext); ok {
			budget.reserveOutput(1)
			a.children = append(a.children, sub)
			return
		}
		for i := 0; i < node.GetChildCount(); i++ {
			collect(node.GetChild(i))
		}
	}
	collect(stage)
	cursor := stage.GetStart().GetStop() + 1
	for _, child := range a.children {
		budget.step()
		if child.GetStart() == nil || child.GetStop() == nil {
			panic(budgetAbort{fmt.Errorf("outputcsv child source association failed")})
		}
		first, last := child.GetStart().GetStart(), child.GetStop().GetStop()
		if first < cursor || last < first || last > stop {
			panic(budgetAbort{fmt.Errorf("outputcsv child source association failed")})
		}
		if cursor < first {
			budget.reserveOutput(1)
			a.owned = append(a.owned, [2]int{cursor, first - 1})
		}
		cursor = last + 1
	}
	if cursor <= stop {
		budget.reserveOutput(1)
		a.owned = append(a.owned, [2]int{cursor, stop})
	}
	raw := []rune(stage.GetStart().GetInputStream().GetText(start, stop))
	at := len([]rune(stage.GetStart().GetText()))
	seen := map[string]bool{}
	for at < len(raw) {
		budget.step()
		for at < len(raw) && unicode.IsSpace(raw[at]) {
			budget.step()
			at++
		}
		if at == len(raw) {
			break
		}
		from := at
		if raw[at] == '[' {
			depth := 0
			quote := rune(0)
			escaped := false
			for at < len(raw) {
				budget.step()
				c := raw[at]
				at++
				if quote != 0 {
					if escaped {
						escaped = false
					} else if c == '\\' {
						escaped = true
					} else if c == quote {
						quote = 0
					}
					continue
				}
				if c == '"' || c == '\'' {
					quote = c
					continue
				}
				if c == '[' {
					depth++
				}
				if c == ']' {
					depth--
					if depth == 0 {
						break
					}
				}
			}
			if depth != 0 || a.mode != "xml" {
				fail()
				return
			}
			a.mode = "dynamic"
			continue
		}
		quote := rune(0)
		escaped := false
		for at < len(raw) {
			budget.step()
			c := raw[at]
			if quote == 0 && unicode.IsSpace(c) {
				break
			}
			at++
			if quote != 0 {
				if escaped {
					escaped = false
				} else if c == '\\' {
					escaped = true
				} else if c == quote {
					quote = 0
				}
				continue
			}
			if c == '"' || c == '\'' {
				quote = c
			}
		}
		if quote != 0 {
			fail()
			return
		}
		text := string(raw[from:at])
		// SPL permits whitespace around an option's equals sign.
		if !strings.HasPrefix(text, `"`) && !strings.HasPrefix(text, "'") {
			next := at
			for next < len(raw) && unicode.IsSpace(raw[next]) {
				budget.step()
				next++
			}
			if !strings.Contains(text, "=") && next < len(raw) && raw[next] == '=' {
				text += "="
				at = next + 1
			}
			if strings.HasSuffix(text, "=") {
				for at < len(raw) && unicode.IsSpace(raw[at]) {
					budget.step()
					at++
				}
				valueStart := at
				for at < len(raw) && !unicode.IsSpace(raw[at]) {
					budget.step()
					at++
				}
				text += string(raw[valueStart:at])
			}
		}
		if strings.Contains(text, "`") {
			a.status = "unresolved"
			continue
		}
		if eq := strings.IndexByte(text, '='); eq >= 0 && !strings.HasPrefix(text, `"`) && !strings.HasPrefix(text, "'") {
			name, value := strings.ToLower(text[:eq]), strings.ToLower(text[eq+1:])
			switch name {
			case "append", "create_empty", "override_if_empty", "dispatch", "usexml", "singlefile":
			default:
				a.status = "unresolved"
				continue
			}
			if seen[name] {
				a.status = "unresolved"
			}
			seen[name] = true
			switch value {
			case "true", "t", "yes", "1", "false", "f", "no", "0":
			default:
				if strings.HasPrefix(value, `"`) || strings.HasPrefix(value, "'") {
					a.status = "unresolved"
					continue
				}
				fail()
				return
			}
			continue
		}
		if a.mode != "xml" {
			fail()
			return
		}
		// A filename is one complete token, not concatenated quote fragments.
		if strings.ContainsAny(text, "\"'") {
			valid := len(text) >= 2 && (text[0] == '"' || text[0] == '\'')
			if valid {
				quote := text[0]
				closeAt := -1
				escaped := false
				for i := 1; i < len(text); i++ {
					budget.step()
					if escaped {
						escaped = false
						continue
					}
					if text[i] == '\\' {
						escaped = true
						continue
					}
					if text[i] == quote {
						closeAt = i
						break
					}
				}
				valid = closeAt == len(text)-1
			}
			if !valid {
				a.status = "unresolved"
				continue
			}
		}
		decoded := text
		if len(decoded) >= 2 && (decoded[0] == '"' || decoded[0] == '\'') {
			decoded = decodeSPLQuotedOperand(decoded[1 : len(decoded)-1])
		}
		a.filenameValue = decoded
		a.filenameQuoted = len(text) >= 2 && (text[0] == '"' || text[0] == '\'')
		if strings.ContainsAny(decoded, "/\\") {
			fail()
			return
		}
		a.mode = "static"
		a.filenameStart = start + from
		a.filenameStop = start + at - 1
	}
}

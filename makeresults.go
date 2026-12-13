package spl

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/antlr4-go/antlr/v4"
)

// makeresultsAnalysis is immutable after the native stage action completes.
// A nil cache entry denotes a real search or another command.
type makeresultsAnalysis struct {
	mode          string
	fields        []string
	schemaUnknown bool
	invalid       bool
}

func nativeCommandError(p *SPLParser, message string, token antlr.Token) {
	if stream, ok := p.GetTokenStream().(*budgetTokenStream); ok {
		stream.authoritativeCommandError = true
	}
	p.NotifyErrorListeners(message, token, nil)
}

func cachedMakeresults(stage IPipelineStageContext) *makeresultsAnalysis {
	ctx, ok := stage.(*PipelineStageContext)
	if !ok {
		return nil
	}
	if stream, ok := ctx.GetParser().GetTokenStream().(*budgetTokenStream); ok {
		return stream.makeresults[ctx]
	}
	return nil
}

func analyzeMakeresultsStage(p *SPLParser, stage *PipelineStageContext) {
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
		if len(terms) == 0 || terms[0].BareWord() == nil || !strings.EqualFold(terms[0].BareWord().GetText(), "makeresults") {
			return
		}
	} else if generic := stage.GenericCommand(); generic == nil || generic.IDENTIFIER() == nil || !strings.EqualFold(generic.IDENTIFIER().GetText(), "makeresults") {
		return
	}
	first := query.GetChildCount() > 0 && query.GetChild(0) == stage
	child := false
	if _, nested := query.GetParent().(*SubsearchContext); nested {
		child = true
	}
	if bounded && stream.reparsedChild && query.GetParent() != nil {
		if _, root := query.GetParent().(*RootContext); root {
			child = true
		}
	}
	// An unpiped root initial word is an implicit search, even if it spells a command.
	if first && !child {
		return
	}
	analysis := &makeresultsAnalysis{mode: "default", fields: []string{"_time"}}
	if bounded {
		if stream.makeresults == nil {
			budget.step()
			stream.makeresults = make(map[*PipelineStageContext]*makeresultsAnalysis)
		}
		budget.reserveOutput(1)
		stream.makeresults[stage] = analysis
	}
	fail := func(message string) {
		analysis.invalid = true
		analysis.fields = nil
		nativeCommandError(p, message, stage.GetStart())
	}
	// Check only the first two children: optional pipe followed by stage zero.
	if !first && (query.GetChildCount() < 2 || query.GetChild(1) != stage) {
		fail("makeresults must be the first command in its query")
		return
	}
	stop := p.GetTokenStream().LT(-1)
	for i := stage.GetStart().GetStart(); i <= stop.GetStop(); i++ {
		budget.step()
	}
	source := stage.GetStart().GetInputStream().GetText(stage.GetStart().GetStart(), stop.GetStop())
	// Macro expansion can change both options and field names. Keep the
	// source recognized but withhold its schema rather than rejecting expansion.
	for i := stage.GetStart().GetTokenIndex(); i <= stop.GetTokenIndex(); i++ {
		token := p.GetTokenStream().Get(i)
		if token.GetTokenType() == SPLParserMACRO {
			analysis.fields = nil
			analysis.schemaUnknown = true
			return
		}
	}
	options, valid := scanMakeresultsOptions(source, budget)
	if !valid {
		fail("invalid makeresults options")
		return
	}
	values := make(map[string]string)
	seen := make(map[string]bool)
	ambiguousPayload := false
	for _, option := range options {
		budget.step()
		name, value := option[0], option[1]
		if seen[name] && name != "splunk_server_group" {
			analysis.schemaUnknown = true
			if name == "format" || name == "data" {
				ambiguousPayload = true
			}
		}
		seen[name] = true
		values[name] = value
		switch name {
		case "annotate", "count", "splunk_server", "splunk_server_group", "format", "data":
		default:
			analysis.schemaUnknown = true
		}
	}
	if seen["format"] || seen["data"] {
		analysis.fields = nil
		analysis.schemaUnknown = true
		analysis.mode = values["format"]
		if !seen["format"] || !seen["data"] {
			fail("makeresults format and data must be supplied together")
			return
		}
		if ambiguousPayload {
			return
		}
		var fields []string
		var err error
		// Precharge decoder work before standard-library allocations, including
		// long scalar tokens, then check cancellation during and after decoding.
		payload := values["data"]
		for range len(payload) {
			budget.step()
		}
		switch analysis.mode {
		case "csv":
			fields, err = makeresultsCSVFields(payload, budget)
		case "json":
			fields, err = makeresultsJSONFields(payload, budget)
		default:
			fail("makeresults format must be csv or json")
			return
		}
		budget.check()
		if err != nil {
			fail("invalid makeresults " + analysis.mode + " data: " + err.Error())
			return
		}
		analysis.fields = fields
		return
	}
	if value, exists := values["annotate"]; exists {
		switch strings.ToLower(value) {
		case "true":
			analysis.mode = "annotated"
			analysis.fields = []string{"_raw", "_time", "host", "source", "sourcetype", "splunk_server", "splunk_server_group"}
		case "false":
		default:
			fail("makeresults annotate must be true or false")
			return
		}
	}
	if count, exists := values["count"]; exists && !statsOptionNonnegativeInteger(count) {
		fail("invalid makeresults count")
		return
	}
	// Duplicate or unknown options have unverified schema, so no default schema
	// is advertised as authoritative for them.
	if analysis.schemaUnknown {
		analysis.fields = nil
	}

}

// Scan actual option boundaries, preserving quoted contents without portable
// predicate normalization (which strips semicolons and repeated quote layers).
func scanMakeresultsOptions(source string, budget *parseBudget) ([][2]string, bool) {
	at := len("makeresults")
	var options [][2]string
	for at < len(source) {
		for at < len(source) && unicode.IsSpace(rune(source[at])) {
			budget.step()
			at++
		}
		if at == len(source) {
			break
		}
		start := at
		for at < len(source) && (source[at] >= 'a' && source[at] <= 'z' || source[at] >= 'A' && source[at] <= 'Z' || source[at] == '_') {
			budget.step()
			at++
		}
		if at == start {
			return nil, false
		}
		name := strings.ToLower(source[start:at])
		for at < len(source) && unicode.IsSpace(rune(source[at])) {
			budget.step()
			at++
		}
		if at == len(source) || source[at] != '=' {
			return nil, false
		}
		at++
		for at < len(source) && unicode.IsSpace(rune(source[at])) {
			budget.step()
			at++
		}
		if at == len(source) {
			return nil, false
		}
		start = at
		value := ""
		if source[at] == '"' {
			at++
			for at < len(source) {
				budget.step()
				if source[at] == '\\' {
					at += 2
					continue
				}
				if source[at] == '"' {
					break
				}
				at++
			}
			if at >= len(source) {
				return nil, false
			}
			value = decodeSPLQuotedOperand(source[start+1 : at])
			at++
			if at < len(source) && !unicode.IsSpace(rune(source[at])) {
				return nil, false
			}
		} else {
			for at < len(source) && !unicode.IsSpace(rune(source[at])) {
				budget.step()
				at++
			}
			value = source[start:at]
		}
		budget.reserveOutput(1)
		options = append(options, [2]string{name, value})
	}
	return options, true
}

// Resolve the nearest owning stage without crossing a child-query boundary.
func makeresultsOwnsNode(node antlr.Tree, budget *parseBudget) bool {
	for node != nil {
		budget.step()
		if stage, ok := node.(IPipelineStageContext); ok {
			return cachedMakeresults(stage) != nil
		}
		if _, child := node.(ISubsearchContext); child {
			return false
		}
		node = node.GetParent()
	}
	return false
}

func makeresultsCSVFields(payload string, budget *parseBudget) ([]string, error) {
	reader := csv.NewReader(strings.NewReader(payload))
	reader.FieldsPerRecord = -1 // Width rules are vendor schema semantics.
	header, err := reader.Read()
	if err == io.EOF {
		return nil, io.ErrUnexpectedEOF
	}
	if err != nil {
		return nil, err
	}
	// Only the documented unquoted header dialect establishes names here.
	// A single ASCII separator space is supported; other trimming and quoted
	// header dialects remain unverified. Payload rows are still validated fully.
	// InputOffset covers the record actually consumed by encoding/csv,
	// including skipped blank lines and any quoted multiline header. Raw line
	// zero can be unrelated to the decoded header and cannot grant authority.
	headerSource := payload[:reader.InputOffset()]
	for range len(headerSource) {
		budget.step()
	}
	headerLine, _ := reader.FieldPos(0)
	// The vendor identifies physical line one as the schema. Skipping leading
	// lines is a Go CSV reader behavior, not certified source ownership.
	unverifiedHeader := headerLine != 1 || strings.ContainsRune(headerSource, '"')
	for i, name := range header {
		if i > 0 && strings.HasPrefix(name, " ") && !strings.HasPrefix(name, "  ") && strings.TrimSpace(name[1:]) == name[1:] {
			header[i] = name[1:]
		}
	}
	counts := make(map[string]int)
	for _, name := range header {
		budget.step()
		counts[name]++
	}
	var fields []string
	for _, name := range header {
		budget.step()
		// Whitespace, empty and duplicate header interpretation is not specified.
		if unverifiedHeader || name == "" || strings.TrimSpace(name) != name || counts[name] != 1 {
			continue
		}
		budget.reserveOutput(1)
		fields = append(fields, name)
	}
	for {
		budget.step()
		_, err = reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	return fields, nil
}

func makeresultsJSONFields(payload string, budget *parseBudget) ([]string, error) {
	decoder := json.NewDecoder(strings.NewReader(payload))
	decoder.UseNumber()
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	if token != json.Delim('[') {
		return nil, fmt.Errorf("expected an array of objects")
	}
	seen := make(map[string]bool)
	var fields []string
	for decoder.More() {
		budget.step()
		token, err = decoder.Token()
		if err != nil {
			return nil, err
		}
		if token != json.Delim('{') {
			return nil, fmt.Errorf("expected an object")
		}
		for decoder.More() {
			budget.step()
			keyStart := decoder.InputOffset()
			token, err = decoder.Token()
			if err != nil {
				return nil, err
			}
			name, ok := token.(string)
			if !ok {
				return nil, fmt.Errorf("expected an object key")
			}
			decoderKeyEnd := decoder.InputOffset()
			if err = skipMakeresultsJSONValue(decoder, budget, 2); err != nil {
				return nil, err
			}
			if name != "" && validMakeresultsJSONName(payload[keyStart:decoderKeyEnd]) && !seen[name] {
				budget.reserveOutput(1)
				seen[name] = true
				fields = append(fields, name)
			}
		}
		if _, err = decoder.Token(); err != nil {
			return nil, err
		}
	}
	if _, err = decoder.Token(); err != nil {
		return nil, err
	}
	if _, err = decoder.Token(); err != io.EOF {
		if err == nil {
			err = fmt.Errorf("unexpected trailing JSON value")
		}
		return nil, err
	}
	return fields, nil
}

func skipMakeresultsJSONValue(decoder *json.Decoder, budget *parseBudget, depth int) error {
	budget.step()
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	delimiter, container := token.(json.Delim)
	if !container {
		return nil
	}
	if budget != nil && depth >= budget.limits.maxNestingDepth {
		budget.reject("nesting depth")
	}
	for decoder.More() {
		budget.step()
		if delimiter == '{' {
			if _, err = decoder.Token(); err != nil {
				return err
			}
		}
		if err = skipMakeresultsJSONValue(decoder, budget, depth+1); err != nil {
			return err
		}
	}
	_, err = decoder.Token()
	return err
}

// encoding/json substitutes U+FFFD for malformed UTF-8 and unpaired surrogate
// escapes. Such substitutions cannot establish an exact authored field name.
func validMakeresultsJSONName(raw string) bool {
	if !utf8.ValidString(raw) {
		return false
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] != '\\' {
			continue
		}
		i++
		if i >= len(raw) {
			return false
		}
		if raw[i] != 'u' {
			continue
		}
		if i+4 >= len(raw) {
			return false
		}
		code, err := strconv.ParseUint(raw[i+1:i+5], 16, 16)
		if err != nil {
			return false
		}
		i += 4
		if code >= 0xdc00 && code <= 0xdfff {
			return false
		}
		if code >= 0xd800 && code <= 0xdbff {
			if i+6 >= len(raw) || raw[i+1] != '\\' || raw[i+2] != 'u' {
				return false
			}
			low, err := strconv.ParseUint(raw[i+3:i+7], 16, 16)
			if err != nil || low < 0xdc00 || low > 0xdfff {
				return false
			}
			i += 6
		}
	}
	return true
}

// nativePredicateRecoverySource carries native command ownership into the
// portable recovery boundary. Only options/payload bytes owned by recognized
// cached generators are masked. The command token, authored byte offsets and
// surrounding structural pipes/brackets remain unchanged; payload delimiters
// inside quoted data remain command-owned bytes. No text-role inference is
// repeated here, and authoritative source metadata keeps the original query.
func nativePredicateRecoverySource(source string, query IQueryContext, sourceMap splSourceMap, budget *parseBudget) string {
	ctx, ok := query.(*QueryContext)
	if !ok {
		return source
	}
	stream, ok := ctx.GetParser().GetTokenStream().(*budgetTokenStream)
	if !ok || (len(stream.makeresults) == 0 && len(stream.outputcsv) == 0) {
		return source
	}
	var projection []byte
	for stage := range stream.makeresults {
		budget.step()
		if stage.GetStart() == nil || stage.GetStop() == nil {
			continue
		}
		start, stop := stage.GetStart().GetStop()+1, stage.GetStop().GetStop()
		if stop < start {
			continue
		}
		if start < 0 || stop >= len(sourceMap.spans) {
			panic(budgetAbort{fmt.Errorf("native command recovery source association failed")})
		}
		from, through := sourceMap.spans[start].start, sourceMap.spans[stop].end
		if from < 0 || through < from || through > len(source) {
			panic(budgetAbort{fmt.Errorf("native command recovery source association failed")})
		}
		if projection == nil {
			for range len(source) {
				budget.step()
			}
			projection = []byte(source)
		}
		for i := from; i < through; i++ {
			budget.step()
			projection[i] = ' '
		}
	}
	for _, analysis := range stream.outputcsv {
		for _, span := range analysis.owned {
			budget.step()
			if span[0] < 0 || span[1] < span[0] || span[1] >= len(sourceMap.spans) {
				panic(budgetAbort{fmt.Errorf("native command recovery source association failed")})
			}
			from, through := sourceMap.spans[span[0]].start, sourceMap.spans[span[1]].end
			if from < 0 || through < from || through > len(source) {
				panic(budgetAbort{fmt.Errorf("native command recovery source association failed")})
			}
			if projection == nil {
				for range len(source) {
					budget.step()
				}
				projection = []byte(source)
			}
			for i := from; i < through; i++ {
				budget.step()
				projection[i] = ' '
			}
		}
	}
	if projection == nil {
		return source
	}
	budget.check()
	return string(projection)
}

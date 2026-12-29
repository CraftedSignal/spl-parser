package spl

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/antlr4-go/antlr/v4"
)

// QueryDataflow records ordered field environments without evaluating SPL.
type QueryDataflow struct {
	Complete      bool                 `json:"complete"`
	OutputScopeID string               `json:"output_scope_id,omitempty"`
	Scopes        []FieldScope         `json:"scopes,omitempty"`
	Stages        []DataflowStage      `json:"stages,omitempty"`
	Bindings      []FieldBinding       `json:"bindings,omitempty"`
	Diagnostics   []DataflowDiagnostic `json:"diagnostics,omitempty"`
}

type FieldScope struct {
	ID            string   `json:"id"`
	Pipeline      int      `json:"pipeline"`
	Mode          string   `json:"mode"`
	ParentID      string   `json:"parent_id,omitempty"`
	Source        string   `json:"source,omitempty"`
	BindingIDs    []string `json:"binding_ids,omitempty"`
	RemovedFields []string `json:"removed_fields,omitempty"`
}

type ScopeReference struct {
	QueryPath string `json:"query_path,omitempty"`
	ScopeID   string `json:"scope_id"`
}

type DataflowStage struct {
	ID              string           `json:"id"`
	Pipeline        int              `json:"pipeline"`
	PipeStage       int              `json:"pipe_stage"`
	Command         string           `json:"command"`
	Source          string           `json:"source"`
	RowCountLiteral string           `json:"row_count_literal,omitempty"`
	Effect          string           `json:"effect"`
	Inputs          []ScopeReference `json:"inputs,omitempty"`
	OutputScopeID   string           `json:"output_scope_id"`
	BindingIDs      []string         `json:"binding_ids,omitempty"`
}

type FieldBinding struct {
	ID           string `json:"id"`
	StageID      string `json:"stage_id"`
	Ordinal      int    `json:"ordinal"`
	Field        string `json:"field"`
	Kind         string `json:"kind"`
	Expression   string `json:"expression"`
	InputScopeID string `json:"input_scope_id"`
}

type FieldBindingRef struct {
	ScopeID   string `json:"scope_id"`
	Kind      string `json:"kind"`
	BindingID string `json:"binding_id,omitempty"`
}

// pendingFieldBinding is bounded inline identity retained only until the
// extraction has finished grouping. It never appears in a returned result.
type pendingFieldBinding struct {
	value FieldBindingRef
	valid bool
}

type DataflowDiagnostic struct {
	Code    string `json:"code"`
	StageID string `json:"stage_id,omitempty"`
	Message string `json:"message"`
}

type dataflowOwnerFrame struct {
	OwnerID        int
	Pipeline       int
	InputScopeID   string
	CurrentScopeID string
	Selected       bool
	ExternalChild  bool
}

// The outer listener keeps its own owner; separately extracted children get
// independent listeners. The table makes child suppression structural rather
// than dependent on a command's text or its legacy PipeStage counter.
func (e *conditionExtractor) enterDataflowOwner(ctx antlr.ParserRuleContext) {
	e.budget.step()
	id := len(e.ownerByContext) + 1
	e.ownerByContext[ctx] = id
	e.dataflowOwners = append(e.dataflowOwners, dataflowOwnerFrame{OwnerID: id, ExternalChild: true})
}

func (e *conditionExtractor) leaveDataflowOwner() {
	if len(e.dataflowOwners) > 1 {
		e.dataflowOwners = e.dataflowOwners[:len(e.dataflowOwners)-1]
	}
}

func (e *conditionExtractor) ownsDataflow(ctx antlr.ParserRuleContext) bool {
	// Direct listener unit fixtures have no owner table; they are local owners.
	if len(e.dataflowOwners) == 0 {
		return true
	}
	if e.dataflowOwners[len(e.dataflowOwners)-1].ExternalChild {
		return false
	}
	for node := antlr.Tree(ctx); node != nil; node = node.GetParent() {
		e.budget.step()
		if parent, ok := node.(antlr.ParserRuleContext); ok {
			// Transaction option expressions choose transaction boundaries.
			// Their predicates and logical operators do not filter this stream.
			if _, option := parent.(*TransactionOptionContext); option {
				return false
			}
			if owner, exists := e.ownerByContext[parent]; exists {
				return owner == e.dataflowOwners[0].OwnerID
			}
		}
	}
	return true
}

type splFieldSelector struct {
	name   string
	source string
}

type splDataflowBuilder struct {
	flow                   *QueryDataflow
	budget                 *parseBudget
	extractor              *conditionExtractor
	current                string
	scopeIndex             map[string]int
	bindings               map[string]int
	assignmentSources      map[string]string
	argumentlessAggregates map[string]bool
	stages                 map[antlr.ParserRuleContext]int
	warnings               []string
	sourceFailure          bool
}

func newSPLDataflowBuilder(e *conditionExtractor) *splDataflowBuilder {
	e.budget.reserveOutput(1)
	b := &splDataflowBuilder{
		flow: &QueryDataflow{Complete: true}, budget: e.budget, extractor: e,
		scopeIndex: make(map[string]int), bindings: make(map[string]int),
		assignmentSources:      make(map[string]string),
		argumentlessAggregates: make(map[string]bool),
		stages:                 make(map[antlr.ParserRuleContext]int),
	}
	b.current = b.scope("input", "", nil, nil)
	e.dataflowOwners[0].CurrentScopeID = b.current
	return b
}

func (b *splDataflowBuilder) scope(mode, parent string, bindings, removed []string) string {
	b.budget.step()
	b.budget.reserveOutput(1 + len(bindings) + len(removed))
	id := "s" + strconv.Itoa(len(b.flow.Scopes))
	b.scopeIndex[id] = len(b.flow.Scopes)
	b.flow.Scopes = append(b.flow.Scopes, FieldScope{
		ID: id, Mode: mode, ParentID: parent,
		BindingIDs: append([]string(nil), bindings...), RemovedFields: append([]string(nil), removed...),
	})
	return id
}

func (b *splDataflowBuilder) binding(stage *DataflowStage, field, kind, expression, input string) string {
	b.budget.step()
	b.budget.input(expression)
	b.budget.reserveOutput(2)
	id := "b" + strconv.Itoa(len(b.flow.Bindings))
	b.bindings[id] = len(b.flow.Bindings)
	b.flow.Bindings = append(b.flow.Bindings, FieldBinding{
		ID: id, StageID: stage.ID, Ordinal: len(stage.BindingIDs), Field: field,
		Kind: kind, Expression: expression, InputScopeID: input,
	})
	stage.BindingIDs = append(stage.BindingIDs, id)
	return id
}

func (b *splDataflowBuilder) diagnostic(code, stageID, message string) {
	b.budget.step()
	b.budget.reserveOutput(2)
	b.flow.Complete = false
	b.flow.Diagnostics = append(b.flow.Diagnostics, DataflowDiagnostic{Code: code, StageID: stageID, Message: message})
	b.warnings = append(b.warnings, "dataflow:"+code+": "+message)
}

func (b *splDataflowBuilder) lookup(scopeID, name string) FieldBindingRef {
	ref := FieldBindingRef{ScopeID: scopeID, Kind: "unknown"}
	for id := scopeID; id != ""; {
		b.budget.step()
		index, ok := b.scopeIndex[id]
		if !ok {
			return ref
		}
		scope := b.flow.Scopes[index]
		for i := len(scope.BindingIDs) - 1; i >= 0; i-- {
			b.budget.step()
			binding := b.flow.Bindings[b.bindings[scope.BindingIDs[i]]]
			if binding.Field == name {
				ref.Kind, ref.BindingID = "binding", binding.ID
				return ref
			}
		}
		if scope.Mode == "closed" {
			ref.Kind = "absent"
			return ref
		}
		if scope.Mode == "opaque" {
			return ref
		}
		for _, removed := range scope.RemovedFields {
			b.budget.step()
			if removed == name {
				ref.Kind = "absent"
				return ref
			}
		}
		if scope.Mode == "input" {
			ref.Kind = "input"
			return ref
		}
		id = scope.ParentID
	}
	return ref
}

// A projected or previously renamed field only has a source if its original
// field does. Follow these transparent bindings to avoid turning a known
// absence (or an opaque input) into a definite rename destination.
func (b *splDataflowBuilder) renameSource(scopeID, name string) FieldBindingRef {
	ref := b.lookup(scopeID, name)
	for ref.Kind == "binding" {
		b.budget.step()
		index, ok := b.bindings[ref.BindingID]
		if !ok {
			return FieldBindingRef{ScopeID: scopeID, Kind: "unknown"}
		}
		binding := b.flow.Bindings[index]
		switch binding.Kind {
		case "passthrough":
			ref = b.lookup(binding.InputScopeID, binding.Field)
		case "alias":
			ref = b.lookup(binding.InputScopeID, binding.Expression)
		default:
			return ref
		}
	}
	return ref
}

func (b *splDataflowBuilder) annotateOperand(operand *Operand, scope string, stage *DataflowStage, report bool) {
	if operand == nil {
		return
	}
	b.budget.step()
	if operand.Kind == OperandField {
		operand.pendingFieldBinding = pendingFieldBinding{value: b.lookup(scope, operand.Value), valid: true}
		if report {
			b.referenceDiagnostic(operand.pendingFieldBinding.value, stage, operand.Value)
		}
	}
	for i := range operand.Items {
		b.annotateOperand(&operand.Items[i], scope, stage, report)
	}
}

func (b *splDataflowBuilder) referenceDiagnostic(ref FieldBindingRef, stage *DataflowStage, field string) {
	switch ref.Kind {
	case "absent":
		b.diagnostic("field_not_in_scope", stage.ID, "field "+field+" is absent from scope "+ref.ScopeID)
	case "unknown":
		b.diagnostic("unresolved_field_binding", stage.ID, "field "+field+" cannot resolve through scope "+ref.ScopeID)
	}
}

// Follow only immutable single-name projections. The graph binding owns the
// occurrence's history; the listener's final compatibility map cannot answer
// a read after an intervening table or a later rewrite of the same name.
func (b *splDataflowBuilder) legacyProvenance(ref FieldBindingRef) (computed bool, source string, sourceKnown bool) {
	for hops := 0; hops <= len(b.flow.Bindings) && ref.Kind == "binding"; hops++ {
		b.budget.step()
		index, ok := b.bindings[ref.BindingID]
		if !ok {
			return false, "", false
		}
		binding := b.flow.Bindings[index]
		switch binding.Kind {
		case "assignment":
			hint := b.assignmentSources[binding.ID]
			return true, hint, hint != ""
		case "aggregate":
			for _, aggregation := range b.extractor.aggregations {
				b.budget.step()
				if aggregation.BindingID == binding.ID {
					if aggregation.Field != "" {
						return true, aggregation.Field, true
					}
					// Parser-owned argument and alias syntax decides whether
					// an empty source conclusively replaces an older hint.
					// Named outputs retain their listener function marker.
					return true, "", b.argumentlessAggregates[binding.ID]
				}
			}
			return true, "", false
		case "alias":
			previous := b.lookup(binding.InputScopeID, binding.Expression)
			if previous.Kind != "binding" {
				return true, binding.Expression, true
			}
			ref = previous
		case "passthrough", "group":
			ref = b.lookup(binding.InputScopeID, binding.Field)
		default:
			return false, "", true
		}
	}
	return false, "", true
}

func (b *splDataflowBuilder) annotateStage(stageCtx antlr.ParserRuleContext, stage *DataflowStage, input string, isolatedSourcePredicate bool) {
	var walk func(antlr.Tree)
	walk = func(node antlr.Tree) {
		b.budget.step()
		if node == nil {
			return
		}
		if _, child := node.(ISubsearchContext); child {
			return
		}
		if sourced, ok := b.extractor.conditionSources[node]; ok {
			if sourced.scalar != nil {
				sourced.scalar.StageID, sourced.scalar.InputScopeID = stage.ID, input
			}
			for i := sourced.first; i < sourced.first+sourced.count && i < len(b.extractor.conditions); i++ {
				condition := &b.extractor.conditions[i]
				condition.StageID, condition.InputScopeID = stage.ID, input
				condition.pendingFieldBinding = pendingFieldBinding{value: b.lookup(input, condition.Field), valid: true}
				b.referenceDiagnostic(condition.pendingFieldBinding.value, stage, condition.Field)
				b.annotateOperand(condition.LHS, input, stage, false)
				b.annotateOperand(condition.RHS, input, stage, true)
				if isolatedSourcePredicate {
					condition.IsComputed, condition.SourceField = false, ""
					continue
				}
				switch condition.pendingFieldBinding.value.Kind {
				case "binding":
					computed, source, sourceKnown := b.legacyProvenance(condition.pendingFieldBinding.value)
					condition.IsComputed = computed
					if sourceKnown || source != "" || !computed {
						condition.SourceField = source
					}
				case "input", "absent":
					condition.IsComputed, condition.SourceField = false, ""
					// Opaque scopes cannot refute legacy command-specific hints.
				}
			}
		}
		for i := 0; i < node.GetChildCount(); i++ {
			walk(node.GetChild(i))
		}
	}
	walk(stageCtx)
}

func splFieldName(ctx IFieldNameContext) string {
	if ctx == nil {
		return ""
	}
	return trimMatchingQuotes(ctx.GetText())
}

func renameSpecNames(spec IRenameSpecContext, budget *parseBudget) (string, string) {
	if spec == nil || spec.GetChildCount() < 3 {
		return "", ""
	}
	return renameSpecFieldName(spec.GetChild(0), budget), renameSpecFieldName(spec.GetChild(2), budget)
}

func renameSpecFieldName(node antlr.Tree, budget *parseBudget) string {
	text := ""
	if field, ok := node.(IFieldNameContext); ok {
		text = field.GetText()
	} else if pattern, ok := node.(IRenameWildcardOperandContext); ok {
		text = pattern.GetText()
	} else if token, ok := node.(antlr.TerminalNode); ok {
		text = token.GetText()
	}
	for range len(text) {
		budget.step()
	}
	if field, ok := node.(IFieldNameContext); ok {
		return splFieldName(field)
	}
	if _, ok := node.(IRenameWildcardOperandContext); ok {
		return text
	}
	if token, ok := node.(antlr.TerminalNode); ok && token.GetSymbol().GetTokenType() == SPLParserQUOTED_STRING {
		return decodeSPLQuotedOperand(trimMatchingQuotes(text))
	}
	return ""
}

// These accepted selectors do not identify one stable output column. Their
// authored spelling remains on the stage, while its output scope is opaque.
func unresolvedSPLFieldName(name string) bool {
	return name == "" || strings.ContainsAny(name, "*?") ||
		strings.Contains(name, "<<") || strings.Contains(name, ">>")
}

// The parser's expression text has already omitted SPL backtick comments.
// Capture only the first legacy source hint when the assignment is created:
// later conditions must not rescan authored text or the final computed map.
func firstSPLFieldHint(text string, budget *parseBudget) string {
	var current strings.Builder
	var quote byte
	escaped := false
	for i := 0; i <= len(text); i++ {
		budget.step()
		var ch byte
		if i < len(text) {
			ch = text[i]
		}
		if quote != 0 {
			if ch == quote && !escaped {
				quote = 0
			}
			if ch == '\\' {
				escaped = !escaped
			} else {
				escaped = false
			}
			continue
		}
		if ch == '\'' {
			// In eval expressions, single quotes delimit field names with
			// special characters; double quotes delimit string literals.
			// Preserve that distinction when producing the legacy source hint.
			start := i + 1
			escapedQuote := false
			for j := start; j < len(text); j++ {
				budget.step()
				if text[j] == '\'' && !escapedQuote {
					if field := decodeSPLQuotedOperand(text[start:j]); field != "" {
						return field
					}
					i = j
					break
				}
				if text[j] == '\\' {
					escapedQuote = !escapedQuote
				} else {
					escapedQuote = false
				}
			}
			continue
		}
		if ch == '"' {
			quote = ch
			escaped = false
			continue
		}
		ident := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') ||
			(ch >= '0' && ch <= '9') || ch == '_'
		if ident {
			budget.step() // bound candidate growth as well as the character walk
			current.WriteByte(ch)
			continue
		}
		if current.Len() == 0 {
			continue
		}
		candidate := current.String()
		current.Reset()
		budget.step() // candidate classification
		if isReservedWord(candidate) || startsWithDigit(candidate) {
			continue
		}
		function := false
		for j := i; j < len(text) && (text[j] == ' ' || text[j] == '\t' || text[j] == '('); j++ {
			budget.step() // bounded function-name lookahead
			if text[j] == '(' {
				function = true
				break
			}
		}
		if !function {
			return candidate
		}
	}
	return ""
}

func (b *splDataflowBuilder) fieldSelectors(ctx IFieldListContext) []splFieldSelector {
	if ctx == nil {
		return nil
	}
	var fields []splFieldSelector
	for _, item := range ctx.AllFieldOrQuoted() {
		b.budget.step()
		name := ""
		if item.FieldName() != nil {
			name = splFieldName(item.FieldName())
		}
		if item.QUOTED_STRING() != nil {
			name = decodeSPLQuotedOperand(trimMatchingQuotes(item.QUOTED_STRING().GetText()))
		}
		if name != "" {
			fields = append(fields, splFieldSelector{name: name, source: b.extractor.sourceOf(item)})
		}
	}
	return fields
}

func (b *splDataflowBuilder) fieldList(ctx IFieldListContext) []string {
	selectors := b.fieldSelectors(ctx)
	fields := make([]string, 0, len(selectors))
	for _, selector := range selectors {
		b.budget.step()
		fields = append(fields, selector.name)
	}
	return fields
}

func (b *splDataflowBuilder) build(tree antlr.Tree) (*QueryDataflow, []string) {
	query, ok := tree.(IQueryContext)
	if !ok {
		return b.flow, nil
	}
	pipes := query.AllPIPE()
	pipeCursor, previousPipe := 0, -1
	for _, stageRule := range query.AllPipelineStage() {
		b.budget.step()
		ctx := stageRule.(*PipelineStageContext)
		input := b.current
		for pipeCursor < len(pipes) && pipes[pipeCursor].GetSymbol().GetStart() < ctx.GetStart().GetStart() {
			b.budget.step()
			previousPipe = pipes[pipeCursor].GetSymbol().GetStop()
			pipeCursor++
		}
		nextPipe := -1
		if pipeCursor < len(pipes) {
			nextPipe = pipes[pipeCursor].GetSymbol().GetStart()
		}
		source := b.extractor.sourceMap.stageSource(previousPipe, nextPipe)
		if source == "" {
			b.diagnostic("dataflow_source_unavailable", "", "stage source unavailable")
			return nil, b.warnings
		}
		b.budget.input(source)
		b.budget.reserveOutput(2)
		stage := DataflowStage{
			ID: "t" + strconv.Itoa(len(b.flow.Stages)), Pipeline: 0,
			PipeStage: b.extractor.stageNumbers[ctx], Source: source,
			Inputs: []ScopeReference{{ScopeID: input}},
		}
		stage.RowCountLiteral = splDirectHeadRowCountLiteral(ctx.HeadCommand())
		b.stageCommand(ctx, &stage)
		if ctx.FromCommand() != nil || cachedMakeresults(ctx) != nil {
			// FROM is a generating command. It starts a new relation and must
			// not inherit the search input scope as a dataflow parent.
			stage.Inputs = nil
		}
		b.stageEffect(ctx, &stage, input)
		if b.sourceFailure {
			return nil, b.warnings
		}
		if stage.Command != "join" && stage.Command != "append" {
			b.addStandaloneChildren(ctx, &stage, input)
			if b.sourceFailure {
				return nil, b.warnings
			}
		}
		if stage.OutputScopeID == "" {
			stage.OutputScopeID = b.scope("inherit", input, nil, nil)
		}
		b.stages[ctx] = len(b.flow.Stages)
		predicateInput := input
		isolatedSourcePredicate := ctx.TstatsCommand() != nil || ctx.MstatsCommand() != nil || ctx.InputlookupCommand() != nil
		if isolatedSourcePredicate {
			// Source-command WHERE filters describe the source rows, not
			// the preceding pipeline stream. Keep stage.Inputs intact (append
			// options may consume it), but do not resolve source predicates
			// through earlier stream bindings.
			predicateInput = b.scope("opaque", "", nil, nil)
		}
		b.annotateStage(ctx, &stage, predicateInput, isolatedSourcePredicate)
		b.flow.Stages = append(b.flow.Stages, stage)
		b.current = stage.OutputScopeID
		b.extractor.dataflowOwners[0].InputScopeID = input
		b.extractor.dataflowOwners[0].CurrentScopeID = b.current
	}
	b.flow.OutputScopeID = b.current
	return b.flow, b.warnings
}

// splDirectHeadRowCountLiteral retains only the direct numeric token from the
// simple head count form. Options and stopping expressions make the command's
// row behavior more complex, so they do not produce this source fact.
func splDirectHeadRowCountLiteral(ctx IHeadCommandContext) string {
	if ctx == nil || ctx.NUMBER() == nil || len(ctx.AllHeadOption()) != 0 || ctx.Expression() != nil {
		return ""
	}
	literal := ctx.NUMBER().GetText()
	if literal == "" {
		return ""
	}
	for i := 0; i < len(literal); i++ {
		if literal[i] < '0' || literal[i] > '9' {
			return ""
		}
	}
	return literal
}

func (b *splDataflowBuilder) addStandaloneChildren(ctx *PipelineStageContext, stage *DataflowStage, input string) {
	var walk func(antlr.Tree)
	walk = func(node antlr.Tree) {
		b.budget.step()
		if child, ok := node.(*SubsearchContext); ok {
			path := b.extractor.canonicalChildren[child]
			if !strings.HasPrefix(path, "subsearches/") {
				return
			}
			index, present := b.extractor.subsearchIndices[child]
			if !present || index >= len(b.extractor.subsearches) {
				b.sourceFailure = true
				return
			}
			result := b.extractor.subsearches[index]
			if result == nil || result.Dataflow == nil {
				b.sourceFailure = true
				return
			}
			if stage.Effect != "opaque" {
				b.opaque(stage, input)
			}
			b.budget.reserveOutput(1)
			stage.Inputs = append(stage.Inputs, ScopeReference{QueryPath: path, ScopeID: result.Dataflow.OutputScopeID})
			return
		}
		for i := 0; i < node.GetChildCount(); i++ {
			walk(node.GetChild(i))
		}
	}
	walk(ctx)
}

func (b *splDataflowBuilder) stageCommand(ctx *PipelineStageContext, stage *DataflowStage) {
	if cachedOutputcsv(ctx) != nil {
		stage.Command = "outputcsv"
		return
	}
	if cachedMakeresults(ctx) != nil {
		stage.Command = "makeresults"
		return
	}
	if splAppendpipeStage(ctx, b.budget) {
		stage.Command = "appendpipe"
		return
	}
	if recognized, _ := splAddinfoStage(ctx, b.budget); recognized {
		stage.Command = "addinfo"
		return
	}
	if _, recognized := splAddtotalsStage(ctx, b.budget); recognized {
		stage.Command = "addtotals"
		return
	}
	if splFilldownStage(ctx, b.budget) {
		stage.Command = "filldown"
		return
	}
	if splReverseStage(ctx, b.budget) {
		stage.Command = "reverse"
		return
	}
	if ctx.AutoregressCommand() != nil {
		stage.Command = "autoregress"
		return
	}
	if ctx.AccumCommand() != nil {
		stage.Command = "accum"
		return
	}
	if command := splExtractKVStage(ctx, b.budget); command != "" {
		stage.Command = command
		return
	}
	if splRegexCommandStage(ctx, b.budget) {
		stage.Command = "regex"
		return
	}
	switch {
	case ctx.SearchCommand() != nil:
		stage.Command = "search"
		if command := splUnmodeledPipelineCommand(ctx, b.budget); command != "" {
			stage.Command = command
		}
	case ctx.WhereCommand() != nil:
		stage.Command = "where"
	case ctx.EvalCommand() != nil:
		stage.Command = "eval"
	case ctx.StatsCommand() != nil:
		stage.Command = "stats"
	case ctx.EventstatsCommand() != nil:
		stage.Command = "eventstats"
	case ctx.StreamstatsCommand() != nil:
		stage.Command = "streamstats"
	case ctx.TableCommand() != nil:
		stage.Command = "table"
	case ctx.FieldsCommand() != nil:
		stage.Command = "fields"
	case ctx.RenameCommand() != nil:
		stage.Command = "rename"
	case ctx.JoinCommand() != nil:
		stage.Command = "join"
	case ctx.AppendCommand() != nil:
		stage.Command = "append"
	case ctx.FromCommand() != nil:
		stage.Command = "from"
	default:
		stage.Command = strings.ToLower(ctx.GetStart().GetText())
	}
}

// appendpipe is parsed through the implicit search fallback because its
// command word is not otherwise needed by the condition extractor. Its
// bracketed query is a child pipeline, so descendant command accessors must
// not classify the outer stage from that child.
func splAppendpipeStage(ctx *PipelineStageContext, budget *parseBudget) bool {
	if ctx == nil || ctx.SearchCommand() == nil || ctx.SearchCommand().SEARCH() != nil {
		return false
	}
	if !implicitPipelineCommand(ctx.SearchCommand(), budget) {
		return false
	}
	search := ctx.SearchCommand().SearchExpression()
	if search == nil {
		return false
	}
	termCount, hasSubsearch := 0, false
	for _, child := range search.GetChildren() {
		budget.step()
		term, ok := child.(ISearchTermContext)
		if !ok {
			continue
		}
		if termCount == 0 {
			if term.BareWord() == nil {
				return false
			}
			word := term.BareWord().GetText()
			for range len(word) {
				budget.step()
			}
			if !strings.EqualFold(word, "appendpipe") {
				return false
			}
		} else if term.Subsearch() != nil {
			hasSubsearch = true
		}
		termCount++
	}
	return termCount > 1 && hasSubsearch
}

// keepevents=true conditionally removes the selected fields from duplicate
// rows. Existing scopes cannot represent that row-dependent mutation. Only
// the absent/default option or documented false aliases prove field retention.
func dedupKeepsFieldValues(ctx IDedupCommandContext, budget *parseBudget) bool {
	// sortby selects duplicate representatives using ordering semantics that
	// the field provenance model does not yet describe.
	if ctx.DedupSortby() != nil {
		return false
	}
	for _, option := range ctx.AllDedupOption() {
		budget.step()
		name := strings.ToLower(option.IDENTIFIER().GetText())
		switch name {
		case "keepevents", "keepempty", "consecutive":
		default:
			return false
		}
		value := ""
		if option.FieldName() != nil {
			value = option.FieldName().GetText()
		}
		if option.NUMBER() != nil {
			value = option.NUMBER().GetText()
		}
		switch strings.ToLower(value) {
		case "false", "f", "no", "0":
		case "true", "t", "yes", "1":
			if name == "keepevents" {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (b *splDataflowBuilder) stageEffect(ctx *PipelineStageContext, stage *DataflowStage, input string) {
	switch {
	case cachedOutputcsv(ctx) != nil:
		a := cachedOutputcsv(ctx)
		b.opaque(stage, input)
		if a.status == "valid" && a.mode == "xml" {
			b.binding(stage, "_xml", "generated", "outputcsv", input)
			stage.OutputScopeID = b.scope("opaque", input, stage.BindingIDs, nil)
		}
	case cachedMakeresults(ctx) != nil:
		analysis := cachedMakeresults(ctx)
		stage.Effect = "generate"
		for _, field := range analysis.fields {
			b.binding(stage, field, "generated", "makeresults", "")
		}
		mode := "closed"
		if analysis.schemaUnknown || analysis.invalid {
			mode = "opaque"
			stage.Effect = "opaque"
			b.diagnostic("unverified_generated_schema", stage.ID, "makeresults generated namespace is not fully represented")
		}
		stage.OutputScopeID = b.scope(mode, "", stage.BindingIDs, nil)
	case stage.Command == "appendpipe":
		// The child pipeline can transform fields and rows; preserve the input
		// only as an opaque relation until appendpipe semantics are modeled.
		b.opaque(stage, input)
	case stage.Command == "addinfo":
		_, valid := splAddinfoStage(ctx, b.budget)
		if !valid {
			b.opaque(stage, input)
			return
		}
		stage.Effect = "assign"
		for _, field := range []string{"info_min_time", "info_max_time", "info_sid", "info_search_time"} {
			b.binding(stage, field, "generated", "addinfo", input)
		}
		stage.OutputScopeID = b.scope("inherit", input, stage.BindingIDs, nil)
	case stage.Command == "addtotals":
		options, recognized := splAddtotalsStage(ctx, b.budget)
		if !recognized || !options.valid || options.col {
			b.opaque(stage, input)
			return
		}
		if !options.row {
			stage.Effect = "retain"
			return
		}
		stage.Effect = "assign"
		b.binding(stage, options.fieldName, "generated", "addtotals", input)
		stage.OutputScopeID = b.scope("inherit", input, stage.BindingIDs, nil)
	case stage.Command == "filldown":
		// filldown copies values from preceding events and may target every
		// field, so this schema cannot represent its event-dependent outputs.
		b.opaque(stage, input)
	case stage.Command == "reverse":
		// reverse changes row order but neither adds nor removes returned rows.
		stage.Effect = "retain"
	case stage.Command == "autoregress" || stage.Command == "accum":
		// These commands derive output values from event order and prior rows.
		// The schema cannot model that dependency, so do not claim complete
		// lineage for their outputs or later references.
		b.opaque(stage, input)
	case stage.Command == "extract" || stage.Command == "kv":
		// These commands discover fields dynamically from event contents. The
		// current schema model cannot name those outputs, so do not claim that
		// following field references are exact.
		b.opaque(stage, input)
	case ctx.TopCommand() != nil || ctx.RareCommand() != nil:
		command := stage.Command
		var fieldLists []IFieldListContext
		var options []ITopOptionContext
		if top := ctx.TopCommand(); top != nil {
			fieldLists, options = top.AllFieldList(), top.AllTopOption()
		} else {
			rare := ctx.RareCommand()
			fieldLists, options = rare.AllFieldList(), rare.AllTopOption()
		}
		b.valueCountStageEffect(stage, input, command, fieldLists, options)
	case ctx.SearchCommand() != nil:
		if splUnmodeledPipelineCommand(ctx, b.budget) != "" || splSearchCommandMacro(ctx, b.budget) {
			b.opaque(stage, input)
			return
		}
		if searchHasIndexTimeModifier(ctx.SearchCommand(), ctx.SearchCommand(), b.budget) {
			b.opaque(stage, input)
			return
		}
		stage.Effect = "filter"
	case ctx.WhereCommand() != nil:
		stage.Effect = "filter"
	case ctx.EvalCommand() != nil:
		stage.Effect = "assign"
		for _, assignment := range ctx.EvalCommand().AllEvalAssignment() {
			b.budget.step()
			name := splFieldName(assignment.FieldName())
			if assignment.QUOTED_STRING() != nil {
				name = decodeSPLQuotedOperand(trimMatchingQuotes(assignment.QUOTED_STRING().GetText()))
			}
			if unresolvedSPLFieldName(name) || assignment.Expression() == nil {
				b.opaque(stage, input)
				return
			}
		}
		current := input
		for _, assignment := range ctx.EvalCommand().AllEvalAssignment() {
			b.budget.step()
			name := splFieldName(assignment.FieldName())
			if assignment.QUOTED_STRING() != nil {
				name = decodeSPLQuotedOperand(trimMatchingQuotes(assignment.QUOTED_STRING().GetText()))
			}
			expression := b.extractor.sourceOf(assignment.Expression())
			if expression == "" {
				b.sourceFailure = true
				return
			}
			sourceHint := firstSPLFieldHint(assignment.Expression().GetText(), b.budget)
			id := b.binding(stage, name, "assignment", expression, current)
			b.assignmentSources[id] = sourceHint
			current = b.scope("inherit", current, []string{id}, nil)
		}
		stage.OutputScopeID = current
	case ctx.TableCommand() != nil:
		stage.Effect = "project"
		fields := b.fieldSelectors(ctx.TableCommand().FieldList())
		if len(fields) == 0 {
			b.opaque(stage, input)
			return
		}
		for _, field := range fields {
			if unresolvedSPLFieldName(field.name) {
				b.opaque(stage, input)
				return
			}
		}
		for _, field := range fields {
			if field.source == "" {
				b.sourceFailure = true
				return
			}
			b.binding(stage, field.name, "passthrough", field.source, input)
		}
		stage.OutputScopeID = b.scope("closed", input, stage.BindingIDs, nil)
	case ctx.FieldsCommand() != nil:
		stage.Effect = "project"
		fields := b.fieldList(ctx.FieldsCommand().FieldList())
		valid := len(fields) > 0
		for _, field := range fields {
			if unresolvedSPLFieldName(field) {
				valid = false
				break
			}
		}
		if ctx.FieldsCommand().MINUS() != nil && valid {
			stage.OutputScopeID = b.scope("inherit", input, nil, fields)
		} else {
			b.opaque(stage, input)
		}
	case ctx.RenameCommand() != nil:
		stage.Effect = "rename"
		var oldNames, newNames []string
		for _, spec := range ctx.RenameCommand().AllRenameSpec() {
			oldName, newName := renameSpecNames(spec, b.budget)
			if unresolvedSPLFieldName(oldName) || unresolvedSPLFieldName(newName) {
				b.opaque(stage, input)
				return
			}
			oldNames, newNames = append(oldNames, oldName), append(newNames, newName)
		}
		for i, oldName := range oldNames {
			for j, newName := range newNames {
				b.budget.step()
				if i != j && (oldName == newName || oldName == oldNames[j] || newNames[i] == newName) {
					b.opaque(stage, input)
					return
				}
			}
		}
		// Determine every source before publishing bindings; an opaque input
		// cannot establish whether a rename destination exists.
		sources := make([]FieldBindingRef, len(oldNames))
		for i, oldName := range oldNames {
			sources[i] = b.renameSource(input, oldName)
			if sources[i].Kind == "unknown" {
				b.opaque(stage, input)
				return
			}
		}
		removed := append([]string(nil), oldNames...)
		for i, oldName := range oldNames {
			if sources[i].Kind == "absent" {
				if oldName != newNames[i] {
					removed = append(removed, newNames[i])
				}
				continue
			}
			b.binding(stage, newNames[i], "alias", oldName, input)
		}
		stage.OutputScopeID = b.scope("inherit", input, stage.BindingIDs, removed)
	case ctx.StatsCommand() != nil, ctx.EventstatsCommand() != nil, ctx.StreamstatsCommand() != nil:
		if ctx.StreamstatsCommand() != nil && streamstatsHasReset(ctx.StreamstatsCommand().AllStreamstatsOption(), b.budget) {
			b.opaque(stage, input)
			return
		}
		stage.Effect = "aggregate"
		var functions []IStatsFunctionContext
		var groups IFieldListContext
		groupBindingCount := 0
		switch {
		case ctx.StatsCommand() != nil:
			functions, groups = ctx.StatsCommand().AllStatsFunction(), ctx.StatsCommand().FieldList()
		case ctx.EventstatsCommand() != nil:
			functions, groups = ctx.EventstatsCommand().AllStatsFunction(), ctx.EventstatsCommand().FieldList()
		case ctx.StreamstatsCommand() != nil:
			functions, groups = ctx.StreamstatsCommand().AllStatsFunction(), ctx.StreamstatsCommand().FieldList()
		}
		if stage.Command == "stats" || stage.Command == "eventstats" || stage.Command == "streamstats" {
			// A bare non-count function means implicit wildcard aggregation.
			// Its output fields depend on the input schema, so inspect the
			// entire stage before publishing any finite group/metric bindings.
			for _, fn := range functions {
				b.budget.step()
				if fn.LPAREN() == nil && fn.Expression() == nil && fn.IDENTIFIER() != nil {
					token := fn.IDENTIFIER().GetSymbol()
					// Identifier tokens are ASCII; reserve the comparison's
					// source materialization/scan before reading its text.
					for i := token.GetStart(); i <= token.GetStop(); i++ {
						b.budget.step()
					}
					if !isCountShorthand(token.GetText()) {
						b.opaque(stage, input)
						return
					}
				}
			}
		}
		for _, aggregation := range b.extractor.aggregations {
			b.budget.step()
			if aggregation.PipeStage == stage.PipeStage && aggregation.Command == stage.Command &&
				unresolvedSPLFieldName(aggregation.Column) {
				b.opaque(stage, input)
				return
			}
		}
		if stage.Command == "stats" {
			groupFields := b.fieldSelectors(groups)
			for _, field := range groupFields {
				if unresolvedSPLFieldName(field.name) {
					b.opaque(stage, input)
					return
				}
			}
			for _, field := range groupFields {
				if field.source == "" {
					b.sourceFailure = true
					return
				}
				b.binding(stage, field.name, "group", field.source, input)
			}
			groupBindingCount = len(stage.BindingIDs)
		}
		for _, fn := range functions {
			b.budget.step()
			for i := range b.extractor.aggregations {
				a := &b.extractor.aggregations[i]
				if a.PipeStage != stage.PipeStage || a.Command != stage.Command || a.BindingID != "" {
					continue
				}
				expression := b.extractor.sourceOf(fn)
				if expression == "" {
					b.sourceFailure = true
					return
				}
				a.StageID = stage.ID
				a.BindingID = b.binding(stage, a.Column, "aggregate", expression, input)
				b.budget.step()
				b.argumentlessAggregates[a.BindingID] = fn.Expression() == nil && fn.AS() == nil
				break
			}
		}
		if stage.Command == "stats" {
			// Keep binding ID order (and its existing duplicate-name lookup
			// behavior), but publish ordinals in the authored aggregate-then-BY order.
			aggregateCount := len(stage.BindingIDs) - groupBindingCount
			for i, id := range stage.BindingIDs {
				b.budget.step()
				ordinal := i - groupBindingCount
				if i < groupBindingCount {
					ordinal = aggregateCount + i
				}
				b.flow.Bindings[b.bindings[id]].Ordinal = ordinal
			}
		}
		if stage.Command == "stats" {
			stage.OutputScopeID = b.scope("closed", input, stage.BindingIDs, nil)
		} else {
			stage.OutputScopeID = b.scope("inherit", input, stage.BindingIDs, nil)
		}
	case ctx.DedupCommand() != nil:
		if !dedupKeepsFieldValues(ctx.DedupCommand(), b.budget) {
			b.opaque(stage, input)
			return
		}
		stage.Effect = "retain"
	case ctx.SortCommand() != nil, ctx.HeadCommand() != nil, ctx.TailCommand() != nil, ctx.FieldformatCommand() != nil:
		stage.Effect = "retain"
	case ctx.JoinCommand() != nil, ctx.AppendCommand() != nil:
		b.opaque(stage, input)
		joinIndex := 0
		for _, earlier := range b.flow.Stages {
			if earlier.Command == "join" || earlier.Command == "append" {
				joinIndex++
			}
		}
		if joinIndex < len(b.extractor.joins) && b.extractor.joins[joinIndex].Dataset != nil {
			if alias := b.extractor.joins[joinIndex].Alias; alias != nil && len(stage.Inputs) > 0 {
				b.budget.reserveOutput(1)
				alias.LeftInput = stage.Inputs[0]
				b.diagnostic("join_alias_inputs_unavailable", stage.ID, "named join dataset has no parser-visible right input scope")
			}
		}
		var childCtx *SubsearchContext
		if ctx.JoinCommand() != nil && ctx.JoinCommand().Subsearch() != nil {
			childCtx = ctx.JoinCommand().Subsearch().(*SubsearchContext)
		} else if ctx.AppendCommand() != nil && ctx.AppendCommand().Subsearch() != nil {
			childCtx = ctx.AppendCommand().Subsearch().(*SubsearchContext)
		}
		if joinIndex < len(b.extractor.joins) && childCtx != nil {
			child := b.extractor.joins[joinIndex].Subsearch
			if child == nil || child.Dataflow == nil {
				b.sourceFailure = true
				return
			}
			path := b.extractor.canonicalChildren[childCtx]
			if path != fmt.Sprintf("joins/%d", joinIndex) {
				b.sourceFailure = true
				return
			}
			b.budget.reserveOutput(1)
			stage.Inputs = append(stage.Inputs, ScopeReference{QueryPath: path, ScopeID: child.Dataflow.OutputScopeID})
			if alias := b.extractor.joins[joinIndex].Alias; alias != nil {
				_, leftKnown := b.scopeIndex[stage.Inputs[0].ScopeID]
				rightKnown := false
				for _, scope := range child.Dataflow.Scopes {
					b.budget.step()
					if scope.ID == stage.Inputs[1].ScopeID {
						rightKnown = true
						break
					}
				}
				if !leftKnown || !rightKnown || stage.Inputs[0].ScopeID == "" || stage.Inputs[1].ScopeID == "" {
					b.diagnostic("join_alias_inputs_unavailable", stage.ID, "alias join input scopes unavailable")
					break
				}
				b.budget.reserveOutput(2)
				alias.LeftInput, alias.RightInput = stage.Inputs[0], stage.Inputs[1]
			}
		}
	case ctx.FromCommand() != nil:
		stage.Effect = "opaque"
		stage.OutputScopeID = b.scope("opaque", "", nil, nil)
		b.diagnostic("unsupported_stage_dataflow", stage.ID, "unsupported field scope for generating source from")
	default:
		b.opaque(stage, input)
	}
}

func (b *splDataflowBuilder) valueCountStageEffect(stage *DataflowStage, input, command string, fieldLists []IFieldListContext, options []ITopOptionContext) {
	useOther, supported := splValueCountStageOptions(command, options, b.budget)
	// The current field-binding graph cannot express a value that is either an
	// input tuple member or the synthesized OTHER label. Keep the whole output
	// opaque instead of assigning the visible columns misleading provenance.
	if !supported || useOther || len(fieldLists) == 0 || len(fieldLists) > 2 {
		b.opaque(stage, input)
		return
	}
	valueFields := b.fieldSelectors(fieldLists[0])
	if len(valueFields) == 0 {
		b.opaque(stage, input)
		return
	}
	var groupFields []splFieldSelector
	if len(fieldLists) == 2 {
		groupFields = b.fieldSelectors(fieldLists[1])
		if len(groupFields) == 0 {
			b.opaque(stage, input)
			return
		}
	}

	// Resolve every output name before publishing bindings. Duplicate source
	// selectors and collisions with count/percent names have command-specific
	// overwrite behavior, which this field graph does not encode.
	outputNames := make(map[string]bool, len(valueFields)+len(groupFields)+2)
	for _, fields := range [][]splFieldSelector{valueFields, groupFields} {
		for _, field := range fields {
			b.budget.step()
			if unresolvedSPLFieldName(field.name) || outputNames[field.name] {
				b.opaque(stage, input)
				return
			}
			// A closed input scope (or an explicit removal) proves that the
			// selector cannot be emitted by top/rare. Unknown and open inputs
			// remain eligible: the graph does not claim that those schemas are
			// complete, and the output field can still be represented
			// conservatively relative to that input scope.
			if b.lookup(input, field.name).Kind == "absent" {
				b.opaque(stage, input)
				return
			}
			outputNames[field.name] = true
		}
	}

	aggregationIndexes := make([]int, 0, 2)
	aggregationFunctions := make(map[string]bool, 2)
	for i := range b.extractor.aggregations {
		b.budget.step()
		aggregation := &b.extractor.aggregations[i]
		if aggregation.PipeStage != stage.PipeStage || aggregation.Command != command {
			continue
		}
		if (aggregation.Function != "count" && aggregation.Function != "percent") ||
			unresolvedSPLFieldName(aggregation.Column) || aggregationFunctions[aggregation.Function] || outputNames[aggregation.Column] {
			b.opaque(stage, input)
			return
		}
		aggregationFunctions[aggregation.Function] = true
		outputNames[aggregation.Column] = true
		aggregationIndexes = append(aggregationIndexes, i)
	}
	for _, fields := range [][]splFieldSelector{valueFields, groupFields} {
		for _, field := range fields {
			if field.source == "" {
				b.sourceFailure = true
				return
			}
		}
	}

	stage.Effect = "aggregate"
	for _, fields := range [][]splFieldSelector{groupFields, valueFields} {
		for _, field := range fields {
			b.binding(stage, field.name, "group", field.source, input)
		}
	}
	for _, index := range aggregationIndexes {
		aggregation := &b.extractor.aggregations[index]
		aggregation.StageID = stage.ID
		// top/rare calculate these columns implicitly; there is no authored
		// scalar expression to place in the Expression field.
		aggregation.BindingID = b.binding(stage, aggregation.Column, "aggregate", "", input)
	}
	stage.OutputScopeID = b.scope("closed", input, stage.BindingIDs, nil)
}

// splExtractKVStage identifies the field-generating search commands that the
// grammar currently accepts through its generic SearchCommand fallback. A
// comparison operator after the initial word means it is an implicit search
// predicate (for example, `extract=foo`), not a command.
func splExtractKVStage(ctx IPipelineStageContext, budget *parseBudget) string {
	if ctx == nil || ctx.SearchCommand() == nil || ctx.SearchCommand().SEARCH() != nil || ctx.GetStart() == nil {
		return ""
	}
	start := ctx.GetStart()
	name := strings.ToLower(start.GetText())
	if name != "extract" && name != "kv" {
		return ""
	}
	stream := ctx.GetParser().GetTokenStream()
	for i := start.GetTokenIndex() + 1; ; i++ {
		budget.step()
		token := stream.Get(i)
		if token == nil || token.GetTokenType() == antlr.TokenEOF {
			return name
		}
		if token.GetChannel() != antlr.TokenDefaultChannel {
			continue
		}
		switch token.GetTokenType() {
		case SPLParserEQ, SPLParserNEQ, SPLParserLT, SPLParserGT, SPLParserLTE, SPLParserGTE,
			SPLParserIN, SPLParserAND, SPLParserOR, SPLParserNOT:
			// These tokens can continue an implicit field predicate or search
			// expression. In particular, IN is a native search condition; the
			// identifier may happen to spell a field-generating command.
			return ""
		default:
			return name
		}
	}
}

// splAddinfoStage identifies the no-predicate command form accepted through
// the implicit SearchCommand fallback. It returns recognized for the command
// name even when arguments are present, allowing the dataflow builder to fail
// closed rather than interpreting malformed command syntax as a filter.
func splAddinfoStage(ctx IPipelineStageContext, budget *parseBudget) (recognized, valid bool) {
	if ctx == nil {
		return false, false
	}
	if search := ctx.SearchCommand(); search != nil && search.SEARCH() == nil && search.SearchExpression() != nil {
		terms := search.SearchExpression().AllSearchTerm()
		if len(terms) == 0 {
			return false, false
		}
		budget.step()
		first := terms[0].BareWord()
		if first == nil || !strings.EqualFold(first.GetText(), "addinfo") {
			return false, false
		}
		return true, len(terms) == 1
	}
	if generic := ctx.GenericCommand(); generic != nil && generic.IDENTIFIER() != nil && strings.EqualFold(generic.IDENTIFIER().GetText(), "addinfo") {
		return true, len(generic.AllGenericArg()) == 0
	}
	return false, false
}

type splAddtotalsOptions struct {
	valid     bool
	row       bool
	col       bool
	fieldName string
}

// splAddtotalsStage recognizes addtotals in the implicit SearchCommand form.
// Only row-only output has a finite field-schema effect in the current model;
// col=true is recognized but deliberately left opaque by its caller.
func splAddtotalsStage(ctx IPipelineStageContext, budget *parseBudget) (splAddtotalsOptions, bool) {
	var options splAddtotalsOptions
	if ctx == nil || ctx.SearchCommand() == nil || ctx.SearchCommand().SEARCH() != nil || !implicitPipelineCommand(ctx.SearchCommand(), budget) {
		return options, false
	}
	expression := ctx.SearchCommand().SearchExpression()
	if expression == nil {
		return options, false
	}
	terms := expression.AllSearchTerm()
	if len(terms) == 0 || len(expression.AllLogicalOp()) != 0 {
		return options, false
	}
	for range len(terms) {
		budget.step()
	}
	first := terms[0].BareWord()
	if first == nil || !strings.EqualFold(first.GetText(), "addtotals") {
		return options, false
	}
	options.valid, options.row, options.fieldName = true, true, "Total"
	seen := make(map[string]bool)
	for _, term := range terms[1:] {
		budget.step()
		if term.BareWord() != nil && term.NOT() == nil {
			continue // A bare field selector from the optional field list.
		}
		condition := term.Condition()
		if condition == nil || term.NOT() != nil || condition.FieldName() == nil || condition.ComparisonOp() == nil ||
			condition.ComparisonOp().EQ() == nil || condition.Value() == nil {
			options.valid = false
			continue
		}
		name := strings.ToLower(splFieldName(condition.FieldName()))
		valueCtx := condition.Value()
		value := valueCtx.GetText()
		if valueCtx.QUOTED_STRING() != nil {
			value = decodeSPLQuotedOperand(trimMatchingQuotes(value))
		} else if valueCtx.IDENTIFIER() == nil && valueCtx.NUMBER() == nil && valueCtx.DIGIT_WORD() == nil {
			options.valid = false
			continue
		}
		if seen[name] {
			options.valid = false
			continue
		}
		seen[name] = true
		switch name {
		case "row", "col":
			parsed, ok := splAddtotalsBool(value)
			if !ok {
				options.valid = false
				continue
			}
			if name == "row" {
				options.row = parsed
			} else {
				options.col = parsed
			}
		case "fieldname":
			options.fieldName = value
		case "label":
			// Splunk ignores label unless labelfield is also supplied. With
			// col=false it cannot change the row-only field schema.
		case "labelfield":
			// labelfield affects the column-summary row and is not modeled.
			options.valid = false
		default:
			options.valid = false
		}
	}
	if options.row && unresolvedSPLFieldName(options.fieldName) {
		options.valid = false
	}
	if !options.row && seen["fieldname"] {
		options.valid = false // Splunk documents fieldname only with row=true.
	}
	return options, true
}

func splAddtotalsBool(value string) (bool, bool) {
	switch strings.ToLower(value) {
	case "true", "t", "yes", "1":
		return true, true
	case "false", "f", "no", "0":
		return false, true
	default:
		return false, false
	}
}

// splFilldownStage recognizes only the documented bare field-list form in a
// later implicit SearchCommand. A condition such as `filldown=foo`, an IN
// predicate, or explicit `search` therefore remains a search filter.
func splFilldownStage(ctx IPipelineStageContext, budget *parseBudget) bool {
	if ctx == nil || ctx.SearchCommand() == nil || ctx.SearchCommand().SEARCH() != nil ||
		!implicitPipelineCommand(ctx.SearchCommand(), budget) {
		return false
	}
	expression := ctx.SearchCommand().SearchExpression()
	if expression == nil || len(expression.AllLogicalOp()) != 0 {
		return false
	}
	terms := expression.AllSearchTerm()
	if len(terms) == 0 {
		return false
	}
	for range len(terms) {
		budget.step()
	}
	command := terms[0].BareWord()
	if command == nil || !strings.EqualFold(command.GetText(), "filldown") || terms[0].NOT() != nil {
		return false
	}
	for _, term := range terms[1:] {
		budget.step()
		if term.BareWord() == nil || term.NOT() != nil {
			return false
		}
	}
	return true
}

// splReverseStage recognizes only the no-argument command form in command
// position. Predicates and explicit search expressions remain searches.
func splReverseStage(ctx IPipelineStageContext, budget *parseBudget) bool {
	if ctx == nil || ctx.SearchCommand() == nil || ctx.SearchCommand().SEARCH() != nil ||
		!implicitPipelineCommand(ctx.SearchCommand(), budget) {
		return false
	}
	expression := ctx.SearchCommand().SearchExpression()
	if expression == nil || len(expression.AllLogicalOp()) != 0 {
		return false
	}
	terms := expression.AllSearchTerm()
	if len(terms) != 1 {
		return false
	}
	budget.step()
	command := terms[0].BareWord()
	return command != nil && strings.EqualFold(command.GetText(), "reverse") && terms[0].NOT() == nil
}

// splValueCountStageOptions accepts only documented top/rare options whose
// output shape can be established here. rare shares count/percent/limit options
// with top, but its documented option set does not include top's OTHER row.
func splValueCountStageOptions(command string, options []ITopOptionContext, budget *parseBudget) (useOther, supported bool) {
	seen := make(map[string]bool, len(options))
	for _, option := range options {
		budget.step()
		if option == nil || option.IDENTIFIER() == nil || option.GetStart() == nil || option.GetStop() == nil {
			return false, false
		}
		for i := option.GetStart().GetStart(); i <= option.GetStop().GetStop(); i++ {
			budget.step()
		}
		name := strings.ToLower(option.IDENTIFIER().GetText())
		if seen[name] {
			// Documentation does not specify how repeated option keys interact.
			return false, false
		}
		seen[name] = true
		value := ""
		switch {
		case option.QUOTED_STRING() != nil:
			value = decodeSPLQuotedOperand(trimMatchingQuotes(option.QUOTED_STRING().GetText()))
		case option.FieldName() != nil:
			value = option.FieldName().GetText()
		case option.NUMBER() != nil:
			value = option.NUMBER().GetText()
		}
		switch name {
		case "countfield", "percentfield", "otherstr":
			if name == "otherstr" && command != "top" {
				return false, false
			}
		case "limit":
			if option.NUMBER() == nil {
				return false, false
			}
			for range len(value) {
				budget.step()
			}
			limit, err := strconv.Atoi(value)
			if err != nil || limit < 0 {
				return false, false
			}
		case "showcount", "showperc":
			if _, valid := topOptionBool(value); !valid {
				return false, false
			}
		case "useother":
			if command != "top" {
				return false, false
			}
			enabled, valid := topOptionBool(value)
			if !valid {
				return false, false
			}
			useOther = enabled
		default:
			return false, false
		}
	}
	return useOther, true
}

// splRegexCommandStage recognizes exact documented regex command forms that
// the grammar otherwise accepts as a later implicit SearchCommand. A leading
// field predicate such as `regex=foo` or `regex IN (...)` is not a command,
// nor are expressions with additional Boolean terms.
func splRegexCommandStage(ctx IPipelineStageContext, budget *parseBudget) bool {
	if ctx == nil || ctx.SearchCommand() == nil || ctx.SearchCommand().SEARCH() != nil ||
		!implicitPipelineCommand(ctx.SearchCommand(), budget) {
		return false
	}
	expression := ctx.SearchCommand().SearchExpression()
	if expression == nil {
		return false
	}
	terms := expression.AllSearchTerm()
	if len(terms) != 2 {
		return false
	}
	for range len(terms) {
		budget.step()
	}
	command := terms[0].BareWord()
	if command == nil || !strings.EqualFold(command.GetText(), "regex") {
		return false
	}
	argument := terms[1]
	if command.GetStop() == nil || argument.GetStart() == nil || command.GetStop().GetStop()+1 >= argument.GetStart().GetStart() {
		return false
	}
	if word := argument.BareWord(); word != nil {
		return word.QUOTED_STRING() != nil
	}
	condition := argument.Condition()
	if condition == nil || condition.FieldName() == nil || condition.ComparisonOp() == nil || condition.Value() == nil || condition.Value().QUOTED_STRING() == nil {
		return false
	}
	operator := condition.ComparisonOp().GetText()
	return operator == "=" || operator == "!="
}

func (b *splDataflowBuilder) opaque(stage *DataflowStage, input string) {
	stage.Effect = "opaque"
	stage.BindingIDs = nil
	stage.OutputScopeID = b.scope("opaque", input, nil, nil)
	b.diagnostic("unsupported_stage_dataflow", stage.ID, "unsupported field scope for "+stage.Command)
}

func cloneFieldBindingRef(ref *FieldBindingRef, budget *parseBudget) *FieldBindingRef {
	if ref == nil {
		return nil
	}
	budget.reserveOutput(1)
	copy := *ref
	return &copy
}

func effectiveFieldBindingIdentity(ref *FieldBindingRef, pending pendingFieldBinding) string {
	if ref != nil {
		return fieldBindingIdentity(ref)
	}
	if !pending.valid {
		return "0"
	}
	return fieldBindingIdentity(&pending.value)
}

func materializeFieldBindingRef(ref **FieldBindingRef, pending *pendingFieldBinding, budget *parseBudget) {
	if !pending.valid {
		return
	}
	budget.reserveOutput(1)
	value := pending.value
	*ref = &value
	*pending = pendingFieldBinding{}
}

func materializeOperandBindings(operand *Operand, budget *parseBudget) {
	if operand == nil {
		return
	}
	budget.step()
	materializeFieldBindingRef(&operand.FieldBinding, &operand.pendingFieldBinding, budget)
	for i := range operand.Items {
		materializeOperandBindings(&operand.Items[i], budget)
	}
}

func materializeConditionBindings(conditions []Condition, budget *parseBudget) {
	for i := range conditions {
		budget.step()
		materializeFieldBindingRef(&conditions[i].FieldBinding, &conditions[i].pendingFieldBinding, budget)
		materializeOperandBindings(conditions[i].LHS, budget)
		materializeOperandBindings(conditions[i].RHS, budget)
	}
}

func cloneQueryDataflow(flow *QueryDataflow, budget *parseBudget) *QueryDataflow {
	if flow == nil {
		return nil
	}
	budget.reserveOutput(1 + len(flow.Scopes) + len(flow.Stages) + len(flow.Bindings) + len(flow.Diagnostics))
	copy := *flow
	copy.Scopes = append([]FieldScope(nil), flow.Scopes...)
	for i := range copy.Scopes {
		budget.step()
		copy.Scopes[i].BindingIDs = cloneSemanticStrings(flow.Scopes[i].BindingIDs, budget)
		copy.Scopes[i].RemovedFields = cloneSemanticStrings(flow.Scopes[i].RemovedFields, budget)
	}
	copy.Stages = append([]DataflowStage(nil), flow.Stages...)
	for i := range copy.Stages {
		budget.step()
		budget.reserveOutput(len(flow.Stages[i].Inputs))
		copy.Stages[i].Inputs = append([]ScopeReference(nil), flow.Stages[i].Inputs...)
		copy.Stages[i].BindingIDs = cloneSemanticStrings(flow.Stages[i].BindingIDs, budget)
	}
	copy.Bindings = append([]FieldBinding(nil), flow.Bindings...)
	copy.Diagnostics = append([]DataflowDiagnostic(nil), flow.Diagnostics...)
	return &copy
}

func finalizeDataflow(result *ParseResult, budget *parseBudget) error {
	if result == nil || result.Dataflow == nil {
		return nil
	}
	flow := result.Dataflow
	scopes := make(map[string]FieldScope, len(flow.Scopes))
	stages := make(map[string]DataflowStage, len(flow.Stages))
	bindings := make(map[string]FieldBinding, len(flow.Bindings))
	for _, scope := range flow.Scopes {
		budget.step()
		if scope.ID == "" {
			return fmt.Errorf("empty scope ID")
		}
		if _, exists := scopes[scope.ID]; exists {
			return fmt.Errorf("duplicate scope %s", scope.ID)
		}
		scopes[scope.ID] = scope
	}
	for _, stage := range flow.Stages {
		budget.step()
		if stage.ID == "" || stage.Source == "" {
			return fmt.Errorf("invalid stage source or ID")
		}
		if _, exists := stages[stage.ID]; exists {
			return fmt.Errorf("duplicate stage %s", stage.ID)
		}
		stages[stage.ID] = stage
	}
	for _, binding := range flow.Bindings {
		budget.step()
		if binding.ID == "" {
			return fmt.Errorf("empty binding ID")
		}
		if _, exists := bindings[binding.ID]; exists {
			return fmt.Errorf("duplicate binding %s", binding.ID)
		}
		bindings[binding.ID] = binding
		if _, ok := stages[binding.StageID]; !ok {
			return fmt.Errorf("binding %s has missing stage", binding.ID)
		}
		if _, ok := scopes[binding.InputScopeID]; !ok {
			stage := stages[binding.StageID]
			if binding.Kind != "generated" || binding.InputScopeID != "" || len(stage.Inputs) != 0 || scopes[stage.OutputScopeID].ParentID != "" {
				return fmt.Errorf("binding %s has missing input scope", binding.ID)
			}
		}
	}
	if _, ok := scopes[flow.OutputScopeID]; !ok {
		return fmt.Errorf("missing output scope")
	}
	visit := make(map[string]uint8, len(scopes))
	var checkParent func(string) error
	checkParent = func(id string) error {
		budget.step()
		if visit[id] == 1 {
			return fmt.Errorf("scope cycle at %s", id)
		}
		if visit[id] == 2 {
			return nil
		}
		visit[id] = 1
		scope := scopes[id]
		if scope.ParentID != "" {
			if _, ok := scopes[scope.ParentID]; !ok {
				return fmt.Errorf("scope %s has missing parent", id)
			}
			if err := checkParent(scope.ParentID); err != nil {
				return err
			}
		}
		for _, bindingID := range scope.BindingIDs {
			budget.step()
			if _, ok := bindings[bindingID]; !ok {
				return fmt.Errorf("scope %s has missing binding", id)
			}
		}
		visit[id] = 2
		return nil
	}
	for id := range scopes {
		if err := checkParent(id); err != nil {
			return err
		}
	}
	for _, scope := range flow.Scopes {
		for _, bindingID := range scope.BindingIDs {
			budget.step()
			binding := bindings[bindingID]
			if binding.InputScopeID == scope.ID {
				return fmt.Errorf("binding %s reads its own scope", bindingID)
			}
		}
	}
	for _, stage := range flow.Stages {
		budget.step()
		if _, ok := scopes[stage.OutputScopeID]; !ok {
			return fmt.Errorf("stage %s has missing output scope", stage.ID)
		}
		for _, id := range stage.BindingIDs {
			if binding, ok := bindings[id]; !ok || binding.StageID != stage.ID {
				return fmt.Errorf("stage %s has invalid binding", stage.ID)
			}
		}
		for _, input := range stage.Inputs {
			if input.QueryPath == "" {
				if _, ok := scopes[input.ScopeID]; !ok {
					return fmt.Errorf("stage %s has missing local input", stage.ID)
				}
				continue
			}
			child, err := resolveDataflowPath(result, input.QueryPath, budget)
			if err != nil || child == nil || child.Dataflow == nil || child.Dataflow.OutputScopeID != input.ScopeID {
				return fmt.Errorf("stage %s has invalid child input %s", stage.ID, input.QueryPath)
			}
		}
	}
	lineage := make(map[string][]string, len(scopes))
	for _, scope := range flow.Scopes {
		budget.step()
		if scope.ParentID != "" {
			lineage[scope.ID] = append(lineage[scope.ID], scope.ParentID)
		}
		for _, id := range scope.BindingIDs {
			lineage[scope.ID] = append(lineage[scope.ID], bindings[id].InputScopeID)
		}
	}
	for _, stage := range flow.Stages {
		budget.step()
		for _, input := range stage.Inputs {
			if input.QueryPath == "" {
				lineage[stage.OutputScopeID] = append(lineage[stage.OutputScopeID], input.ScopeID)
			}
		}
	}
	lineageState := make(map[string]uint8, len(scopes))
	var checkLineage func(string) error
	checkLineage = func(id string) error {
		budget.step()
		if lineageState[id] == 1 {
			return fmt.Errorf("scope/input lineage cycle at %s", id)
		}
		if lineageState[id] == 2 {
			return nil
		}
		lineageState[id] = 1
		for _, input := range lineage[id] {
			if err := checkLineage(input); err != nil {
				return err
			}
		}
		lineageState[id] = 2
		return nil
	}
	for id := range scopes {
		if err := checkLineage(id); err != nil {
			return err
		}
	}
	checkRef := func(ref *FieldBindingRef) error {
		if ref == nil {
			return nil
		}
		budget.step()
		if _, ok := scopes[ref.ScopeID]; !ok {
			return fmt.Errorf("field reference has missing scope %s", ref.ScopeID)
		}
		if ref.Kind == "binding" {
			if _, ok := bindings[ref.BindingID]; !ok {
				return fmt.Errorf("field reference has missing binding %s", ref.BindingID)
			}
		} else if ref.BindingID != "" {
			return fmt.Errorf("nonbinding reference has binding ID")
		}
		return nil
	}
	var checkOperand func(*Operand) error
	checkOperand = func(operand *Operand) error {
		if operand == nil {
			return nil
		}
		if err := checkRef(operand.FieldBinding); err != nil {
			return err
		}
		for i := range operand.Items {
			if err := checkOperand(&operand.Items[i]); err != nil {
				return err
			}
		}
		return nil
	}
	for _, condition := range result.Conditions {
		budget.step()
		if condition.StageID == "" {
			continue
		} // resource compatibility conditions are not event leaves.
		if _, ok := stages[condition.StageID]; !ok {
			return fmt.Errorf("condition has missing stage")
		}
		if _, ok := scopes[condition.InputScopeID]; !ok {
			return fmt.Errorf("condition has missing scope")
		}
		if err := checkRef(condition.FieldBinding); err != nil {
			return err
		}
		if err := checkOperand(condition.LHS); err != nil {
			return err
		}
		if err := checkOperand(condition.RHS); err != nil {
			return err
		}
	}
	var checkExpression func(*ConditionExpression) error
	checkExpression = func(expression *ConditionExpression) error {
		if expression == nil {
			return nil
		}
		budget.step()
		if scalar := expression.Scalar; scalar != nil {
			if _, ok := stages[scalar.StageID]; !ok {
				return fmt.Errorf("scalar has missing stage %s", scalar.StageID)
			}
			if _, ok := scopes[scalar.InputScopeID]; !ok {
				return fmt.Errorf("scalar has missing input scope %s", scalar.InputScopeID)
			}
		}
		for _, child := range expression.Children {
			if err := checkExpression(child); err != nil {
				return err
			}
		}
		return nil
	}
	if err := checkExpression(result.Expression); err != nil {
		return err
	}
	for _, aggregation := range result.Aggregations {
		budget.step()
		if aggregation.StageID == "" {
			continue
		} // legacy unsupported aggregation command.
		if _, ok := stages[aggregation.StageID]; !ok {
			return fmt.Errorf("aggregation has missing stage")
		}
		if _, ok := bindings[aggregation.BindingID]; !ok {
			return fmt.Errorf("aggregation has missing binding")
		}
	}
	return nil
}

func finalizeSPLDataflowResult(result *ParseResult, budget *parseBudget) *ParseResult {
	if err := finalizeDataflow(result, budget); err != nil {
		return &ParseResult{Conditions: []Condition{}, Commands: []string{}, Errors: []string{"dataflow integrity failed: " + err.Error()}}
	}
	return result
}

func resolveDataflowPath(result *ParseResult, path string, budget *parseBudget) (*ParseResult, error) {
	parts := strings.Split(path, "/")
	if len(parts)%2 != 0 {
		return nil, fmt.Errorf("invalid query path %q", path)
	}
	for i := 0; i < len(parts); i += 2 {
		budget.step()
		index, err := strconv.Atoi(parts[i+1])
		if err != nil || index < 0 {
			return nil, fmt.Errorf("invalid query path %q", path)
		}
		switch parts[i] {
		case "joins":
			if result == nil || index >= len(result.Joins) {
				return nil, fmt.Errorf("missing join %d", index)
			}
			result = result.Joins[index].Subsearch
		case "subsearches":
			if result == nil || index >= len(result.Subsearches) {
				return nil, fmt.Errorf("missing subsearch %d", index)
			}
			result = result.Subsearches[index]
		default:
			return nil, fmt.Errorf("invalid query path %q", path)
		}
		if result == nil {
			return nil, fmt.Errorf("nil child at %q", path)
		}
	}
	return result, nil
}

// closedDataflowOutputFields enumerates a finite output schema without mutating
// scopes or bindings. Walk newest to oldest so later assignments/removals win,
// just as lookup does. An opaque/input boundary leaves the schema unknown; a
// later closed projection can still establish one despite earlier diagnostics.
func closedDataflowOutputFields(flow *QueryDataflow, budget *parseBudget) (map[string]bool, bool) {
	if flow == nil {
		return nil, false
	}
	scopes := make(map[string]FieldScope, len(flow.Scopes))
	for _, scope := range flow.Scopes {
		budget.step()
		scopes[scope.ID] = scope
	}
	bindings := make(map[string]FieldBinding, len(flow.Bindings))
	for _, binding := range flow.Bindings {
		budget.step()
		bindings[binding.ID] = binding
	}
	fields := make(map[string]bool)
	decided := make(map[string]bool)
	id := flow.OutputScopeID
	for hops := 0; id != "" && hops < len(scopes); hops++ {
		budget.step()
		scope, ok := scopes[id]
		if !ok || (scope.Mode != "closed" && scope.Mode != "inherit") {
			return nil, false
		}
		for i := len(scope.BindingIDs) - 1; i >= 0; i-- {
			budget.step()
			binding, exists := bindings[scope.BindingIDs[i]]
			if !exists {
				return nil, false
			}
			if !decided[binding.Field] {
				decided[binding.Field] = true
				fields[binding.Field] = true
			}
		}
		if scope.Mode == "closed" {
			return fields, true
		}
		for _, removed := range scope.RemovedFields {
			budget.step()
			decided[removed] = true
		}
		id = scope.ParentID
	}
	return nil, false
}

// splUnmodeledPipelineCommand distinguishes the command-shaped part of the
// search fallback from real field predicates and quoted/fulltext searches.
// Scope is local to each query; an initial implicit search remains a search.
func splUnmodeledPipelineCommand(ctx IPipelineStageContext, budget *parseBudget) string {
	search := ctx.SearchCommand()
	if search == nil || !implicitPipelineCommand(search, budget) || search.SearchExpression() == nil {
		return ""
	}
	var first ISearchTermContext
	for _, child := range search.SearchExpression().GetChildren() {
		budget.step()
		if _, logical := child.(ILogicalOpContext); logical {
			return ""
		}
		if term, ok := child.(ISearchTermContext); ok {
			if first == nil {
				first = term
			} else if term.GetStart().GetStart() == first.GetStop().GetStop()+1 {
				return ""
			}
		}
	}
	if first != nil && first.BareWord() != nil && first.BareWord().IDENTIFIER() != nil {
		name := strings.ToLower(first.BareWord().IDENTIFIER().GetText())
		// These names have existing resource contracts or stricter
		// dedicated recognizers; do not bypass their validation with fallback metadata.
		if name == "outputlookup" || name == "collect" || name == "regex" || name == "reverse" || name == "filldown" {
			return ""
		}
		return name
	}
	return ""
}

// Unresolved macros can expand to arbitrary SPL, including pipeline commands.
// Visit only this search's terms; child queries own their own field scopes.
func splSearchCommandMacro(ctx IPipelineStageContext, budget *parseBudget) bool {
	search := ctx.SearchCommand()
	if search == nil || search.SearchExpression() == nil {
		return false
	}
	var containsMacro func(antlr.Tree) bool
	containsMacro = func(node antlr.Tree) bool {
		budget.step()
		if _, nested := node.(ISubsearchContext); nested {
			return false
		}
		if term, ok := node.(ISearchTermContext); ok && term.MACRO() != nil {
			return true
		}
		for _, child := range node.GetChildren() {
			if containsMacro(child) {
				return true
			}
		}
		return false
	}
	return containsMacro(search.SearchExpression())
}

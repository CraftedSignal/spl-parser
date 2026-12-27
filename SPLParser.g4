parser grammar SPLParser;

options { tokenVocab=SPLLexer; }

@members {
func (p *SPLParser) validateDedupCount(ctx IDedupCommandContext) { validateDedupCount(p, ctx) }
func (p *SPLParser) validateSortCount(ctx ISortCommandContext) { validateSortCount(p, ctx) }
func (p *SPLParser) validateEventstatsOptions(ctx IEventstatsCommandContext) {
    validateEventstatsOptions(p, ctx)
}
func (p *SPLParser) validateStatsAliasReuse(ctx IStatsCommandContext) bool {
    return validateStatsAliasReuse(p, ctx)
}
func (p *SPLParser) isLookupOutput() bool {
    token := p.GetTokenStream().LT(1)
    text := token.GetText()
    if text != "OUTPUT" && text != "OUTPUTNEW" { return false }
    // Reserve only the standalone marker, not a supported field-name prefix.
    switch p.GetTokenStream().LT(2).GetTokenType() {
    case SPLParserMINUS, SPLParserCOLON, SPLParserLBRACE, SPLParserLBRACKET, SPLParserWILDCARD:
        return false
    }
    return true
}

func (p *SPLParser) validateArithmeticBoundaries(ctx IQueryContext) {
    validateArithmeticExpressionBoundaries(p, ctx)
}

// FROM is a generating pipeline stage only when it owns an actual pipe.
func (p *SPLParser) isFromStagePiped() bool {
    token := p.GetTokenStream().LT(1)
    return token.GetTokenIndex() > 0 && p.GetTokenStream().Get(token.GetTokenIndex()-1).GetTokenType() == SPLParserPIPE
}

func (p *SPLParser) isMstatsSpanOption() bool {
    tokens := p.GetTokenStream()
    if tokens.LT(1).GetText() != "span" || tokens.LT(2).GetText() != "=" {
        return false
    }
    return tokens.LT(3).GetTokenType() == SPLParserTIME_SPAN || tokens.LT(3).GetText() == "auto"
}
func (p *SPLParser) isMstatsEveryOption() bool {
    tokens := p.GetTokenStream()
    return tokens.LT(1).GetText() == "every" && tokens.LT(2).GetText() == "=" && tokens.LT(3).GetTokenType() == SPLParserTIME_SPAN
}
func (p *SPLParser) isMstatsAutoSpan() bool {
    return p.GetTokenStream().LT(1).GetText() == "auto"
}
func (p *SPLParser) isMstatsSpanOptionInWhere() bool {
    if !p.isMstatsSpanOption() {
        return false
    }
    _, ok := p.GetParserRuleContext().GetParent().(*MstatsCommandContext)
    return ok
}

func (p *SPLParser) isSearchListNumericWildcard() bool {
    return searchListNumericWildcard(p)
}
func (p *SPLParser) isSearchListPattern() bool { return searchListPattern(p) }
func (p *SPLParser) isSearchListPatternPartAdjacent() bool { return isSearchListPatternPartAdjacent(p) }

func (p *SPLParser) isSearchTermContext() bool {
    return p.isSearchOwner(p.GetParserRuleContext(), false, false, false)
}

// The caller chooses whether a search-expression owner is admissible and
// whether enclosing query/WHERE/EVAL owners terminate the search.
func (p *SPLParser) isSearchOwner(ctx antlr.ParserRuleContext, allowExpression, stopAtOwner, charge bool) bool {
    for ctx != nil {
        if charge {
            if bounded, ok := p.GetTokenStream().(*budgetTokenStream); ok { bounded.budget.step() }
        }
        switch ctx.GetRuleIndex() {
        case SPLParserRULE_searchTerm:
            return true
        case SPLParserRULE_searchExpression:
            if allowExpression { return true }
        case SPLParserRULE_whereCommand, SPLParserRULE_evalAssignment, SPLParserRULE_evalCommand, SPLParserRULE_query:
            if stopAtOwner { return false }
        }
        parent, ok := ctx.GetParent().(antlr.ParserRuleContext)
        if !ok { return false }
        ctx = parent
    }
    return false
}

func (p *SPLParser) isSignedSearchEntry() bool {
    return p.isSearchOwner(p.GetParserRuleContext(), true, true, true)
}

// A signed SEARCH number owns exactly the adjacent sign and NUMBER token.
// Do not split a longer contiguous bare value into a numeric comparison and
// an implicit keyword term. Quoted values and time spans keep their own rules.
func (p *SPLParser) isSignedSearchNumber(ctx *SignedSearchValueContext) bool {
    if ctx == nil || !p.isSearchOwner(ctx, false, true, true) { return false }
    sign, number, next := p.GetTokenStream().LT(1), p.GetTokenStream().LT(2), p.GetTokenStream().LT(3)
    if (sign.GetTokenType() != SPLParserMINUS && sign.GetTokenType() != SPLParserPLUS) ||
        number.GetTokenType() != SPLParserNUMBER || sign.GetStop()+1 != number.GetStart() {
        return false
    }
    if next.GetTokenType() == antlr.TokenEOF || number.GetStop()+1 < next.GetStart() { return true }
    switch next.GetTokenType() {
    case SPLParserRPAREN, SPLParserRBRACKET, SPLParserPIPE:
        return true
    }
    return false
}

func (p *SPLParser) isQuotedSearchField() bool {
    token := p.GetTokenStream().LT(1)
    text := token.GetText()
    return token.GetTokenType() == SPLParserQUOTED_STRING && len(text) > 0 && text[0] == '"'
}

func (p *SPLParser) isUppercaseBooleanOperator() bool {
    text := p.GetTokenStream().LT(1).GetText()
    return text == "AND" || text == "OR" || text == "NOT" || text == "XOR"
}

// SPL boolean operators are case-sensitive. Lowercase and mixed-case spellings
// remain search words in a search expression, where adjacent terms are ANDed.
func (p *SPLParser) isSearchBooleanWord() bool {
    token := p.GetTokenStream().LT(1)
    switch token.GetTokenType() {
    case SPLParserAND:
        return token.GetText() != "AND"
    case SPLParserOR:
        return token.GetText() != "OR"
    case SPLParserNOT:
        return token.GetText() != "NOT"
    case SPLParserXOR:
        return token.GetText() != "XOR"
    default:
        return false
    }
}

func (p *SPLParser) chartValidAggregator(ctx IChartAggregatorContext) { chartValidAggregator(p, ctx) }
func (p *SPLParser) validateTimechartSpan(ctx ITimechartOptionContext) { validateTimechartSpan(p, ctx) }
func (p *SPLParser) chartValidEvaluations(ctx IChartCommandContext) { chartValidEvaluations(p, ctx) }
func (p *SPLParser) chartValidSparkline(ctx IChartSparklineContext) { chartValidSparkline(p, ctx) }
func (p *SPLParser) chartValidSeriesReducer(ctx IChartSeriesReducerContext) { chartValidSeriesReducer(p, ctx) }
func (p *SPLParser) chartValidBin(ctx IBucketOptionContext) { chartValidBin(p, ctx) }
func (p *SPLParser) chartInteger() bool { return chartInteger(p) }
func (p *SPLParser) chartWord(names ...string) bool { return chartWord(p, names...) }
func (p *SPLParser) chartValidOption(ctx IChartOptionContext) { chartValidOption(p, ctx) }

func (p *SPLParser) isTimechartWeekSnap() bool { return isTimechartWeekSnap(p) }
func (p *SPLParser) isTimechartWeekday() bool { return p.GetTokenStream().LT(-1).GetStop()+1 == p.GetTokenStream().LT(1).GetStart() }

func (p *SPLParser) isTimechartSeriesReducer() bool { return isTimechartSeriesReducer(p) }
func (p *SPLParser) isTimechartSeriesNotin() bool { return timechartSeriesWord(p, "notin") }
func (p *SPLParser) isTimechartSeriesRank() bool { return isTimechartSeriesRank(p) }
func (p *SPLParser) validateTimechartSeriesReducer(ctx ITimechartSeriesReducerContext) { validateTimechartSeriesReducer(p, ctx) }

func (p *SPLParser) isBinLogSpan(n int) bool { return isBinLogSpan(p, n) }
func (p *SPLParser) validateBinOptionBoundary(ctx IBucketOptionContext) { validateBinOptionBoundary(p, ctx) }
func (p *SPLParser) isBinAlignment() bool { return isBinAlignment(p) }
func (p *SPLParser) isBinAlignOffset() bool { return isBinAlignOffset(p) }

func (p *SPLParser) spathMayUsePositional() bool {
    return spathMayUsePositional(p)
}

func (p *SPLParser) spathMayUseNamedOption() bool {
    return spathMayUseNamedOption(p)
}

func (p *SPLParser) validateSpathPath(ctx ISpathPathContext) {
    validateSpathPath(p, ctx)
}

func (p *SPLParser) isArithmeticPathSuffix() bool {
    return validArithmeticPathSuffix(p.GetTokenStream())
}

// An operand cannot be glued to a completed suffix/call and silently become
// an implicit Boolean conjunction. Whitespace/comments and explicit operators
// remain valid expression boundaries.
func (p *SPLParser) hasArithmeticSuffixBoundary() bool {
    previous, next := p.GetTokenStream().LT(-1), p.GetTokenStream().LT(1)
    if next.GetTokenType() == antlr.TokenEOF || previous.GetStop()+1 < next.GetStart() { return true }
    if next.GetTokenType() == SPLParserREST_PATH { return p.isArithmeticPathSuffix() }
    switch next.GetTokenType() {
    case SPLParserPLUS, SPLParserMINUS, SPLParserDOT, SPLParserWILDCARD, SPLParserSLASH, SPLParserPERCENT,
        SPLParserEQ, SPLParserNEQ, SPLParserLT, SPLParserGT, SPLParserLTE, SPLParserGTE,
        SPLParserAND, SPLParserOR, SPLParserXOR, SPLParserRPAREN, SPLParserRBRACKET, SPLParserCOMMA, SPLParserPIPE:
        return true
    }
    return false
}

// Only an unconnected top-level option ends head's stopping expression.
// Inside parentheses, function arguments or a subsearch it remains a field.
func (p *SPLParser) isHeadOptionName() bool {
    if p.GetTokenStream().LT(2).GetTokenType() != SPLParserEQ { return false }
    name := p.GetTokenStream().LT(1).GetText()
    option := false
    for _, candidate := range []string{"limit", "null", "keeplast"} {
        if len(name) != len(candidate) { continue }
        equal := true
        for i := range candidate { if name[i] | 0x20 != candidate[i] { equal = false; break } }
        option = option || equal
    }
    return option
}

func (p *SPLParser) isHeadOptionBoundary() bool {
    if !p.isHeadOptionName() { return false }
    for ctx := p.GetParserRuleContext(); ctx != nil; {
        switch ctx.GetRuleIndex() {
        case SPLParserRULE_primaryExpression, SPLParserRULE_subsearch:
            return false
        case SPLParserRULE_headCommand:
            return true
        }
        parent, ok := ctx.GetParent().(antlr.ParserRuleContext)
        if !ok { return false }
        ctx = parent
    }
    return false
}

// Append option names are contextual, so fields with these names stay legal.
func (p *SPLParser) isAppendOption() bool {
    switch p.GetTokenStream().LT(1).GetText() {
    case "extendtimerange", "maxtime", "maxout":
        return true
    default:
        return false
    }
}

// Option names stay contextual; unknown assignments cannot silently become
// transaction options when they might be implicit boundary-search predicates.
func (p *SPLParser) isTransactionOption() bool {
    name := p.GetTokenStream().LT(1).GetText()
    for _, candidate := range []string{"connected", "delim", "endswith", "keepevicted", "keeporphans", "maxevents", "maxopenevents", "maxopentxn", "maxpause", "maxspan", "mvlist", "mvraw", "nullstr", "startswith", "unifyends", "name", "match"} {
        if len(name) != len(candidate) { continue }
        equal := true
        for i := range candidate { if name[i] | 0x20 != candidate[i] { equal = false; break } }
        if equal { return true }
    }
    return false
}

func (p *SPLParser) isTransactionMvlist() bool {
    name := p.GetTokenStream().LT(1).GetText()
    if len(name) != 6 { return false }
    for i, c := range []byte("mvlist") { if name[i] | 0x20 != c { return false } }
    return true
}

func (p *SPLParser) isTransactionOptionAssignment() bool {
    return p.GetTokenStream().LA(2) == SPLParserEQ && p.isTransactionOption()
}

// Keep the documented option local to mvexpand, without a global keyword.
func (p *SPLParser) isMvexpandLimit() bool {
    name := p.GetTokenStream().LT(1).GetText()
    if len(name) != 5 {
        return false
    }
    for i, c := range []byte("limit") {
        if name[i] | 0x20 != c {
            return false
        }
    }
    for _, c := range p.GetTokenStream().LT(3).GetText() {
        if c < '0' || c > '9' {
            return false
        }
    }
    return true
}

// A bare sortby ends a dedup grouping list only when a sort key follows.
// A lone sortby and quoted "sortby" remain ordinary field names.
func (p *SPLParser) isDedupSortby() bool {
    stream := p.GetTokenStream()
    return stream.LT(1).GetText() == "sortby" && (stream.LA(2) == SPLParserPLUS || stream.LA(2) == SPLParserMINUS)
}

func (p *SPLParser) isDedupFieldBoundary() bool {
    ctx := p.GetParserRuleContext()
    if _, ok := ctx.GetParent().(*DedupCommandContext); !ok { return false }
    return p.isDedupSortby()
}

// Comparison wrappers are local sort syntax, not arbitrary eval calls.
func (p *SPLParser) isSortFieldWrapper() bool {
    token := p.GetTokenStream().LT(1)
    width := token.GetStop() - token.GetStart() + 1
    if width < 2 || width > 4 {
        return false
    }
    switch token.GetText() {
    case "auto", "str", "ip", "num":
        return true
    default:
        return false
    }
}

// Direction is contextual after the mandatory sort field list.
func (p *SPLParser) isSortDirection() bool {
    token := p.GetTokenStream().LT(1)
    width := token.GetStop() - token.GetStart() + 1
    if width != 1 && width != 4 {
        return false
    }
    text := token.GetText()
    return text == "d" || text == "desc"
}

}

// Entry point: a query must span the whole input. subsearch reuses query
// inside brackets, so the end-of-input check lives in its own rule.
root
    : query EOF
    ;

// Queries can optionally start with | for generating commands like tstats, inputlookup
query
    : PIPE? pipelineStage (PIPE pipelineStage)* {p.validateArithmeticBoundaries($ctx)}
    ;

// Prefer WHERE before implicit search: where in(...) is a command, not a
// search condition on a field named "where". Explicit search keeps field roles.
// A single stage in the pipeline
pipelineStage
@after {analyzeMakeresultsStage(p, $ctx); analyzeOutputcsvStage(p, $ctx)}
    : whereCommand
    | searchCommand
    | evalCommand
    | statsCommand
    | tableCommand
    | fieldsCommand
    | renameCommand
    | rexCommand
    | dedupCommand
    | sortCommand
    | headCommand
    | tailCommand
    | topCommand
    | rareCommand
    | lookupCommand
    | joinCommand
    | appendCommand
    | transactionCommand
    | spathCommand
    | eventstatsCommand
    | streamstatsCommand
    | timechartCommand
    | chartCommand
    | fillnullCommand
    | makemvCommand
    | mvexpandCommand
    | formatCommand
    | convertCommand
    | bucketCommand
    | restCommand
    | tstatsCommand
    | fromCommand
    | mstatsCommand
    | inputlookupCommand
    | fieldformatCommand
    | autoregressCommand
    | accumCommand
    | genericCommand
    ;

// These streaming commands have event-dependent outputs that the current
// lineage model cannot represent. Keep documented arguments in the parse tree
// so dataflow can fail closed instead of treating them as search predicates.
autoregressCommand
    : AUTOREGRESS fieldName
      (AS fieldName (IDENTIFIER EQ NUMBER)? | IDENTIFIER EQ NUMBER (MINUS NUMBER)?)?
    ;

accumCommand
    : ACCUM fieldName (AS fieldName)?
    ;

// Search command (implicit or explicit)
searchCommand
    : SEARCH? searchExpression
    ;

// Where command
whereCommand
    : WHERE expression
    ;

// Eval command
evalCommand
    : EVAL evalAssignment (COMMA evalAssignment)*
    ;

evalAssignment
    : (fieldName | QUOTED_STRING) EQ expression
    ;

// Fieldformat command: fieldformat <field>=<eval-expression>
// Changes how a field is shown, not its value.
fieldformatCommand
    : FIELDFORMAT (fieldName | QUOTED_STRING) EQ expression
    ;

// Stats command
statsCommand
locals [bool invalidAliasReuse]
    : STATS streamstatsOption* statsFunction (COMMA? statsFunction)* (BY fieldList)? streamstatsOption*
      {$invalidAliasReuse = p.validateStatsAliasReuse($ctx)}
    ;

statsFunction
    : IDENTIFIER LPAREN expression? RPAREN (AS (fieldName | QUOTED_STRING))?  // count(), sum(bytes)
    | IDENTIFIER (AS (fieldName | QUOTED_STRING))?                             // count, dc(distinct count) without parens
    ;

// Table command
tableCommand
    : TABLE fieldList
    ;

// Fields command
fieldsCommand
    : FIELDS (PLUS | MINUS)? fieldList
    ;

// Rename command (rename <wc-field> AS <wc-field>..., commas optional)
renameCommand
@after {validateRenameCommand(p, $ctx)}
    : RENAME renameSpec (COMMA? renameSpec)*
    ;

renameSpec
    : (renameWildcardOperand | fieldName | QUOTED_STRING) AS (renameWildcardOperand | fieldName | QUOTED_STRING)
    ;

// Rename-local candidates; the controller authenticates ASCII word segments
// and token adjacency before any authored-count or concrete-name policy.
renameWildcardOperand
    : WILDCARD fieldNameBase
    | fieldNameBase (WILDCARD fieldNameBase)+ WILDCARD?
    | {p.GetTokenStream().LT(1).GetStop()+1 == p.GetTokenStream().LT(2).GetStart()}? fieldNameBase WILDCARD
    | fieldNameBase (BACKSLASH BACKSLASH)+ COLON WILDCARD fieldNameBase?
    | fieldNameBase COLON WILDCARD fieldNameBase?
    ;

// Rex command
rexCommand
    : REX (rexOption)* (QUOTED_STRING | fieldName EQ QUOTED_STRING)? (rexOption)*
    ;

rexOption
    : IDENTIFIER EQ (QUOTED_STRING | fieldName | NUMBER)
    ;

// Dedup command
dedupCommand
@after {p.validateDedupCount($ctx)}
    : DEDUP NUMBER? dedupOption* fieldList dedupOption* dedupSortby?
    ;

dedupOption
    : IDENTIFIER EQ (QUOTED_STRING | fieldName | NUMBER)
    ;

dedupSortby
    : {p.isDedupSortby()}? IDENTIFIER dedupSortField (COMMA? dedupSortField)*
    ;

dedupSortField
    : (PLUS | MINUS) (sortFieldWrapper | fieldOrQuoted)
    ;

// Sort command: sort [<count> | limit=<int>] <sort-by-clause>, ...
sortCommand
@after {p.validateSortCount($ctx)}
    : SORT (NUMBER | IDENTIFIER EQ NUMBER)? sortField (COMMA sortField)* sortDirection?
    ;

sortDirection
    : {p.isSortDirection()}? IDENTIFIER
    ;

sortField
    : (PLUS | MINUS)? (sortFieldWrapper | fieldOrQuoted)
    ;

sortFieldWrapper
    : {p.isSortFieldWrapper()}? IDENTIFIER LPAREN fieldOrQuoted RPAREN
    ;

// Head returns a prefix of the stream, optionally bounded by an eval expression.
headCommand
    : HEAD NUMBER? headOption* expression? headOption*
    ;

headOption
    : {p.isHeadOptionName()}? IDENTIFIER EQ (NUMBER | IDENTIFIER)
    ;

// Tail command
tailCommand
    : TAIL NUMBER?
    ;

// Top command: options such as limit=20 come before the fields, and may
// also follow the BY clause (top 1 productName by categoryId showperc=f)
topCommand
    : TOP NUMBER? topOption* fieldList (BY fieldList)? topOption*
    ;

topOption
    : IDENTIFIER EQ (QUOTED_STRING | fieldName | NUMBER)
    ;

// Rare command (same options as top, e.g. rare url limit=5)
rareCommand
    : RARE NUMBER? topOption* fieldList (BY fieldList)? topOption*
    ;

// Match and output mappings accept whitespace or comma separators. Preserve
// direct lookupField children/getters while giving the output marker its own role.
lookupCommand
    : LOOKUP lookupOption* IDENTIFIER lookupField (COMMA? lookupField)*
      (lookupOutput lookupField (COMMA? lookupField)*)?
    ;

lookupOutput
    : {p.isLookupOutput()}? IDENTIFIER
    ;

lookupField
    : {!p.isLookupOutput()}? fieldOrQuoted (AS fieldOrQuoted)?
    ;

lookupOption
    : IDENTIFIER EQ (QUOTED_STRING | fieldName | NUMBER)
    ;

// Join command with subsearch
joinCommand
    : JOIN joinOption* (joinAliasWhere | fieldList)? (subsearch | joinDataset)
    ;

// Named right-hand inputs are resources, never implicit event subsearches.
joinDataset
    : (IDENTIFIER | INPUTLOOKUP) COLON fromDatasetName
    ;

joinAliasWhere
    : WHERE joinAliasPair+
    ;

joinAliasPair
    : fieldOrQuoted EQ fieldOrQuoted
    ;

joinOption
    : IDENTIFIER EQ (QUOTED_STRING | fieldName | NUMBER)
    ;

// SPL append accepts subsearch processing options before the bracketed query.
// These are execution controls, not predicates on either result stream.
appendCommand
    : APPEND appendOption* subsearch
    ;

appendOption
    : {p.isAppendOption()}? IDENTIFIER EQ (NUMBER | IDENTIFIER)
    ;

// Transaction grouping fields are optional; assignment lookahead distinguishes
// options from grouping fields that happen to have option names.
transactionCommand
    : TRANSACTION fieldList? transactionOption*
    ;

// Keep transaction search predicates in their own syntax tree: they select
// transaction boundaries, not events in the outer search pipeline.
transactionOption
    : {p.isTransactionMvlist()}? IDENTIFIER EQ transactionMvlistValue
    | {p.isTransactionOption()}? (IDENTIFIER | MATCH) EQ transactionOptionValue
    ;

// Rendering selectors belong to mvlist, never to the command's grouping fields.
// A recognized assignment starts the next option; unknown assignments fail EOF.
transactionMvlistValue
    : fieldOrQuoted ({!p.isTransactionOptionAssignment()}? COMMA? fieldOrQuoted)*
    ;

transactionOptionValue
    : transactionSearchTerm (logicalOp transactionSearchTerm)*
    | fieldName
    | MINUS? NUMBER
    | TIME_SPAN
    ;

transactionSearchExpression
    : transactionSearchTerm (logicalOp? transactionSearchTerm)*
    ;

transactionSearchTerm
    : NOT transactionSearchTerm
    | LPAREN transactionSearchExpression RPAREN
    | fieldName comparisonOp value
    | fieldName IN LPAREN valueList RPAREN
    | functionCall
    | bareWord
    ;

// Spath command
spathCommand
    : SPATH spathOption* ({p.spathMayUsePositional()}? spathPath spathOption*)?
    ;

spathOption
    : {p.spathMayUseNamedOption()}? IDENTIFIER EQ (QUOTED_STRING | fieldName | spathPath)
    ;

// SPL1 permits one unlabeled path between or after the named options.
spathPath
    : (QUOTED_STRING | fieldNameBase spathPathSuffix? (DOT fieldNameBase spathPathSuffix?)*) {p.validateSpathPath($ctx)}
    ;

spathPathSuffix
    : LBRACE (NUMBER | TIME_MODIFIER)? RBRACE
    ;

// Eventstats command
eventstatsCommand
    : EVENTSTATS streamstatsOption* statsFunction (COMMA? statsFunction)* (BY fieldList)? {p.validateEventstatsOptions($ctx)}
    ;

// Streamstats command: options such as window=10 or current=f come before the
// functions and may also follow them or the BY clause
streamstatsCommand
    : STREAMSTATS streamstatsOption* statsFunction (COMMA? statsFunction | streamstatsOption)* (BY fieldList streamstatsOption*)?
    ;

streamstatsOption
    : IDENTIFIER EQ (QUOTED_STRING | fieldName | NUMBER | TIME_SPAN)
    ;

// Timechart command: options such as span=1h before the functions, split-by
// options such as usenull=f after the BY field
timechartCommand
    : TIMECHART (timechartOption)* statsFunction (COMMA? statsFunction)* (BY fieldName timechartOption* timechartSeriesWhere?)?
    ;

// SPL1 series selection is command-local, not a row-filtering where command.
timechartSeriesWhere
    : WHERE {p.isTimechartSeriesReducer()}? timechartSeriesReducer
      ((IN | {p.isTimechartSeriesNotin()}? IDENTIFIER) {p.isTimechartSeriesRank()}? IDENTIFIER
      | (LT | GT) (PLUS | MINUS)? NUMBER)
    ;

// Separate from statsFunction so selector reducers never create output fields.
timechartSeriesReducer
    : IDENTIFIER (LPAREN (fieldName | QUOTED_STRING)? RPAREN)? {p.validateTimechartSeriesReducer($ctx)}
    ;

timechartOption
    : IDENTIFIER EQ ({p.isTimechartWeekSnap()}? timechartWeekSnap | QUOTED_STRING | fieldName | NUMBER | TIME_SPAN)
      {p.validateTimechartSpan($ctx)}
    ;

// An implicit single-week span followed by a weekly snap. Kept in a separate
// rule so existing generated timechartOption accessors remain compatible.
timechartWeekSnap
    : PLUS TIME_SPAN
    | (PLUS | MINUS)? IDENTIFIER TIME_MODIFIER ({p.isTimechartWeekday()}? NUMBER)?
    ;

chartCommand
    : CHART chartOption* chartAggregator?
      (chartEval | chartSparkline | {!p.chartWord("sparkline")}? statsFunction)
      (COMMA? (chartEval | chartSparkline | {!p.chartWord("sparkline")}? statsFunction))*
      (BY chartRowSplit (COMMA? chartColumnSplit)? | OVER chartRowSplit (BY chartColumnSplit)?)?
      chartDedupOption?
      {p.chartValidEvaluations($ctx)}
    ;

// Keep output expressions distinct from ordinary statsFunction contexts: their
// nested calls are ingredients of one output, not additional output columns.
chartEval
    : EVAL? LPAREN expression RPAREN (AS (fieldName | QUOTED_STRING))?
    ;

chartSparkline
    : {p.chartWord("sparkline")}? IDENTIFIER LPAREN chartSparklineReducer
      (COMMA (NUMBER | TIME_SPAN))? RPAREN (AS (fieldName | QUOTED_STRING))?
      {p.chartValidSparkline($ctx)}
    ;

chartSparklineReducer
    : IDENTIFIER (LPAREN (fieldName | QUOTED_STRING | WILDCARD)? RPAREN)?
    ;

chartAggregator
locals [bool complete]
    : {p.chartWord("agg")}? IDENTIFIER EQ IDENTIFIER
      (LPAREN (chartEvaluatedField | {!p.chartWord("eval")}? expression)? RPAREN
      | {p.GetTokenStream().LA(1) != SPLParserLPAREN}?)
      (AS (fieldName | QUOTED_STRING))?
      {p.chartValidAggregator($ctx); $complete = true}
    ;
chartOption
    : ({p.chartWord("limit")}? IDENTIFIER EQ (NUMBER | IDENTIFIER NUMBER?)
      | {p.chartWord("cont", "format", "sep")}? (IDENTIFIER | FORMAT) EQ (QUOTED_STRING | NUMBER | IDENTIFIER))
      {p.chartValidOption($ctx)}
    ;

chartDedupOption
    : {p.chartWord("dedup_splitvals")}? IDENTIFIER EQ {p.chartWord("true", "false", "t", "f", "1", "0")}? (IDENTIFIER | NUMBER)
    ;

chartRowSplit
    : fieldOrQuoted chartBinOption*
    ;

chartColumnSplit
    : fieldOrQuoted chartSplitOption* chartSeriesWhere?
    ;

chartSeriesWhere
    : WHERE chartSeriesReducer
      ((IN | {p.isTimechartSeriesNotin()}? IDENTIFIER) {p.isTimechartSeriesRank()}? IDENTIFIER
      | (LT | GT) (PLUS | MINUS)? NUMBER)
    ;

// A chart selector accepts a field or an explicit evaluated field. It is not
// an output stats function and must never leak predicates from its eval body.
chartSeriesReducer
    : IDENTIFIER (LPAREN (fieldName | QUOTED_STRING | chartEvaluatedField)? RPAREN)?
      {p.chartValidSeriesReducer($ctx)}
    ;

chartEvaluatedField
    : EVAL LPAREN expression RPAREN
    ;

chartBinOption
    : {p.chartWord("start", "end")}? IDENTIFIER EQ (PLUS | MINUS)? NUMBER
    | {p.chartWord("bins")}? IDENTIFIER EQ {p.chartInteger()}? NUMBER
    | {p.chartWord("span", "aligntime")}? bucketOption {p.chartValidBin($bucketOption.ctx)}
    ;

chartSplitOption
    : chartBinOption
    | {p.chartWord("usenull", "useother")}? IDENTIFIER EQ {p.chartWord("true", "false", "t", "f", "1", "0")}? (IDENTIFIER | NUMBER)
    | {p.chartWord("nullstr", "otherstr")}? IDENTIFIER EQ (QUOTED_STRING | IDENTIFIER | NUMBER)
    ;

// Fillnull command
fillnullCommand
    : FILLNULL (fillnullOption)* fieldList?
    ;

// SPL1 bare replacement words are literals in this command option, including
// NULL and text that otherwise has field-name syntax (value=unknown host).
fillnullOption
    : IDENTIFIER EQ (QUOTED_STRING | NUMBER | fieldName
      | (PLUS | MINUS) {p.GetTokenStream().LT(-1).GetStop()+1 == p.GetTokenStream().LT(1).GetStart()}? NUMBER)
    ;

// Makemv command
makemvCommand
    : MAKEMV (makemvOption)* fieldName
    ;

makemvOption
    : IDENTIFIER EQ (QUOTED_STRING | fieldName | NUMBER)
    ;

// Mvexpand command: mvexpand <field> [limit=<nonnegative integer>]
mvexpandCommand
    : MVEXPAND fieldName
      ({p.isMvexpandLimit()}? IDENTIFIER EQ NUMBER)?
    ;

// Format command. The six optional row/column delimiters form one tuple;
// options remain in their own rule and never become search predicates.
formatCommand
    : FORMAT formatOption* (formatDelimiters formatOption*)?
    ;

formatDelimiters
    : QUOTED_STRING QUOTED_STRING QUOTED_STRING QUOTED_STRING QUOTED_STRING QUOTED_STRING
    ;

formatOption
    : IDENTIFIER EQ (QUOTED_STRING | NUMBER)
    ;

// Convert command
// Supports: convert timeformat="%Y-%m-%d" ctime(_time) AS date
// Several functions follow each other with a space or a comma
// (convert dur2sec(xdelay) dur2sec(delay)); auto(*) names every field.
convertCommand
    : CONVERT convertOption* convertFunction (COMMA? convertFunction)*
    ;

convertOption
    : IDENTIFIER EQ (QUOTED_STRING | NUMBER | IDENTIFIER)
    ;

convertFunction
    : IDENTIFIER LPAREN (fieldName | QUOTED_STRING | WILDCARD) RPAREN (AS (fieldName | QUOTED_STRING))?
    ;

// Bucket/bin command: bin [<bin-options>...] <field> [AS <newfield>]; the
// options may also follow the field (bin _time span=5m)
bucketCommand
    : (BUCKET | BIN) bucketOption* fieldName bucketOption* (AS fieldName bucketOption*)?
    ;

bucketOption
    : IDENTIFIER EQ (
        {p.isBinLogSpan(1)}? bucketLogSpan
      | {p.isBinLogSpan(3)}? bucketLogSpan
      | {p.isBinLogSpan(2)}? bucketLogSpan
      | {p.isBinAlignment()}? bucketAlignment
      | QUOTED_STRING | NUMBER | TIME_SPAN | IDENTIFIER
      ) {p.validateBinOptionBoundary($ctx)}
    ;

bucketLogSpan
    : DIGIT_WORD | NUMBER IDENTIFIER NUMBER | NUMBER IDENTIFIER | IDENTIFIER NUMBER
    ;

bucketAlignment
    : TIME_MODIFIER ({p.isBinAlignOffset()}? (PLUS TIME_SPAN | TIME_SPAN))?
    ;

// Rest command for Splunk REST API queries
// Syntax: | rest [options] <endpoint> [options]
// Example: | rest timeout=600 splunk_server=local /servicesNS/-/-/saved/searches count=0
restCommand
    : REST restArg*
    ;

restArg
    : IDENTIFIER EQ MINUS? (value | IDENTIFIER)   // option=value
    | REST_PATH                                    // REST API path like /servicesNS/-/-/saved/searches
    | IDENTIFIER                                   // endpoint without leading slash
    ;

// Tstats command for accelerated datamodel searches
tstatsCommand
    : TSTATS tstatsPreOption* (statsFunction (COMMA? statsFunction)*)?
      (FROM tstatsDatamodel)?
      (WHERE searchExpression)?
      ((BY | GROUPBY) (tstatsPostOption | fieldOrQuoted) (COMMA? (tstatsPostOption | fieldOrQuoted))*)?
    ;

tstatsPreOption
    : (IDENTIFIER | APPEND) EQ (QUOTED_STRING | fieldName | NUMBER | TIME_SPAN)
    | MACRO
    ;

tstatsDatamodel
    : IDENTIFIER EQ IDENTIFIER (DOT IDENTIFIER)*
    | IDENTIFIER (COLON IDENTIFIER)? (DOT IDENTIFIER)*
    ;

tstatsPostOption
    : IDENTIFIER EQ (QUOTED_STRING | fieldName | NUMBER | TIME_SPAN)
    ;

// Mstats command for metrics-store queries
// Syntax: | mstats avg(_value) count(_value) WHERE metric_name="*.cpu.percent" by metric_name span=30s
mstatsCommand
    : MSTATS tstatsPreOption* (statsFunction (COMMA? statsFunction)*)?
      (mstatsTimeOptions)?
      (WHERE searchExpression)?
      (mstatsTimeOptions)?
      ((BY | GROUPBY) (tstatsPostOption | fieldOrQuoted)+)?
      (mstatsTimeOptions)?
    ;

mstatsTimeOptions
    : mstatsSpanOption mstatsEveryOption?
    ;

mstatsSpanOption
    : {p.isMstatsSpanOption()}? IDENTIFIER EQ (TIME_SPAN | {p.isMstatsAutoSpan()}? IDENTIFIER)
    ;

mstatsEveryOption
    : {p.isMstatsEveryOption()}? IDENTIFIER EQ TIME_SPAN
    ;

// Inputlookup command with optional where clause
// Syntax: | inputlookup [options] filename.csv [where condition]
inputlookupCommand
    : INPUTLOOKUP inputlookupOption* (IDENTIFIER | QUOTED_STRING) (WHERE expression)?
    ;

inputlookupOption
    : (IDENTIFIER | APPEND) EQ (QUOTED_STRING | fieldName | NUMBER)
    ;

// Generating dataset source. Splunk accepts both `from type:name` and
// `from type name`; the dataset itself may be quoted when its name has spaces.
fromCommand
    : {p.isFromStagePiped()}? FROM fromDatasetType (COLON fromDatasetName | fromDatasetName)
    ;

fromDatasetType
    : IDENTIFIER
    | LOOKUP
    ;

fromDatasetName
    : QUOTED_STRING
    | fromDatasetNamePart ((MINUS | DOT) fromDatasetNamePart | NUMBER)*
    ;

// Dataset names are contiguous resource identifiers, not event field names:
// they may begin with digits and contain dotted or hyphenated segments.
fromDatasetNamePart
    : IDENTIFIER
    | NUMBER
    | DIGIT_WORD
    | FROM
    | LOOKUP
    | keywordName
    ;

// Generic command for unrecognized commands
genericCommand
    : IDENTIFIER genericArg*
    ;

genericArg
    : genericOptionName (EQ MINUS? (value | genericOptionName))?
    | MINUS? value
    | LPAREN genericArg* RPAREN
    ;

genericOptionName
    : IDENTIFIER
    | SEARCH
    ;

// Subsearch
subsearch
    : LBRACKET query RBRACKET
    ;

// Search expression (the filtering part)
// Terms can be connected by explicit AND/OR or implicitly (adjacent = AND)
searchExpression
    : searchTerm ({!p.isMstatsSpanOptionInWhere()}? logicalOp? searchTerm)*
    ;

searchTerm
    : {p.isUppercaseBooleanOperator()}? NOT searchTerm
    | LPAREN searchExpression RPAREN
    | condition
    | subsearch
    | MACRO
    | bareWord
    ;

// Field conditions
condition
    : {p.isSignedSearchEntry()}? fieldName comparisonOp signedSearchValue
    | {p.isSignedSearchEntry() && p.isQuotedSearchField()}? QUOTED_STRING comparisonOp signedSearchValue
    | fieldName comparisonOp value
    | {p.isSearchTermContext() && p.isQuotedSearchField()}? QUOTED_STRING comparisonOp value
    | fieldName IN LPAREN valueList RPAREN      // field IN ("val1", "val2")
    | {p.isSearchTermContext() && p.isQuotedSearchField()}? QUOTED_STRING IN LPAREN valueList RPAREN
    | fieldName IN subsearch                     // field IN [search ...]
    | functionCall
    ;

// Comparison operators
comparisonOp
    : EQ
    | NEQ
    | LT
    | GT
    | LTE
    | GTE
    ;

// Logical operators (AND is implicit between terms)
logicalOp
    : {p.isUppercaseBooleanOperator()}? AND
    | {p.isUppercaseBooleanOperator()}? OR
    ;

// Expression (for where clause and eval); eval applies XOR after OR
expression
    : orExpression ({p.isUppercaseBooleanOperator()}? XOR expression)?
    ;

orExpression
    : andExpression ({p.isUppercaseBooleanOperator()}? OR andExpression)*
    ;

// LIKE after an operand is an infix operator, never a standalone implicit
// conjunction operand (including when its pattern is missing).
andExpression
    : notExpression ({!p.isHeadOptionBoundary() && p.GetTokenStream().LA(1) != SPLParserLIKE}? ({p.isUppercaseBooleanOperator()}? AND)? notExpression)*
    ;

notExpression
    : {p.isUppercaseBooleanOperator()}? NOT notExpression
    | comparisonExpression
    ;

// Comparison expression with arithmetic on both sides
// Keep short conditions before the general arithmetic fallback, but require
// RHS arithmetic to consume its operators before a short condition can win.
comparisonExpression
    : {p.isStandaloneExpressionFunction($ctx)}? condition
    | {!p.isStandaloneExpressionFunction($ctx)}?
      ( additiveExpression NOT? IN LPAREN argumentList RPAREN // Eval membership and its postfix negation
    | additiveExpression LIKE additiveExpression
    | evalAdditiveExpression comparisonOp arithmeticRhs
    | arithmeticRhs comparisonOp evalAdditiveExpression
    | arithmeticRhs
    | fieldName comparisonOp functionCall  // user=lower(src_user), ahead of condition: not user=lower AND (src_user)
    | condition  // Field conditions like field=value
    | additiveExpression (comparisonOp additiveExpression)?
      )
    ;

// Require an actual RHS arithmetic operator before the short field=value
// alternative can claim only the prefix of a subtraction comparison.
arithmeticRhs
    : evalMultiplicativeExpression ((PLUS | MINUS | DOT) evalMultiplicativeExpression)+
    | evalUnaryExpression ((WILDCARD | SLASH | PERCENT) evalUnaryExpression | arithmeticPathSuffix)+
    ;

evalAdditiveExpression
    : evalMultiplicativeExpression ((PLUS | MINUS | DOT) evalMultiplicativeExpression)*
    ;

evalMultiplicativeExpression
    : evalUnaryExpression ((WILDCARD | SLASH | PERCENT) evalUnaryExpression | arithmeticPathSuffix)*
    ;

evalUnaryExpression
    : MINUS evalUnaryExpression
    | evalArithmeticPrimary
    ;

// Arithmetic operands are eval expressions, not unquoted search patterns.
// In particular, b*2 is multiplication, never wildcard b* followed by 2.
// Special field names remain available through single-quoted operands.
evalArithmeticPrimary
    : LPAREN evalAdditiveExpression RPAREN
    | functionCall
    | NUMBER
    | QUOTED_STRING
    | (IDENTIFIER | FROM | keywordName) (fieldNameSuffix (DOT (IDENTIFIER | FROM | keywordName) fieldNameSuffix?)*)?
    | subsearch
    | MACRO
    ;

// Additive expressions: + - . (DOT is string concatenation in SPL)
additiveExpression
    : multiplicativeExpression ((PLUS | MINUS | DOT) multiplicativeExpression)*
    ;

// Multiplicative expressions: * / %
multiplicativeExpression
    : unaryExpression ((WILDCARD | SLASH | PERCENT) unaryExpression)*
    ;

// Unary expressions: - (negative)
unaryExpression
    : MINUS unaryExpression
    | primaryExpression
    ;

primaryExpression
    : LPAREN expression RPAREN
    | subsearch                   // Allow subsearch in expressions (e.g., where NOT [search ...])
    | functionCall
    | value
    | fieldName
    ;

// Function call
// Note: EVAL keyword is included because it can be used as a function inside stats (e.g., count(eval(status="200")))
functionCall
    : IDENTIFIER LPAREN argumentList? RPAREN
    | EVAL LPAREN argumentList? RPAREN
    | IN LPAREN argumentList RPAREN
    | MATCH LPAREN argumentList RPAREN
    | LIKE LPAREN argumentList RPAREN
    | CIDRMATCH LPAREN argumentList RPAREN
    | ISNOTNULL LPAREN argumentList RPAREN
    | ISNULL LPAREN argumentList RPAREN
    ;

argumentList
    : expression (COMMA expression)*
    ;

// Values
value
    : QUOTED_STRING
    | NUMBER
    | DOTTED_NUMBER   // 10.0.0.1, 10.0.0.0/8
    | DIGIT_WORD      // 7z.exe, 0x1F
    | TIME_SPAN       // Time values like -24h, 5m, 1d@d
    | wildcardValue   // Must come before others to match access*
    | colonValue      // Handle colon-separated values like o365:management:activity
    | IDENTIFIER
    | keywordName     // action=search
    | {p.isSearchTermContext() && p.isSearchBooleanWord()}? (AND | OR | NOT)
    | {p.isSearchTermContext() && p.isSearchBooleanWord()}? XOR
    | bareValue       // Must stay last: os-linux, web-01, admin$
    ;

// Some SPL1 search IN list values are contiguous strings whose punctuation
// would otherwise be parsed as arithmetic (4*5) or split at a digit-leading
// token (7z*). The predicate confines this scanner to search IN lists.
searchListPattern
    : searchListPatternPart ({p.isSearchListPatternPartAdjacent()}? searchListPatternPart)*
    ;

searchListPatternPart
    : IDENTIFIER | NUMBER | DOTTED_NUMBER | DIGIT_WORD | TIME_SPAN | WILDCARD | MINUS
    | DOT | SLASH | COLON | DOLLAR | TIME_MODIFIER | REST_PATH | keywordName
    ;

// Unquoted search value that runs on through - . $ and @, e.g. os-linux, web-01,
// john.doe@example.com, admin$, prod-*. The parser skips whitespace, so these
// parts also join across it. Being the last value alternative, it applies only
// where a shorter value cannot continue, so where/eval x=a-b keeps its parse.
bareValue
    : bareValuePart ((MINUS | DOT) bareValuePart | DOLLAR | TIME_MODIFIER)+
    ;

bareValuePart
    : IDENTIFIER
    | NUMBER
    | DOTTED_NUMBER
    | DIGIT_WORD
    | WILDCARD
    | keywordName
    ;

// Command and function names are plain words as a field name or a value
// (index=_audit action=search, | table title search). Operators and clause
// keywords (AND, OR, NOT, XOR, IN, AS, BY, OVER, FROM, GROUPBY) are not: Splunk
// requires quotation marks to search for them as values.
keywordName
    : SEARCH | WHERE | EVAL | STATS | TABLE | FIELDS | RENAME | REX | DEDUP | SORT
    | HEAD | TAIL | TOP | RARE | LOOKUP | JOIN | APPEND | TRANSACTION | SPATH
    | EVENTSTATS | STREAMSTATS | TIMECHART | CHART | FILLNULL | MAKEMV | MVEXPAND
    | FORMAT | CONVERT | BUCKET | BIN | REST | TSTATS | MSTATS | INPUTLOOKUP
    | FIELDFORMAT | ACCUM | AUTOREGRESS
    | LIKE | MATCH | CIDRMATCH | ISNOTNULL | ISNULL
    ;

// Colon-separated values (common in SPL for sourcetypes, eventtypes, etc.)
// Allows hyphens and slashes within parts, e.g., WinEventLog:Microsoft-Windows-PowerShell/Operational
colonValue
    : extendedIdentifier (COLON extendedIdentifier)+
    ;

// Extended identifier allows hyphens and slashes (common in Windows event sourcetypes)
extendedIdentifier
    : IDENTIFIER ((MINUS | SLASH) IDENTIFIER)*
    ;

// Wildcard values like *, access*, *access, *.php, *$
// NOTE: Does NOT support middle wildcards like access*log - those must be quoted.
// This prevents greedy matching that consumes the next field name.
wildcardValue
    : {p.isSearchListNumericWildcard()}? (NUMBER WILDCARD | WILDCARD NUMBER WILDCARD?)
    | IDENTIFIER WILDCARD DOLLAR                                           // user*$ (Windows patterns)
    | IDENTIFIER WILDCARD                                                  // access* (trailing wildcard)
    | WILDCARD IDENTIFIER WILDCARD                                         // *access* (surrounded)
    | WILDCARD IDENTIFIER                                                  // *access (leading wildcard)
    | WILDCARD DOT IDENTIFIER                                              // *.php, *.log
    | WILDCARD DOLLAR                                                      // *$ (Windows service accounts)
    | WILDCARD                                                             // just *
    ;

// Bare word (search term - can be identifier, number, quoted string, or wildcard)
bareWord
    : IDENTIFIER
    | NUMBER
    | DOTTED_NUMBER
    | DIGIT_WORD
    | QUOTED_STRING
    | {p.isSearchBooleanWord()}? (AND | OR | NOT)
    | {p.isSearchBooleanWord()}? XOR
    | REST_PATH      // Unquoted fulltext path/glob, e.g. /var/log/*
    | wildcardValue  // Allows bare * or *value patterns as search terms
    ;

// Field name (NUMBER included for Sysmon-style numeric field names like 3=3)
// Supports hyphenated names (c-uri, cs-user-agent) via IDENTIFIER (MINUS IDENTIFIER)*
// Supports curly-brace fields (ModifiedProperties{}.NewValue) via LBRACE RBRACE
// Supports template variables (<<FIELD>>) from foreach command
fieldName
    : fieldNameBase (fieldNameSuffix (DOT fieldNameBase fieldNameSuffix?)*)?
    | fieldNameBase WILDCARD       // wildcard selector: fields - _*, rename EU* AS EMEA*
    | NUMBER
    | TEMPLATE_VAR IDENTIFIER?     // <<FIELD>> or <<FIELD>>_pct
    ;

// Optional suffix on a field path segment: {} (curly brace), [*] (array wildcard), or [N] (array index)
fieldNameSuffix
    : LBRACE RBRACE                                // ModifiedProperties{}.NewValue
    | LBRACKET WILDCARD RBRACKET                    // targetResources[*].displayName
    | LBRACKET NUMBER RBRACKET                      // items[0].value
    ;

fieldNameBase
    : IDENTIFIER (MINUS IDENTIFIER)*
    | IDENTIFIER COLON COLON IDENTIFIER  // tag::host
    | FROM
    | keywordName
    ;

// Field list (SPL allows both space-separated and comma-separated)
// Also allows quoted strings for field names with spaces
fieldList
    : fieldOrQuoted ({!p.isDedupFieldBoundary()}? COMMA? fieldOrQuoted)*
    ;

fieldOrQuoted
    : fieldName
    | QUOTED_STRING
    ;

// Value list (for IN operator)
valueList
    : (value | {p.isSearchListPattern()}? searchListPattern) (COMMA (value | {p.isSearchListPattern()}? searchListPattern))*
    ;

// The lexer retains legacy REST path tokens. Only an eval operand may use a
// token that is independently validated as a complete arithmetic suffix.
arithmeticPathSuffix
    : {p.isArithmeticPathSuffix()}? REST_PATH (LPAREN argumentList? RPAREN)? {p.hasArithmeticSuffixBoundary()}?
    ;

// Keep signed SEARCH operands separate from shared eval/command values.
signedSearchValue
    : {p.isSignedSearchNumber($ctx)}? (MINUS | PLUS) NUMBER
    ;

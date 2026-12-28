# SPL Parser

[![Go Reference](https://pkg.go.dev/badge/github.com/craftedsignal/spl-parser.svg)](https://pkg.go.dev/github.com/craftedsignal/spl-parser)
[![Go Report Card](https://goreportcard.com/badge/github.com/craftedsignal/spl-parser)](https://goreportcard.com/report/github.com/craftedsignal/spl-parser)
[![License: AGPL-3.0](https://img.shields.io/badge/License-AGPL--3.0-blue.svg)](LICENSE)

A production-ready Go parser for Splunk Processing Language (SPL), built with ANTLR4. This parser extracts conditions, fields, and search terms from SPL queries used in Splunk Enterprise, Splunk Cloud, and Splunk SOAR.

## Features

- **Full SPL Grammar Support**: Parses complex SPL queries including subsearches, macros, and piped commands
- **Condition Extraction**: Extracts filter conditions with field names, operators, and values
- **Field Discovery**: Identifies all fields referenced in queries
- **Command Analysis**: Recognizes SPL commands like `search`, `where`, `eval`, `stats`, etc.
- **Error Recovery**: Graceful handling of malformed queries with detailed error reporting
- **High Performance**: Optimized for processing large volumes of queries

Direct lower-case unquoted `_index_earliest=...` and `_index_latest=...`
search modifiers describe an index-time window that this model does not
represent. Their owning search stage is opaque/incomplete and its whole Boolean
expression is unavailable; they are not event-field predicates. Authored stage
source and best-effort sibling conditions remain available, without claiming
that OR siblings are necessary facts. Existing ordinary earliest/latest
projection, genuine `_indextime` fields, quoted raw phrases and where/eval
field roles are unchanged. This does not evaluate a time window.

## Installation

```bash
go get github.com/craftedsignal/spl-parser
```

## Usage

### Basic Condition Extraction

```go
package main

import (
    "fmt"
    spl "github.com/craftedsignal/spl-parser"
)

func main() {
    query := `
        index=windows sourcetype=WinEventLog:Security EventCode=4624
        | where Logon_Type IN (2, 10)
        | stats count by user, src_ip
    `

    result := spl.ExtractConditions(query)

    fmt.Printf("Found %d conditions:\n", len(result.Conditions))
    for _, cond := range result.Conditions {
        fmt.Printf("  Field: %s, Operator: %s, Value: %s\n",
            cond.Field, cond.Operator, cond.Value)
    }

    if len(result.Errors) > 0 {
        fmt.Printf("Warnings: %v\n", result.Errors)
    }
}
```

### Output

```
Found 4 conditions:
  Field: index, Operator: =, Value: windows
  Field: sourcetype, Operator: =, Value: WinEventLog:Security
  Field: EventCode, Operator: =, Value: 4624
  Field: Logon_Type, Operator: IN, Value: (2, 10)
```

### Advanced Usage

`Condition.Context`, `LHS`, and `RHS` record the authoritative syntax roles of
supported predicates. In `where`, `x=42` has a numeric RHS, `x="42"` has a string
RHS, and `x=y` has a field-reference RHS. `Operand.Source` retains the authored
spelling. Search clauses use search field/value roles, and resource conditions
use the resource context. Nil operands or an empty context on caller-created
conditions mean that provenance is unknown; decoded `Value` does not infer it.

The generating [`from` command](https://help.splunk.com/en/splunk-enterprise/search/spl-search-reference/9.2/search-commands/from)
accepts `from type:name` and `from type name` for `datamodel`, `lookup`, and
`savedsearch` sources. Extraction preserves each source as a resource
condition: datamodels use the existing `_spl.datamodel` field, while lookup
and saved-search references use `_spl.from.lookup` and
`_spl.from.savedsearch`. These are source references, not event fields. The
dataflow records `from` as a generating opaque stage with its authored source
and no pipeline input; downstream field provenance is therefore unknown.

Search membership supports contiguous unquoted wildcard patterns such as
`40*`, `*40*`, `4*5`, `7z*`, and `1h*`, alongside signed numeric list items
such as `-1` and ordinary literals, for example
`search code IN (4*5,7z*,"AbC",-1,500)`. Unquoted patterns retain `bare`
operand kind; signed numbers retain `number` kind; quoted patterns retain
`string` kind. Each item preserves its authored `Source` and `Value`, while the
owning `search` context carries case-insensitive search matching. Tokens within
an unquoted pattern must be source-adjacent; whitespace or comments split a
pattern. Quoting a search pattern such as `"40*"` does not disable its
wildcard; under `eval` context that string is an eval literal instead. The
scanner does not turn multiplication in `where code IN (4*2,5)` into a search
wildcard pattern. See
[Splunk's search IN examples](https://help.splunk.com/en/splunk-enterprise/spl-search-reference/10.6/search-commands/search#FilterusingtheINoperator).
Generated parser consumers retain the existing value-list accessors. The new
`SearchListPattern` and `SearchListPatternPart` rules add listener and visitor
callbacks; custom implementations of those generated interfaces must implement
the new callbacks.

Splunk's documented `where in(status,"404","500")` form uses the same typed
`in` condition as `where status in("404","500")` when the first argument is a
direct field and the list consists of direct string or number literals. The
context remains `eval`: list strings do not acquire search wildcard semantics,
and field-name case is preserved. Literal-LHS membership such as
`where "203.0.113.255" in(ipaddress,clientip)`, prefix calls with field-valued
lists, and computed operands are retained as complete, unevaluated scalar
predicates with their original source and owning input scope. Scalar operands do not receive invented
field-condition bindings; their read scope is authoritative. Nested calls such
as `eval error=if(in(status,"404","500"),"true","false")` remain part of the full
eval binding expression. Lexer-ambiguous glued operands such as `x.1 IN ("a")`
report diagnostics instead of a complete expression split into unrelated leaves.
Postfix `where status NOT IN ("404","500")` is one negated membership
predicate, including when nested under prefix `NOT` or Boolean groups. Computed
postfix operands retain the whole authored scalar predicate.
This does not evaluate membership or change search IN.
See [Splunk's in function reference](https://help.splunk.com/en/splunk-enterprise/spl-search-reference/9.1/evaluation-functions/comparison-and-conditional-functions).

SPL1 search conditions accept double-quoted field names, such as
`search "my field"=10` or `search "my field" IN (1, 2)`. The field operand
retains its authored quoting; standalone quoted search terms remain text.
Single-quoted names use different dialect rules and are not treated as SPL1
search field predicates.

Direct OR siblings on the same field may be stored as one condition with
ordered `Alternatives` and matching typed `RHS.Items`. A complete predicate
that cannot be represented as a field condition, such as `5<10` or
`len(y)>2`, appears as a `BooleanScalar` expression leaf with its full original
source. Scalar leaves are unevaluated syntax. Callers that execute expressions
must inspect every leaf and reject scalar forms they do not support. Flat
`Conditions` omit scalar predicates and are therefore only a field-predicate
projection when scalars occur. Malformed or unresolved syntax still reports
`ExpressionIncomplete`; resource entries such as `_spl.outputlookup` do not
become expression leaves.

A standalone bracketed subsearch used as a term in a search expression is also
retained as an opaque `BooleanScalar` leaf with its exact bracketed source.
Its child query remains available through `Subsearches`; the scalar does not
evaluate returned values or claim that the child query's dataflow is complete.
Subsearches in other grammar roles keep their existing representations.

Each flat `Condition.LogicalOp` records the effective connector to the previous
condition when the expression is a complete one-to-one field projection,
including connectors normalized through negation. The flat list does not
preserve arbitrary Boolean grouping; use `Expression` for grouping. When scalar
leaves make a one-to-one projection impossible, the original flat connectors
are retained and may not reflect normalized negation semantics.

Where predicates containing `XOR` are retained as one `BooleanScalar` leaf
for the XOR-bearing expression span because the expression model has no XOR
operator. Its nested field predicates are omitted from `Conditions`, so callers
must evaluate the scalar source or reject it; they must not infer executable
Boolean logic from a flat condition list.

`Expression` composes modeled search and where predicates within their query
scope. `ExpressionIncomplete` measures that predicate coverage; it does not
promise to include every Boolean subexpression inside command arguments (such
as transaction start/end conditions), or to describe the result of executing
the whole pipeline. Preserve command-local semantics through authored stage
source and honor opaque dataflow stages before applying predicates to events.

Boolean operators are uppercase in SPL. In a search, lowercase or mixed-case
`and`, `or`, and `not` are search terms; in a `where` expression they are not
treated as Boolean connectors. Search evaluates `OR` before implicit `AND`.

Field-qualified `CASE(...)` and `TERM(...)` directives in search predicates
have different meanings: `CASE(...)` requests case-sensitive matching, while
`TERM(...)` treats its contents as one indexed term, including minor breakers.
The predicate model cannot encode either directive, so those predicates are
omitted, `ExpressionIncomplete` is set, and a warning is returned; other
predicates remain available. Check nested subsearch results separately for
their own completeness flags. See Splunk's [CASE and TERM reference](https://help.splunk.com/en/splunk-enterprise/search/search-manual/10.4/search-primer/use-case-and-term-to-match-phrases).

`HasComplexWhereConditions` checks both flat conditions and preserved scalar
leaves in this result's own `where` stages. It returns true for unevaluated
scalars (including `len(user)>2`), the existing match/like/cidrmatch operators,
and negated where conditions. Stage IDs keep predicates from other commands
from borrowing an unrelated `where` stage. Without stage provenance, a
potentially complex predicate is conservatively treated as belonging to
`where`. An errored result, incomplete or malformed expression, a cycle, or exhaustion of the
65,536-item structural work limit also returns true when classification cannot
be established. This helper does not validate or execute scalar syntax. Child
query results must be checked separately. No `where` command or stage means
false for an ordinarily sized result; plain equality filters remain false.
See the SPL1 [where reference](https://help.splunk.com/en/splunk-enterprise/spl-search-reference/9.1/search-commands/where)
and [text functions](https://help.splunk.com/en/splunk-enterprise/spl-search-reference/9.1/evaluation-functions/text-functions).

`GetEventTypeFromConditions` retains its first-positive-equality heuristic:
it recognizes the exact field names `EventCode` and `EventID`, and the exact
metadata field `sourcetype`. Differently cased fields are distinct, as required
by Splunk's [field-name case sensitivity](https://help.splunk.com/?resourceId=Splunk_SearchTutorial_Usefieldstosearch).
Sourcetype value matching for `sysmon` remains case-insensitive. Negated and
non-equality predicates do not select a type; among qualifying conditions the
first value wins, including the first IN alternative. This is a compatibility
hint, not proof that every Boolean branch, transformed field, or output row has
the selected event type. Consult the expression, conditions, and dataflow for
those decisions.

`ParseResult.Dataflow` and `SemanticQuery.Dataflow` record the ordered field
environments of parsed pipeline stages. Each stage has its authored `Source`,
input and output scope IDs, and any field bindings. `eval` assignments have
separate bindings and intermediate scopes in left-to-right order, including
repeated writes to one field. A condition's `StageID`, `InputScopeID`, and
`FieldBinding` identify the field definition visible at that occurrence;
field-kind `LHS` and `RHS` operands have their own binding references. A
`FieldBinding.Expression` is unevaluated source text interpreted in its
`InputScopeID`. IDs are local to each returned query result. Child queries
are referenced through paths such as `joins/0` and `subsearches/0`.

Check `Dataflow.Complete` before using these scopes to plan field access.
An opaque stage retains its source and emits a `dataflow:` warning and a
machine-readable diagnostic; later field references through its output have
unknown provenance. Unmodeled command-shaped stages accepted through the search
fallback, such as `map`, `iplocation`, and `appendcols`, retain their command
names and have opaque dataflow. Explicit
searches and field comparisons remain search stages. Existing resource sinks
and commands with stricter dedicated recognizers retain their own contracts.
Unresolved macros in search terms make that search's dataflow opaque because
the expansion can introduce pipeline commands; its command metadata remains
`search`. Backticks inside quoted strings or comments do not trigger macro
opacity.

`multisearch` is retained as an opaque stage. Its bracketed child searches
remain independently owned at `subsearches/<n>` and their predicates are not
promoted into the parent query's Boolean expression. The parser does not model
the generated event stream or interleaving, and does not claim Splunk execution
equivalence. The documented command requires at least two streaming searches
and interleaves their events ([Splunk reference](https://help.splunk.com/en/splunk-enterprise/spl-search-reference/10.2/search-commands/multisearch)).
Native `inputlookup` WHERE predicates read a separate parentless opaque
source scope, so earlier pipeline field bindings and origin hints do not
attach to lookup-row predicates. The command output remains opaque; lookup
contents, schema, append execution, and backend equivalence are unverified.
Prefixed and append-option examples are parser structure controls, not claims
about vendor-supported command placement.
The bounded native `outputcsv` role validates documented Boolean options and
identifies a single static destination as resource metadata, separate from
search predicates. A filename subsearch remains independently owned. Without
a filename, `_xml` is a generated binding; every output mode retains an opaque
remainder because returned field schema and runtime behavior are unverified.
Macro expansion, duplicate option precedence, and unsupported argument syntax
remain unresolved rather than inferred as complete.
`ExpressionIncomplete` remains a separate indicator of
predicate coverage, and `SemanticQuery` carries it unchanged. A complete
dataflow describes binding and rowset order; it does not certify that a
backend can evaluate every expression or command. `Aggregations` are also
available on `SemanticQuery` with the same stage and binding IDs.
`makeresults` is represented as a zero-input generating source when it is the
first command after a leading pipe, or the bare first command of a child query.
Root bare searches, explicit `search`, and field predicates keep their search
roles. Child reparsing preserves the child role without inserting a pipe.
Default output has the closed declared schema `_time`; `annotate=true` has the
seven documented fields `_raw`, `_time`, `host`, `source`, `sourcetype`,
`splunk_server`, and `splunk_server_group`. Generated bindings have no input
scope, and their output scope has no parent. This identifies the producing
command, not runtime values, non-null presence, row counts, or execution.

With `format=csv|json` and `data`, payload mode overrides default/annotated
schema selection. Complete payload validation precedes publication of field
ownership. Unquoted CSV headers support plain names and a single ASCII space
after a comma; skipped leading lines, other whitespace and quoted/empty/duplicate rules remain
unverified. JSON ownership preserves representable top-level keys, including
null, sparse and nested-valued keys, without inventing descendant paths.
Malformed Unicode name substitutions do not establish an authored field name.
Inline output retains proven names plus an opaque remainder and always has
`Dataflow.Complete=false`: automatic `_raw`/`_time` injection, metadata collisions,
and the full backend namespace remain unverified. Missing inline names resolve
as unknown, rather than absent. The vendor's 29,999-character threshold is not
claimed as a parser-equivalent Unicode limit; shared parser budgets still apply.
Native command diagnostics survive portable predicate recovery; unsupported
schema details instead retain source and dataflow warnings. See the
[Splunk 9.4 reference](https://help.splunk.com/en/splunk-enterprise/search/spl-search-reference/9.4/search-commands/makeresults).

`rename` accepts quoted field names on either side of `AS`, for example
`rename "old field" AS "new field"`; quoted escapes are decoded before
aliases and bindings are recorded. Unquoted middle-wildcard operands such as
`rename pre*mid*post AS out*tail*end` are recognized when each nonempty segment
is an ASCII word (`[A-Za-z_][A-Za-z0-9_]*`) owned by the existing field-name
vocabulary. These new operands require contiguous normalized tokens; gaps and
other segment spellings remain outside this arm. Existing field-name and quoted
forms retain their separate coverage. A bounded rename-local extension also
accepts grammar-owned segments made of ASCII words separated by single internal
hyphens, such as `rename price-a*price-b AS price-a*Newprice-b`. Every subword
starts with a letter or underscore; subsequent characters may also be digits.
The same adjacency and authored-asterisk-count rules apply. This extends the
supported spelling without changing wildcard expansion or backend guarantees.
Balanced wildcard stages stay opaque and
publish no concrete aliases or bindings. Native rename validation rejects source and
destination names with unequal asterisk counts, including quoted names, following
the [SPL1 rename rule](https://help.splunk.com/en/splunk-enterprise/spl-search-reference/10.6/search-commands/rename).
Native validation also rejects one concrete source with distinct concrete
destinations in the same command, such as `rename A AS B, A AS C`. Identity uses
exact decoded names; repeating the same destination is outside this restriction.
These diagnostics survive predicate recovery and owned child queries. Wildcard
and dynamic selectors remain outside the concrete-name restriction and retain
conservative lineage; expansion, runtime collisions and backend execution are unverified.
`dedup` retains field bindings only when `keepevents` is absent or has a
recognized unquoted false value (including SPL's `f`, `no`, and `0` aliases). True or unresolved values
make the stage opaque: retained duplicate rows can lose their selected fields,
which the current scope model cannot represent per row. The entire output scope
is conservative, including fields outside the dedup list. Earlier stage bindings
remain available, and later explicit assignments establish new bindings.

Bare non-count `stats`, `eventstats`, and `streamstats` functions, such as
`eventstats avg`, imply wildcard
aggregation over incoming fields. Their schema-dependent output inventory
makes the stage opaque; the legacy aggregation summary remains available
without claiming a graph binding. Bare `count` and explicit-field
aggregates such as `avg(bytes)` retain each command's existing scope behavior.

`stats` accepts the documented `partitions`, `allnum`, and `delim` options
before its aggregations and `dedup_splitvals` after a `BY` clause; `eventstats`
accepts `allnum` before its aggregations. The graph retains the complete authored
stage source. These options can affect aggregation and grouping results, so
consumers interpreting the pipeline need to use that source as well as the
aggregate bindings. Unknown or invalid option forms are not treated as a
fully parsed stage.

`stats` rejects assigning the same authored calculation two distinct explicit
aliases in one stage, such as `stats first(host) AS site, first(host) AS report`,
following Splunk's [stats renaming restriction](https://help.splunk.com/en/splunk-enterprise/search/spl-search-reference/9.4/search-commands/stats#renaming-fields).
The diagnostic is shared by native parsing, extraction, semantic conversion,
and stage classification. Extraction withholds the complete expression and
dataflow graph; invalid-stage aggregation records retain `AuthoredAlias` without
asserting `Column` or binding IDs. Later valid stage metadata remains available.
This bounded check compares native argument token streams after existing public
normalization (including `==` to `=`), folding only the function name's case.
Argument token boundaries, text, quotes and case remain distinct; decoded aliases
are case-sensitive. It does not equate shorthand (`count` and `count()`), function synonyms, or
different quoted/eval spellings. Distinct functions, arguments, stages and child
queries remain independent. This restriction is not applied to `eventstats` or
`streamstats` and does not establish backend execution equivalence.

`streamstats` accepts `current`, `global`, `allnum`, and `reset_on_change`
Boolean options, an integer `window`, and a time-span `time_window` in its
recognized option positions, including after a `BY` clause. Unknown or
malformed recognized options produce diagnostics and do not produce a complete
expression or dataflow graph. A recognized single-token quoted, parenthesized
`reset_before` or `reset_after` retains the stage source but makes its dataflow
opaque and the expression incomplete: the reset contents are not validated and
can depend on fields produced within the same stage. The
split-quoted reset expressions shown in Splunk's documentation remain
unsupported and report an incomplete expression. Option validation checks
recognized syntax and types; it does not enforce deployment-specific limits.

`fillnull` accepts SPL1's bare replacement strings, including `value=NULL` and
`value=unknown host kbps`, alongside quoted and numeric replacements. Contiguous
signed numeric literals such as `value=-1` and `value=+.5` stay literal replacements;
this does not accept arithmetic expressions as replacements. Signed support follows
the [documented string-valued option](https://help.splunk.com/en/splunk-enterprise/spl-search-reference/10.6/search-commands/fillnull)
and [reported SPL1 usage](https://community.splunk.com/t5/Splunk-Search/How-to-use-Stats-command/td-p/375599),
rather than a runtime coercion claim. Replacement text remains a command literal and never becomes a predicate or field reference.
The stage retains its authored source and opaque dataflow because filling null
values changes event values.

`rex` accepts `field`, `max_match`, and `offset_field` options before or after
the required quoted expression, and accepts `mode=sed` for sed expressions.
`max_match` supports nonnegative decimal integers, including zero. Unknown or
repeated options, invalid option values, and a missing expression are reported
as invalid or unsupported: the Boolean expression is incomplete and no
dataflow graph or rex capture summary is supplied for that stage. This is a
compatibility change for previously accepted forms. The parser does not
validate PCRE or evaluate sed expressions. Capture and offset field summaries
use the specified source field (or `_raw` by default). The stage remains opaque in dataflow;
its authored source must be used to interpret the regular expression, sed
operation, and multivalue behavior.

The SPL1 `timechart ... BY field WHERE ...` clause selects chart series,
independently of the downstream `| where` command. Supported series reducers
are `count`, `sum`, `min`, and `max`, bare or applied to a single non-wildcard
field; `count()` is also accepted. Comparisons support `<` or `>` with signed
decimal thresholds, or `in`/`notin` with contiguous `topN`/`bottomN` ranks.
Other reducers, general Boolean/eval selector expressions, wildcard fields,
and other comparison forms remain incomplete or diagnosed. The selector stays
in the authored opaque timechart stage: it contributes neither row predicates
nor output aggregations. The ordinary `| where` command retains its own scope.
Generated parser consumers should implement the new `TimechartSeriesWhere` and
`TimechartSeriesReducer` listener/visitor callbacks. Existing timechart output
function and split-by accessors retain their roles.

`bin` and its `bucket` alias accept logarithmic spans such as `2log10`
and contiguous snap alignment forms such as `@d+3h`. Their dataflow remains
opaque; the authored stage source retains the options. Other relative-time
forms may still be incomplete. Generated parser consumers implementing the
listener or visitor interfaces must handle the new `BucketLogSpan` and
`BucketAlignment` callbacks; existing bucket option accessors remain available.

Bin/bucket, chart bin and sparkline spans, and timechart `span` options reject
the documented invalid `1000ms` duration (including leading-zero equivalents).
Use `1s` instead. This contextual check preserves TIME_SPAN tokenization and
does not apply to alignment, relative-time, search-value or `minspan` operands.
It does not impose a broader subsecond divisibility policy.

`spath` accepts a positional path among its `input` and `output` options,
as well as the `path=` form. Supported paths include dotted components, array
selectors such as `{}` and `{0}`, and XML attributes such as `{@name}`. The
stage remains opaque in dataflow; its authored source is retained for path
interpretation. Paths outside the supported grammar can still be incomplete.
Generated parser consumers should note the added `SpathPath` and
`SpathPathSuffix` rules and listener/visitor callbacks. Existing named-option
accessors remain available; custom implementations of generated listener or
visitor interfaces need to implement the new callbacks.

`format` accepts the optional six quoted row/column delimiters, for example
`| format "(" "(" "AND" ")" "OR" ")"`, including documented prefix options
such as `mvsep="OR" maxresults=10` and trailing `emptystr="none"`. A positional
tuple requires all six strings. Named-option validation remains permissive.
The stage retains its authored source and remains opaque in dataflow;
delimiters do not contribute filter conditions or change Boolean expressions.
Generated parser consumers gain the `FormatDelimiters()` context accessor and
`formatDelimiters` rule. Custom implementations of the generated listener or
visitor interfaces must implement `EnterFormatDelimiters`,
`ExitFormatDelimiters`, or `VisitFormatDelimiters`, respectively. Existing
`FormatOption` accessors remain available.

`ComputedFields` and `FieldAliases` summarize final names for compatibility.
Use the per-occurrence binding references for historical field lookup.

```go
// Extract with full context
result := spl.ExtractConditions(query)

// Access extracted data
for _, cond := range result.Conditions {
    fmt.Printf("Condition: %s %s %s (negated: %v)\n",
        cond.Field, cond.Operator, cond.Value, cond.Negated)
}

// Get all fields
for _, field := range result.Fields {
    fmt.Printf("Field: %s\n", field)
}
```

Transaction options accept signed numeric/time limits, quoted boundary searches,
`eval(...)`, parenthesized searches, and unquoted searches joined by explicit
`AND`/`OR`/`NOT`. Boundary-search predicates belong to the transaction option:
they do not become outer event filters or change downstream Boolean operators.
The transaction stage retains its authored source and remains opaque in dataflow.

Unquoted implicit adjacency is ambiguous with subsequent option assignments.
For example, `startswith=user=x action=login maxspan=30s` remains incomplete;
write `startswith=(user=x action=login) maxspan=30s` or use explicit `AND`.
Documented option assignments such as `maxspan=30s` start a new option when no
Boolean operator connects them to a boundary search. Unknown transaction option
names also remain incomplete, so future options cannot silently become search
predicates or claim complete analysis. The `mvlist` rendering selector accepts
comma- or space-separated fields; recognized option assignments end that list.
These selectors do not become grouping fields or dataflow bindings.

## Supported SPL Features

| Feature | Status |
|---------|--------|
| search command | Supported |
| where clause | Supported |
| eval command | Supported |
| stats/chart/timechart | Supported |
| rex (regex extraction) | Supported |
| lookup | Supported |
| join/append | Supported |
| subsearch | Supported |
| multisearch | Partial: child ownership retained; generated rows are opaque |
| Boolean operators | Supported |
| Comparison operators | Supported |
| Wildcards | Supported |
| Time modifiers | Supported |
| Field extraction | Supported |

`timechart` recognizes implicit one-week snap spans such as `span=w@w1`
(and `w`, `week`, or `weeks` snapped to `@w`, `@week`, or `@w0`–`@w7`).
Optional contiguous `+` and `-` signs are supported, including explicit numeric week counts. The stage remains
opaque in dataflow: the parser preserves the authored source but does not model
chart series or time-bucket execution. The generated `TimechartOption`
accessors are preserved; generated listener and visitor interfaces gain the
new `timechartWeekSnap` rule.

`mstats` accepts `span=<timespan>` at its clause boundaries around the metric
terms, `WHERE`, and `BY` portions, including after `BY`. It also accepts the
documented `span=auto` value and optional `every=<timespan>` after a concrete
span, such as `| mstats avg(active_logins) span=10s every=20s`. The parser keeps
these options out of `WHERE` predicates and preserves the command as an opaque
dataflow stage; it does not evaluate metric aggregation, validate downsampling
constraints, or execute time-window behavior.

## API Reference

### Types

```go
// ExtractionResult contains all extracted information from an SPL query
type ExtractionResult struct {
    Conditions []Condition  // Extracted filter conditions
    Fields     []string     // All field references
    Errors     []string     // Non-fatal parsing warnings
}

// Condition represents a single filter condition
type Condition struct {
    Field      string   // Field name being filtered
    Operator   string   // Comparison operator (=, !=, >, <, IN, etc.)
    Value      string   // Filter value
    Values     []string // Multiple values for 'IN' operator
    Negated    bool     // Whether condition is negated (NOT)
}
```

### Functions

```go
// ExtractConditions parses an SPL query and extracts all conditions
func ExtractConditions(query string) *ExtractionResult
```

## Query corpus coverage

Collected real-world SPL queries and focused regression tests cover search and
where predicates, comparisons, `IN` lists, Boolean grouping, negation, quoted
and escaped values, field paths, and command pipelines. Tests also distinguish
commands that legitimately produce no filter predicates; corpus processing
completes without panics.

## Grammar

This parser uses ANTLR4 with a comprehensive SPL grammar. The grammar files are included:

- `SPLLexer.g4` - Lexer rules
- `SPLParser.g4` - Parser rules

To regenerate the parser after grammar changes:

```bash
make generate
```

## Contributing

Contributions are welcome! Please ensure:

1. All tests pass: `make test`
2. Code is formatted: `make fmt`
3. Linter passes: `make lint`

Bare `make` and `make build` compile both the root and generated-corpus modules
without running tests. Previously, bare `make` ran the test suites; use `make all`
or `make test` to retain that behavior.

`make test` runs deterministic ordinary tests and native fuzz seed replay, then
runs the ordinary suite with race detection. `make test-full` and `make test-race`
run each part separately. Named recipe smoke covers the structured generators;
independently authored Boolean and field-ownership fixtures remain ordinary tests.

The four deeper generator sweeps are explicit structured stress:

```sh
SPL_STRESS=1 SPL_STRESS_SEED=123 go test . -run='^(TestRandomSPLQueries|TestParserStress|TestRandomBooleanExpressions|TestPipelineVariations)$' -count=1 -v -timeout=30m
```

They retain 10,000 / 100,000 / 1,000 / 1,000 cases respectively, including with
`-short` when explicitly enabled. All four use fixed local seed `123` by default;
`SPL_STRESS_SEED` selects a signed 64-bit replay seed. Failures report the family,
iteration, full input and error. Completed-case checkpoints every 1,000 inputs
record the test, family, seed and iteration without logging each successful query.
The existing nightly/manual fuzz workflow accepts an optional `stress_seed` input
for exact structured replay (empty/scheduled runs use the recorded workflow run
ID). It runs this structured job separately from native string mutation and
retains logs and complete failing inputs. See [Fuzzing](docs/FUZZING.md) for replay details and
coverage limits.

## License

AGPL-3.0 - see [LICENSE](LICENSE) for details.

## Related Projects

- [kql-parser](https://github.com/craftedsignal/kql-parser) - Kusto Query Language parser
- [CraftedSignal](https://craftedsignal.com) - Detection engineering platform

### Subsearch exposed fields

`Joins[].ExposedFields` is a sorted inventory of the child output. When dataflow
proves a finite final scope, it follows that scope through later assignments,
renames, and removals. It does not include pre-aggregation predicate fields,
discarded outputs, or join keys absent from that scope. `JoinFields` separately
retains the authored join keys. This does not evaluate events or predict join
matches. Open or opaque final scopes retain compatibility inference from field
inventories, predicates, computed names, and join keys; that fallback is not an
exact output schema.


### Lookup field mappings

The SPL1 [`lookup` reference](https://help.splunk.com/en/splunk-enterprise/spl-search-reference/10.2/search-commands/lookup)
permits whitespace or comma separators between field mappings, both before and
after `OUTPUT` or `OUTPUTNEW`. The native grammar distinguishes the uppercase
output marker from actual field mappings; quoted marker names remain fields.
The lookup stage retains its authored source and remains opaque in dataflow:
this parser does not resolve lookup contents or certify output-field bindings.
Predicates following the lookup retain their stage and unknown field scope.

### Named join inputs

The SPL1 [`join` reference](https://help.splunk.com/en/splunk-enterprise/search/spl-search-reference/10.4/search-commands/join)
also permits a named right input instead of a subsearch, for example
`join max=0 left=L right=R where L.vendor_id=R.vid savedsearch:products`.
`datamodel:name`, `savedsearch:name`, and `inputlookup:name` are retained in
`JoinInfo.Dataset` and `SemanticJoin.Dataset` as type, decoded name, and authored
source. The parser does not resolve the resource or create a subquery, exposed
field inventory, or right-side scope for it. The join remains an opaque dataflow
stage. Alias pairs retain their declared identities and actual left scope; their
right scope is unavailable. Common join keys remain authored key metadata;
other field provenance is ambiguous without the named input's schema.

### Computed-field join provenance

`ClassifyFieldProvenance` classifies relative to the first join/append, rather
than evaluating the final field value. Its computed-name fallback now consults
the first command's left input scope when dataflow is present: a visible binding
must belong to an earlier stage. A field introduced only after that command,
removed beforehand, or hidden behind an opaque scope is ambiguous. A later
reassignment does not erase evidence that the field already existed before the
first join. Alias joins remain ambiguous. This follows Splunk's
[`eval` field creation/overwrite semantics](https://help.splunk.com/en/splunk-enterprise/search/spl-search-reference/10.2/search-commands/eval).

Legacy flat-only results without `Dataflow` retain their computed-name hint for
compatibility. Missing, conflicting or cyclic graph metadata is conservative;
structural checks do not authenticate caller-created content. The helper bounds
inspected collections to 4,096 items and text to 128 KiB, returning ambiguous on
exhaustion. Existing key, exposed-field and predicate branches remain heuristics;
they do not evaluate join options, event matches or arbitrary downstream
transformations. Continue checking dataflow diagnostics for unsupported stages.

For a single non-aliased join with `overwrite=false`, an exposed child field is
classified as joined only if the validated pre-join scope proves that name is
absent on the left. A visible or unresolved left field is ambiguous: schema
metadata cannot establish whether its value is non-null for every event.
Opaque scopes, missing graphs, invalid Boolean options and multiple joins do
not establish this absence. Reconstructed noncanonical or conflicting spellings
of the `overwrite` option key also remain ambiguous (native extraction normalizes
keys). The documented Boolean spellings (`false`, `f`,
`no`, `0` and their positive equivalents) are recognized without changing the
existing default/true or append heuristics. This follows the
[`join` overwrite option](https://help.splunk.com/en/splunk-enterprise/search/spl-search-reference/10.2/search-commands/join)
and [SPL Boolean syntax](https://help.splunk.com/en/splunk-enterprise/search/spl-search-reference/10.2/introduction/understanding-spl-syntax).
A joined classification remains potential source provenance; it does not prove
that the join matches an event or that a field survives subsequent commands.

## Release batching

To merge a change without publishing a release immediately, include
`[defer release]` in the head commit message of the push to `main` or `master`
(for a squash merge, include it in the squash commit subject or body). Validation
jobs still run; only the semantic release job is skipped. The marker is
case-insensitive and applies to that push's head commit, not earlier commits in
the same push. A later unmarked push runs semantic release normally, considering
conventional commits since the last release tag, including deferred changes.
The marker does not cancel release jobs from earlier pushes.

The SPL1 `chart` grammar recognizes leading `cont`, `format`, `limit`, `sep`
options and `agg` series aggregation; row and column bin options; column
`usenull`, `useother`, `nullstr`, `otherstr`, series selection, and trailing
`dedup_splitvals`. Options and series reducers do not create output aggregates
or row predicates. Group field inventories list the row field followed by the
column field. Chart execution and dynamic output-column lineage remain outside
the dataflow contract. See the [Splunk chart reference](https://help.splunk.com/en/splunk-enterprise/search/spl-search-reference/9.4/search-commands/chart).

Generated parser consumers should use `ChartRowSplit()` and
`ChartColumnSplit()` in place of the former chart `FieldList()`/`FieldName()`
accessors and implement the added chart listener/visitor callbacks. The grammar
accepts the documented `OVER row BY column` or `BY row column` forms.


Chart output terms also recognize the documented `eval(avg(size)/max(delay))`
and parenthesized expression forms, and `sparkline(sum(bytes),1h)` terms,
including mixed output lists and quoted aliases. Expression terms require an
`AS` alias when no split field is present. Series selectors accept evaluated
fields such as `WHERE sum(eval(bytes>100)) in top5`. The leading `agg` option
owns the entire statistical term, including evaluated fields and optional
aliases: `chart agg=sum(eval(status=200)) AS selected count OVER host BY user`.
The selector alias does not name a chart output or a computed field, and its
nested comparisons do not become row predicates. A selector must be followed
by at least one actual output term; non-count selectors require a field.
Direct chart output functions likewise require an explicit field or wildcard,
except for `count` (including its `c` alias). Other stats commands retain their
implicit wildcard behavior.

Each expression or sparkline contributes one `Aggregation` with `Function`
`eval` or `sparkline`. Nested functions and series reducers do not contribute
output aggregations or filter conditions. `Field` is empty because these
outputs do not prove one plain source field. Aliases name `Column`; expression
outputs without an alias leave `Column` empty. Wildcard sparkline fields leave
`Column` empty and preserve any alias as `AuthoredAlias`, because expansion does
not determine a single output. The compatibility computed-field map records
proven aliases with an empty source hint. Chart computation, dynamic split
columns, and expression lineage remain opaque in `Dataflow`.

Generated parser consumers retain `ChartCommand.AllStatsFunction()` for ordinary
output terms and should additionally handle the `ChartEval`, `ChartSparkline`,
`ChartSparklineReducer`, `ChartSeriesReducer`, and `ChartEvaluatedField`
listener/visitor callbacks. `ChartSeriesWhere.ChartSeriesReducer()` replaces
its former `TimechartSeriesReducer()` getter; timechart rules are unchanged.
`ChartAggregator` retains `AllIDENTIFIER()`, `IDENTIFIER(i)`, and `Expression()`.
Its added `AS()`, `FieldName()`, and `QUOTED_STRING()` getters describe a selector
alias; `ChartEvaluatedField()` owns an `eval(...)` selector operand, which is
therefore accessed through that getter instead of `Expression()`.
`ChartAggregator.GetComplete()` reports whether the rule reached its final
validation action, distinguishing a consumed selector from error recovery.

### Corpus inventory integrity

The frozen `testdata/corpus.json` inventory records 201 source occurrences and runs both `ExtractConditions` and `AnalyzeQuery` for each. The source labels are retained as categories; individual upstream origins and revisions are unresolved, and validity is unresolved. The generated Sigma corpus is separate. CI retains full public results and checks inventory integrity using the pinned shared verifier. Diagnostics and incomplete expressions in root and owned child queries remain visible debt; an inventory pass does not establish strict consumption, independent correctness, or Splunk execution equivalence. The explicit `--gate strict` remains a release-readiness check and cannot pass while those gaps remain.

### Native aggregation argument references

For stats-like functions whose argument is not one plain field (including an
expression such as `dc(eval(if(tag="a", tag, null())))`), extraction may expose
an `Aggregation.Argument` with its native argument kind, outer function name,
unique authored field references, and completeness. Field references come from
native expression roles; function names and double-quoted literal contents are
not fields, while single-quoted field operands are. Macros, subsearches, and
unrecognized expression roles remain opaque and incomplete. Existing `Field`
output for plain field arguments and the omitted argument on bare `count` remain
unchanged. Semantic conversion deep-copies this fact, including its reference
list. These authored references do not resolve input bindings, prove runtime
expression behavior, or establish backend execution equivalence.

### Native statistical option rejection

`ParseResult.StatisticalOptionsRejected` and `SemanticQuery.StatisticalOptionsRejected`
report whether the native bounded `stats`, `eventstats`, or `streamstats` option
checker rejected an option in that result or a propagated child result. The
fact is preserved in typed JSON. A true value identifies this parser checker's
rejection; false does not certify general syntax or vendor validity. It is
independent of cancellation, resource limits, and generic parser diagnostics.

`ParseResult.StatisticalOptionDiagnostics` and
`SemanticQuery.StatisticalOptionDiagnostics` optionally retain typed
`boolean-value` records when the existing native checker rejects a recognized
Boolean option value: `stats` allnum/dedup_splitvals, `eventstats` allnum,
`streamstats` current/global/allnum/reset_on_change, `top` showcount/showperc/
useother, and `rare` showcount/showperc. Each record includes the lowercase
command and option, the checker's decoded value, and the exact authored option
text. Records stay with their owning query, including subsearch children, and
semantic conversion copies the slice. Other rejection reasons, unmodeled
options, options not reached after an earlier failure, and valid values do not
produce these records. An absent record does not certify validity or general
vendor behavior; the aggregate rejection fact above keeps its existing scope.
Each record also includes `ValueSyntax` when its existing native option context
exposes a recognized shape: `field-name`, `template`, `quoted-string`,
`number`, or `time-span`. A template means the option's `FieldName` context
directly owns a `TEMPLATE_VAR`; a field-name is the non-template `FieldName`
alternative. A number is classified from either the direct option `NUMBER`
terminal or a number nested inside `FieldName`. This describes parser shape
only. In particular, quoted text is not scanned for templates and does not
prove that a value is static. Empty or future unknown shapes remain
inconclusive.

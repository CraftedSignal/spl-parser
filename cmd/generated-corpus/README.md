# Offline Sigma roundtrip checks

Run this separate Go module with `GOWORK=off`. It pins Sigma parser **v0.4.24**
(tag commit `4b32a61ba1fd26d14c8e5c1e63da3bc29b45ea31`, checksum
`h1:X5D99gfbQpALgzHgGrTMnTz8R5h8PatCyZwE9N4JCwQ=`). The CLI checks compiled
module metadata and rejects workspace/local replacements or another release.
The SPL dependency intentionally points to the current checkout.

```sh
cd cmd/generated-corpus
GOWORK=off go run . -mode faithful -n 100 -seed 1337 -workers 2 \
  -corpus /tmp/spl-faithful.json -failures /tmp/spl-exclusions.jsonl -strict
```

## Verification contracts

The default **faithful** mode compares typed Boolean predicate trees through
SPL → Sigma → explicit `| where ...` SPL. It preserves grouping, De Morgan
negation, exact field case, literal bytes, case sensitivity, integer operand
types, and generated wildcard-token meaning. OR alternatives preserve their
operator and type. Integer values must be exact and within ±(2^53−1); decimal text is limited to
128 bytes and signed exponent magnitude to 128 before arbitrary-precision parsing.

This is a bounded predicate-subset check, not execution of Splunk or proof that
arbitrary queries match the same events. Its event domain consists of **present,
non-null scalar fields**: single-line ASCII strings for source-SPL equivalence
checks and exact
bounded integers for numeric predicates. Missing fields, multivalue fields,
null logic, cross-type coercion, and engine-specific Unicode case-folding
policies are not certified. Authored string/regex literals are limited to ASCII;
the separate Sigma-to-target wildcard lowering still consumes Unicode
characters, including line breaks. Source LIKE newline/Unicode behavior is not
claimed by this bounded source-domain check. LIKE patterns containing backslashes
are excluded because their escape behavior is outside the proved subset.

Dotted eval fields are accepted only when the authored `LHS.Source` explicitly
single-quotes the complete name (for example, `'a.b'`). Unquoted `a.b` is excluded
rather than treating eval concatenation syntax as a literal dotted column. Safely
quoted dotted fields remain quoted in the reverse WHERE target.

Accepted inputs contain one WHERE stage with direct named fields and supported
literal comparisons, homogeneous IN lists, LIKE, or the authored regex subset
below. Search-context predicates, joins/subsearches, transformations, scalar or
incomplete predicates, field references, Boolean/null/date/binary/expansion
semantics, mixed-type lists, and unproved regex forms are explicit
`semantic_exclusion` records with reasons. Exclusions count separately and are
included in the failed total, so `-strict` exits nonzero. They are never written
to the passed corpus. Original input source/name metadata is retained.

`-mode inventory` keeps the previous broad extraction coverage, including its
legacy normalization/flattening behavior. It compares **condition inventories**;
it does not verify Boolean grouping, pipeline behavior, case, types, or event
matching. Both records and CLI output label this mode `inventory_only`. The
existing giant `testdata/generated/spl_sigma_roundtrip_*` artifacts are legacy
inventory data, not retrospective semantic verification. This change does not
rewrite them. The new default output filename is distinct.

## Target dialect and exclusions

Splunk documents WHERE as case-sensitive eval syntax, LIKE `%` as a multi-character
wildcard and `_` as a single-character wildcard, and `match` as substring regex
matching. The converter reads typed SPL operands rather than the compatibility
`Value` projection, so WHERE `"a*b"` remains a literal and LIKE `"a*b%"` retains
a literal asterisk. Sigma `*`/`?` escapes are encoded before adding LIKE wildcard
tokens. Predicate functions are emitted under WHERE, never as bare search text.

The reverse target is **PCRE with UTF support**. It uses `(*UTF)` explicitly,
whole-string `\A`/`\z` anchors for Sigma wildcard tokens, and explicit dotall
`(?s:...)`. Case-insensitive strings add `i`. Literal tokens are regex-escaped;
`star` and `any` lower to `.*` and `.` respectively. This avoids relying on a
server's default UTF, dotall or dollar-anchor behavior. This offline program
does not certify a particular server build/configuration; targets without PCRE
UTF support cannot use this lowering. Sigma intentionally leaves the Unicode
case-folding policy to the target engine; fixtures test ASCII case distinctions.

Authored regex is accepted only for literal substring patterns, optional leading
`(?i)`, `(?m)`, `(?s)` combinations, and escaped literal regex punctuation.
The converter retains explicit case/multiline/dotall flags. General anchors,
classes, lookarounds, repetition, backreferences, and dialect-sensitive escapes
are excluded rather than treated as equivalent by a Go regex engine.

Independent hand-authored event fixtures check Boolean witnesses, field-case
identity, literal wildcard/LIKE distinctions, escapes, and typed comparisons.
A separate wildcard token matcher checks newline and single-Unicode-character
behavior. Restricted target regex fixtures always run; an additional bounded
native PCRE2 check runs when `pcre2grep` is installed and explicitly skips
otherwise. These are target-dialect checks, not live Splunk tests.

References:

- [Splunk eval field quoting and concatenation](https://help.splunk.com/en/splunk-enterprise/spl-search-reference/9.3/search-commands/eval)
- [Splunk WHERE](https://help.splunk.com/en/splunk-enterprise/spl-search-reference/9.3/search-commands/where)
- [Splunk comparison functions](https://help.splunk.com/en/splunk-enterprise/spl-search-reference/10.0/evaluation-functions/comparison-and-conditional-functions)
- [Splunk search case semantics](https://help.splunk.com/en/splunk-cloud-platform/spl-search-reference/9.3.2411/search-commands/search)
- [Sigma string semantics](https://sigmahq.io/sigma-specification/specification/sigma-rules-specification.html)
- [PCRE UTF, anchors and option syntax](https://www.pcre.org/original/doc/html/pcrepattern.html)

## Checks

```sh
GOWORK=off GOFLAGS=-mod=readonly go test -race -count=1 -timeout=5m ./...
GOWORK=off GOFLAGS=-mod=readonly go vet ./...
```

The root test workflow runs these checks in the nested module, including release
validation, plus a CLI smoke test and dependency verification. Root `go test
./...` alone does not traverse nested modules. The existing generator has
baseline lint findings for dead legacy generation helpers, unused parameters,
and unchecked cleanup closes. Full configured lint is reported with that
limitation; new/changed code is additionally checked against the base revision.

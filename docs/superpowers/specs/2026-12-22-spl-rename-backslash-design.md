# SPL rename backslash syntax

## Intent

Accept Splunk's documented SPL1 `rename` wildcard form when a field name
contains a literal backslash. The current parser marks the documented
unquoted example incomplete, so consumers lose the rename stage entirely.

## Approaches

1. Keep rejecting backslash-bearing unquoted rename operands. This preserves
   the current narrow grammar but contradicts the documented SPL1 form.
2. Add a rename-local syntax arm for the documented backslash escape spelling.
   Preserve the exact authored command and keep its lineage opaque. This is the
   recommended approach because it closes the syntax gap without claiming
   expansion or field-level behavior.
3. Decode the field and publish concrete rename aliases. This would require
   schema and wildcard-expansion semantics that the parser does not own.

## Design

Recognize the documented doubled-backslash spelling in unquoted `rename`
wildcard operands, while retaining authored source bytes and validating the
documented equal-wildcard-count rule. Keep balanced wildcard rename stages
opaque and publish no concrete aliases or bindings. Preserve existing behavior
for quoted names, ordinary fields, internal-hyphen wildcard segments, malformed
escapes, and unequal wildcard counts.

The independent regression fixture will use the exact source example from
[Splunk's SPL1 rename reference](https://help.splunk.com/en/splunk-enterprise/search/spl-search-reference/10.6/search-commands/rename).
It will require the public classifier and extraction path to retain the stage,
clear incompleteness, preserve authored command text, and keep dataflow opaque.
It will not assert wildcard expansion or backend execution.

## Evidence

Splunk documents `... | rename http\\\\:* AS localhost:*` as a successful
command for matching a literal backslash in a field name, with equal wildcard
counts required across source and destination. On the current parser HEAD,
`ExtractConditions` retains the `rename` command but reports
`ExpressionIncomplete: true` and a warning that the Boolean expression is
unavailable, so the documented command does not retain a complete public
projection. The probe makes no claim about wildcard expansion or runtime field
mapping.

## Validation

Run the focused rename syntax suite and the repository's full Go suite on the
frozen candidate. Update the parser contract only if its existing syntax
boundary needs to name the newly supported form.

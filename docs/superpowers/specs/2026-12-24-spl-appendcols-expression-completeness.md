# SPL appendcols expression-completeness design

**Intent.** Preserve the public Boolean expression for a documented `appendcols` pipeline while retaining its nested search as a separate child query. This fixes structural withholding without pretending to model appended rows.

**Evidence.** Splunk documents `appendcols [override=... | subsearch-options...] <subsearch>` and shows it after `table` or `stats`: https://help.splunk.com/en/splunk-enterprise/spl-search-reference/9.1/search-commands/appendcols. At pinned SPL tree `cf7df2726833c04a79ce451674aabebafbd6a1b2`, a public-path probe of `index=main | stats count by host | appendcols [ search index=child status=500 ] | where status="ok"` retains child predicates in `Subsearches[0]` and a dataflow input to `subsearches/0`, but sets `ExpressionIncomplete=true` with “unsupported or unrepresented boolean operand”. The generic opaque stage and conservative unknown field provenance are otherwise correct.

**Approaches.**

1. Keep the current fallback and incomplete root. This is safe but withholds authored parent predicates despite a known non-predicate command shape.
2. Add a dedicated grammar/command implementation for `appendcols`. This would broaden parsing beyond the discrepancy and risk suggesting output-row semantics.
3. Add `appendcols` to the existing known non-predicate command classification. The current generic-stage path continues to retain source, independently parse bracketed child searches and mark field dataflow opaque. This is the recommended approach because it fixes only Boolean-expression completeness and reuses established ownership behavior.

**Scope.** In scope: classify a syntactically recognized `appendcols` generic stage as non-predicate for expression construction. Keep its command name, opaque dataflow, unknown downstream field provenance, and child predicates under `Subsearches`. Out of scope: validating every option, positional row matching, output schema, generated rows, backend execution, or changing grammar acceptance.

**Test.** Add a public API regression using a transforming parent stage, an `appendcols` subsearch with its own predicates, and a downstream `where`. Assert parent and child predicates remain in their respective results; root expression is present and not incomplete; appendcols remains opaque and dataflow remains incomplete; the stage input points to `subsearches/0`; ordinary downstream unknown-field diagnostics remain. Verify the test fails before the classification change and passes afterward.

**Verification.** Run the focused regression, the SPL repository's configured end-to-end/contract checks, and the required hosted checks on the reviewed head. Do not promote execution or whole-command support claims.

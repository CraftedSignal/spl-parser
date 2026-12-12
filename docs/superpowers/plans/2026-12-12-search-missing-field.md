# SPL Search Missing-Field Conformance Plan

**Goal:** Add independent truth evidence for SEARCH NOT equality versus != when the field is missing, reusing the strict bounded Boolean oracle. User authorized parser hardening/fixes; preserve language-specific semantics.

**Specification:** Classic SPL search reference, section Using the NOT or != comparisons: https://help.splunk.com/en/splunk-cloud-platform/search/search-reference/10.6/search-commands/search . NOT field=value includes missing fields; field!=value requires a present field. Existing search_precedence_test.go already covers precedence independently, so it is excluded from new catalog work.

**Scope:** Test-only change in semantic_boolean_conformance_test.go (or one focused adjacent test file if helper separation is clearer), plus .github/parser-contract.json. No production/grammar/API/new fuzzer/corpus changes. The finite domain is fully enumerated deterministically. Batch previously verified SPL completeness source anchors into this substantive test PR.

- [ ] Reuse strict extraction/semantic traversal and four public/context APIs. Two guarded source predicates: `gate="alpha" NOT host="alpha"` and `gate="alpha" host!="alpha"`; bare root, explicit root search, pipe search.
- [ ] Six independent event assignments: gate false/true times host absent/alpha/beta, ordered absent then alpha then beta. Expected masks authored from specification: 0x22 and0x20. Missing means map absence. Validate exact raw operators, Negated flags, Context search, typed string operands, conditions/leaf coverage. Reject unexpected kinds/fields/operators rather than defaulting to true/false.
- [ ] First show existing present-field-only strict oracle cannot establish missing semantics; extend only the needed predicate/event parameterization. Keep original360where semantics unchanged.
- [ ] Add sensitivity controls so substituting the other authored mask or collapsing != into NOT equality is rejected on missing events. Do not count oracle-helper RED as a parser defect. Report any actual parser mismatch before modifying production code.
- [ ] Update SPL bounded contract metadata with new semantic domain and tests; add earlier verified completeness evidence from predicate_recovery_completeness_test.go, malformed_not_test.go and fallback_completeness_test.go. Refresh only source hashes affected by new tests/anchors.
- [ ] Freeze source for one review; focused oracle tests, configured lint and one final full Go suite. No unchanged reference/corpus reruns locally; existing hosted required checks remain authoritative. Submit one PR and manual merge after all intended checks succeed.

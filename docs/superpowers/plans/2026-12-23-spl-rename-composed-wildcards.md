# SPL Rename Composed Wildcards Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Accept contiguous SPL1 rename operands with middle wildcard segments followed by a trailing wildcard when source and destination authored wildcard counts match.

**Architecture:** Extend only the rename-local wildcard grammar arm in `SPLParser.g4`. Keep the existing source-authenticated validator and opaque dataflow projection; do not infer concrete field expansion or runtime rename behavior.

**Tech Stack:** Go, ANTLR4-generated Go parser, existing parser public APIs.

**Spec:** Official SPL1 `rename` documentation requires matching wildcard counts and documents wildcard use in source and destination operands: https://help.splunk.com/en/splunk-enterprise/search/spl-search-reference/10.6/search-commands/rename

## Global Constraints

- Preserve existing quoted, leading, trailing, middle, hyphenated, and backslash rename operand behavior.
- Preserve the mismatch-count diagnostic and reject malformed adjacency such as repeated adjacent stars.
- Keep wildcard rename stages opaque and retain authored stage/operand source; do not emit concrete aliases or bindings.
- This contract covers syntax and parser projection only, not Splunk field expansion or execution.

## Review Focus

- Equal multiple-star operands ending in a wildcard must retain both pair operands and their authored stage text.
- Unequal wildcard counts must still produce the native mismatch diagnostic and withhold authoritative extraction.
- Existing middle-only and single trailing wildcard cases must remain accepted; adjacent stars remain rejected.

---

### Task 1: Extend the rename-local wildcard arm

**Files:**
- Modify: `SPLParser.g4`
- Modify: `rename_middle_wildcard_test.go`
- Regenerate: checked-in ANTLR parser artifacts using the repository generation command.

- [ ] Add independent public-API expectations for valid two- and three-wildcard operands with a trailing wildcard, unequal-count controls, and the existing middle-only neighbor; verify exact authored pair/stage text and opaque dataflow.
- [ ] Run the focused regression before the grammar change and confirm the equal-count trailing-after-middle case is rejected.
- [ ] Extend the grammar production to permit an optional final wildcard after one or more complete middle segments, retaining the existing one-star trailing alternative.
- [ ] Regenerate parser artifacts and run the focused rename suite, then the repository's configured Go gates.
- [ ] Commit the frozen change for independent review.

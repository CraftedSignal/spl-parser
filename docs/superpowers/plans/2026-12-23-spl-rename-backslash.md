# SPL Rename Backslash Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Parse the documented unquoted SPL1 rename example containing escaped backslashes and a colon-prefixed wildcard destination without losing the rename stage.

**Architecture:** Add a backslash lexer token and two rename-local grammar forms: an ASCII prefix followed by one or more adjacent backslash pairs, colon, wildcard; and an ASCII prefix followed by colon and wildcard. Authenticate token adjacency and even slash pairing in the existing rename-local validation path. Preserve the command as opaque wildcard lineage.

**Tech Stack:** Go; ANTLR4 SPL lexer/parser; existing extraction and dataflow APIs.

**Spec:** `docs/superpowers/specs/2026-12-22-spl-rename-backslash-design.md`

## Global Constraints

- The documented source form `http\\:*` contains four literal backslashes; each source pair represents one backslash in a field name.
- Accept a positive even backslash count immediately before the colon; reject odd counts.
- Accept the documented colon-prefixed wildcard form `localhost:*` in the same rename-local scope.
- Preserve authored text and equal wildcard-count validation; wildcard dataflow remains opaque with no concrete aliases or bindings.
- Do not make backslashes valid in unrelated SPL contexts or claim wildcard expansion/backend behavior.
- Preserve ordinary rename forms, quoted names, internal-hyphen wildcard behavior, diagnostics, and resource accounting.

## Review Focus

- The full public query `index=x | rename http\\:* AS localhost:*` is complete and preserves the rename stage.
- Two and four source backslashes are accepted; three are rejected.
- A colon wildcard does not become valid outside `rename`.
- Unequal wildcard counts still produce the existing rename validation failure.
- Opaque wildcard patterns do not publish concrete field aliases or bindings.

---

### Task 1: Rename-local backslash and colon wildcard syntax

**Files:**
- Modify: `SPLLexer.g4`
- Modify: `SPLParser.g4`
- Regenerate: `SPLLexer.go`, `SPLParser.go`, and generated ANTLR metadata
- Modify: `rename_wildcard_operand.go`
- Test: create `rename_backslash_test.go`

**Interfaces:** Keep public extraction/classification APIs and existing rename validation helpers unchanged. New grammar alternatives must still produce `IRenameWildcardOperandContext` so source preservation and opaque dataflow reuse current owners.

- [ ] **Step 1: Write failing public-API tests.** Assert exact command completeness, authored source, no field aliases/bindings, and opaque rename-stage metadata for `http\\:* AS localhost:*`. Add independent controls for two, four, and three backslashes; ordinary `EU* AS EMEA*`; colon wildcard outside `rename`; and unequal wildcard counts.
- [ ] **Step 2: Run focused RED.** Run `go test ./... -run TestRenameBackslash -count=1`. Expected: the documented query is incomplete and does not retain an authoritative rename-stage projection.
- [ ] **Step 3: Implement the minimum syntax.** Add a `BACKSLASH` lexer token; add the pair-repetition and plain prefix-colon wildcard forms only under `renameWildcardOperand`; extend validation to require contiguous tokens and paired backslashes; regenerate the ANTLR Go sources with `make generate`.
- [ ] **Step 4: Run focused GREEN, then repository gates.** Run the focused command, `make build`, and `make test`.
- [ ] **Step 5: Commit the SPL change** with message `feat: parse escaped backslashes in spl rename`.

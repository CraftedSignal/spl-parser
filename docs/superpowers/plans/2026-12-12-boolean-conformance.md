# SPL Boolean conformance implementation plan

> **For agentic workers:** Use superpowers:subagent-driven-development; keep one task and one review.

**Goal:** Give ordinary SPL tests an independent oracle for Boolean extraction.

**Architecture:** Fixed truth-mask catalog plus strict evaluators for returned public expressions. Reuse root completeness helpers. Keep expected truth separate from rendering and parsing.

**Tech stack:** Go testing, run by existing CI.

**Spec:** ../specs/2026-12-12-boolean-conformance.md

## Global constraints

Only test code and new spec/plan. No new dependencies, production code, parser
regeneration, workflows or module/toolchain changes.

## Review focus

- Dropped or orphaned predicates cannot pass by coincidentally matching truth.
- Negated leaves and expression-level NOT must follow the actual API contract.
- Literal case and `*`/`?` remain exact in the declared where/equality subset.
- Malformed/opaque nodes, invalid indices and empty groups fail the evaluator.
- Rendering is bounded and deterministic; expected masks are fixed.

## Task 1

Own `semantic_boolean_conformance_test.go`. Reuse `assertSPLCompletePredicate`; existing fingerprint
helpers are not a truth oracle. Nested generator helpers cannot be imported.

- [x] Add a finite catalog with independently authored truth masks and expected
      predicate multisets. Include distinct grouping/negation countercontrols.
- [x] Add strict public-expression evaluators; test them with deliberately damaged
      returned trees and incorrect masks to prove detector sensitivity.
- [x] Check every assignment through all four direct/context public APIs.
- [x] Assert exact predicate coverage before evaluating truth for all 360 cases.
- [x] Capture actual semantic failures and report them before production edits (none found).
- [x] Omit redundant finite-domain mutation; preserve existing workflows/docs.
- [x] Run focused tests and root suite once on patched Go. Keep bulk logs in /tmp.
- [ ] Freeze for one independent review, then commit, submit and merge with
      required checks under the user's standing authorization.

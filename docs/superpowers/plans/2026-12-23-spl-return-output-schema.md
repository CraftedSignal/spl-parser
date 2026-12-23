# SPL `return <field>` Output Schema Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Represent the fixed `search` output field for the single-field `return <field>` form in ordered SPL dataflow.

**Architecture:** Reuse the generic command parse context and existing dataflow binding/scope builder. Recognize only one plain field argument, retain all other `return` forms as opaque, and publish the fixed output field as a generated binding dependent on the input scope.

**Tech Stack:** Go, ANTLR-generated SPL parser, public JSON extraction APIs.

**Spec:** `docs/superpowers/specs/2026-12-23-spl-return-output-schema.md`

## Global Constraints

- The output event has one documented attribute named `search`; the selected input field contributes to a runtime search fragment whose value is not statically evaluated.
- Only a generic `return` command with exactly one plain field argument receives the closed output schema.
- Count, alias, multi-field, `$field`, and other argument forms remain opaque.
- `Dataflow.Complete` describes represented field scopes, not backend command execution or event values.

## Review Focus

- A field reference after the stage resolves only `search`; prior fields such as `_time` are not retained in the closed output scope.
- Similar tokens that are predicates rather than a generic `return` command stay on their existing search path.
- Unsupported argument forms remain opaque and do not receive a generated binding.
- Public legacy and V2 outputs preserve stage source and binding/scope identities.
- Budget exhaustion and cancellation retain existing atomic behavior.

---

### Task 1: Model the bounded `return <field>` stage

**Files:**
- Modify: `dataflow.go`
- Test: `dataflow_test.go`

**Interfaces:**
- Consumes: `IGenericCommandContext`, the existing `splDataflowBuilder.binding`, `splDataflowBuilder.scope`, and public output views returned by `statsAliasViews`.
- Produces: a `return` stage with `Effect == "project"`, one generated binding named `search`, `InputScopeID` equal to the return stage's input scope, and a closed output scope parented to that input.

- [ ] **Step 1: Write the failing public API regression**

  Add `TestReturnSingleFieldOutputSchemaAcrossAPIs` to check
  `| makeresults | return _time | where search="_time=1"` through all views
  from `statsAliasViews`. Assert the return stage's source and effect, its
  single `search` binding, closed output scope, and downstream `search`
  binding reference. Add controls showing a downstream `_time` reference is
  absent after return, and `return 2 _time` plus `return _time user` remain
  opaque without return bindings.

- [ ] **Step 2: Verify the regression fails for the expected reason**

  Run: `GOWORK=off go test . -run '^TestReturnSingleFieldOutputSchemaAcrossAPIs$' -count=1`
  Expected: the current `return` stage is opaque and does not expose a closed
  `search` output binding.

- [ ] **Step 3: Implement the narrow recognizer and projection**

  In `dataflow.go`, recognize only `GenericCommand` named `return` with one
  plain field argument. In the stage effect switch, publish one generated
  `search` binding dependent on the stage input and a closed output scope
  parented to that input. Leave all other command forms on the existing opaque
  path.

- [ ] **Step 4: Verify focused and full suites**

  Run: `GOWORK=off go test . -run '^TestReturnSingleFieldOutputSchemaAcrossAPIs$' -count=1`
  Expected: PASS.

  Run: `GOWORK=off go test ./...`
  Expected: PASS with no regressions in shared dataflow ownership.

- [ ] **Step 5: Run lint and inspect the frozen diff**

  Run: `GOWORK=off make lint` and `git diff --check`.
  Expected: lint reports zero issues and the diff has no whitespace errors.

- [ ] **Step 6: Commit the owned implementation files**

  Commit only `dataflow.go` and `dataflow_test.go`; the integration owner
  updates README, the parser contract, and source evidence hashes.

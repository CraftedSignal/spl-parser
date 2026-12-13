# Stats Alias Reuse Implementation Plan

> **For agentic workers:** Use superpowers:executing-plans to implement this approved plan task-by-task.

**Goal:** Reject one prohibited stats alias shape consistently across native parsing, extraction, semantic conversion and classification.

**Architecture:** Add one native validator and a stats-context cached Boolean result. Extraction consumes that result; existing native-error handling withholds the dataflow graph.

**Tech Stack:** Go, ANTLR 4.13.2, existing parser test suite.

**Spec:** [Bounded design](../specs/2026-12-12-stats-alias-reuse.md)

- [x] Add failing public regression and record the failure.
- [x] Implement native validation in `stats_alias_reuse.go`, cache via `SPLParser.g4`, and regenerate with existing ANTLR version.
- [x] Consume the cached outcome in `extractor.go`, preserving diagnostics and independent child ownership.
- [x] Run the first compiling full root suite and retain its log.
- [x] Add finite public/native/classifier/context/JSON controls, recovery and budget coverage.
- [x] Document bounded behavior and refresh contract evidence.
- [ ] Verify generation reproducibility, focused/full tests, pinned lint and contract/diff checks, then freeze for independent review.

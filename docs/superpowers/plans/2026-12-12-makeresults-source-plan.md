# makeresults source ownership implementation plan

**Goal:** Add bounded static generated-source ownership across four documented modes.
**Architecture:** Native cached stage analysis; immutable child-reparse role; existing generated bindings and closed/opaque scopes.
**Tech Stack:** Go, ANTLR 4.13.2, encoding/csv, encoding/json; no dependency changes.
**Spec:** ../specs/2026-12-12-makeresults-source-design.md

## Constraints and review focus
Preserve search lookalikes, child roles, source text, authoritative syntax diagnostics, resource limits and unrelated opaque controls. Inline names do not prove complete namespace or per-event non-null presence.

- [ ] Add failing public default ownership test; observe failure.
- [ ] Implement native cache, source roles, default/annotated scopes and common diagnostic retention; run first compiling full root suite.
- [ ] Add failing inline and interaction expectations; implement complete bounded payload validation and conservative schema handling.
- [ ] Add finite native/classifier/context/JSON, recovery and budget controls; migrate only directly affected opaque fixtures.
- [ ] Update README and contract evidence; freeze for independent review.
- [ ] Run final root and nested module gates, pinned lint/toolchain and ten generated-artifact reproducibility checks against reviewed candidate.

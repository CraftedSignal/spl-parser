# SPL mstats span/every Implementation Plan

> **For agentic workers:** Use the native execution workflow. Each step is checked before proceeding.

**Goal:** Accept documented standalone `mstats span=<time>` and optional `every=<time>` suffixes without marking the query incomplete.

**Architecture:** Extend only the `mstats` grammar to admit timing options after the metric expression and optional BY clause. Existing stage metadata preserves the authored source; the parser will not validate metric execution, window semantics, or option combinations.

**Tech Stack:** ANTLR 4.13.2 Go parser, Go public APIs.

**Spec:** Splunk Search Reference 10.0, [`mstats`](https://help.splunk.com/en/splunk-enterprise/search/spl-search-reference/10.0/search-commands/mstats), including `| mstats avg(active_logins) span=10s every=20s`.

## Global Constraints

- Preserve existing mstats queries with WHERE and BY fields.
- Keep unsupported execution details opaque and preserve authored stage source.
- Do not infer backend semantics from successful parsing.

## Review Focus

- Standalone timing suffixes must not become group-by fields or aggregate outputs.
- Existing `span=30s` after BY fields must keep parsing.
- One `span` and an optional `every` suffix must remain source-visible through public APIs.

## Tasks

1. `mstats_span_options_test.go` covers both `span=10s` and `span=10s every=20s` through `ExtractConditions`, `AnalyzeQuery`, and `ClassifyPipelineStages`, asserting complete parsing and full stage-source retention. The test was run before implementation and failed at the `=` token as expected.
2. `SPLParser.g4` accepts trailing mstats timing options after metric terms and optional BY fields; regenerate checked-in ANTLR Go sources with the installed 4.13.2 jar.
3. Update README and `.github/parser-contract.json` to record the bounded syntax guarantee and independent public-path expectation.
4. Run the focused regression, full Go suite, configured lint, and contract verification against the final tree.

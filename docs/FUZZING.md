# Fuzzing

The independent `Scheduled fuzzing` workflow runs nightly at 03:37 UTC or
via **Actions → Scheduled fuzzing → Run workflow**. Each root target gets its own
60-second mutation run with two workers and a three-minute test timeout. Matrix
jobs run at most two at a time; each job has a ten-minute limit. Existing PR and
release check commands are unchanged. Ordinary generator sweeps now require
explicit opt-in; deterministic recipe smoke stays in the ordinary suite.

Targets: `FuzzSPLParser`.

Each bounded, nonempty input in that callback reaches `ExtractConditions`,
`AnalyzeQuery`, and `ClassifyPipelineStagesContext(context.Background(), query)`.
Extraction already includes native parsing and dataflow. Semantic analysis repeats
that shared work and additionally converts the root, joins and direct subsearches;
classification independently normalizes and parses the pipeline and maps ordered
stage source text. Existing seeds include joins, append/direct subsearches,
generated sources and varied stages; no additional target or input budget is added.

The callback retains extraction slice/condition checks, rejects nil extraction or
semantic roots, and fails on reserved `parser panic: ` diagnostic prefixes in
extraction/semantic roots and recursive child results or in the classifier error.
Malformed syntax, cancellation and resource rejection remain ordinary outcomes;
classification may return nil stages with no error on grammar rejection. The
`TestFuzzDetectorRejectsRecoveredParserPanic`,
`TestFuzzDetectorRejectsRecoveredSemanticPanic` and
`TestFuzzDetectorRejectsRecoveredClassifierPanic` controls inject actual public
recovery through a panicking context; child controls project the recovered result
through nested child edges. The corresponding expected-failure controls accept
ordinary rejection and marker text echoed inside a diagnostic. These are bounded
robustness checks, not backend execution or hard resource-isolation evidence.

Go 1.26.12 includes the fix for the fuzz coordinator race that could report a
false `context deadline exceeded` when `-fuzztime` expires
([Go issue #75804](https://github.com/golang/go/issues/75804)).

Use the workflow's Go 1.26.12 toolchain. List targets and reproduce a run locally:

```sh
export GOTOOLCHAIN=go1.26.12 GOWORK=off GOFLAGS=-mod=readonly
# Keep local build/module caches writable and isolated.
export GOCACHE="$(mktemp -d)" GOMODCACHE="$(mktemp -d)"
go test . -run='^$' -list='^Fuzz' -timeout=3m
target=FuzzSPLParser # choose one target listed above
go test . -run='^$' -fuzz="^${target}$" -fuzztime=60s -parallel=2 -timeout=3m
```

A crash fails CI; no bot commits or pushes inputs. Download that target's
`fuzz-<target>-<run>-<attempt>` artifact, retained for seven days, and extract it
to a temporary directory. It contains `testdata/fuzz/<target>/` failing/seed
inputs (when present) and `cache/<target>/` useful mutation inputs. From the
repository root, copy these into Go's seed corpus and replay without mutation:

```sh
artifact=/absolute/path/to/extracted-artifact
target=FuzzSPLParser # use the artifact's target
mkdir -p "testdata/fuzz/$target"
# Copy whichever directories exist in this artifact.
if [ -d "$artifact/testdata/fuzz/$target" ]; then
  cp -R "$artifact/testdata/fuzz/$target/." "testdata/fuzz/$target/"
fi
if [ -d "$artifact/cache/$target" ]; then
  cp -R "$artifact/cache/$target/." "testdata/fuzz/$target/"
fi
go test . -run="^${target}$" -count=1 -timeout=3m
# Replay only one minimized failure (hash is the input's filename):
go test . -run="^${target}/<hash>$" -count=1 -timeout=3m
```

Keep failing inputs for diagnosis; do not delete seeds to make the check pass.
The workflow restores and saves only the mutation corpus, scoped by repository,
OS, Go version and target. Unique run keys with a stable restore prefix retain
coverage between runs. Before saving, recent cache entries are capped at 4,096
files / 32 MiB per target; failing/checked-in inputs are never pruned. GitHub
expires caches after seven days without access and applies repository storage
limits. Artifacts retain the bounded cache independently, including on failure.

## Deterministic smoke and explicit structured stress

Ordinary tests enumerate the named recipe inventory in
`structured_smoke_test.go`: comparisons on ordinary/numeric fields, leading-zero
and wildcard-looking values, NOT/IN/same-field OR, each command template, all
finite edge and real-world template skeletons, join/append/direct children,
depth-five Boolean structures and selected ordered pipeline interactions. Exact
duplicate query strings run once while retaining each recipe name. These are
bounded robustness checks; selected authored predicate/ownership expectations
and all existing independent Boolean, typed and scope fixtures remain separate.
Fewer ordinary cases do not establish equal semantic coverage or equal discovery
probability for structured random interactions.

`TestRandomSPLQueries`, `TestParserStress`, `TestRandomBooleanExpressions` and
`TestPipelineVariations` skip unless `SPL_STRESS=1`. Explicit runs retain their
original nonshort counts (10,000 / 100,000 / 1,000 / 1,000); `-short` does not
reduce an explicitly requested stress run. Every generator uses local default
seed `123`, accepts `SPL_STRESS_SEED` as a signed 64-bit override and logs its replay
command. No seed depends on local wall-clock time. After each 1,000 fully checked
cases, progress records the test, family, seed, zero-based iteration and completed
count. These bounded records contain no successful query bytes and make a stalled
window visible in the retained JSON log; they do not prove hard per-input timing
bounds or absence of hangs.

The separate `Structured generator stress` job in this same nightly/manual
workflow runs all 112,000 cases with the workflow run ID as a recorded replayable
seed by default. Manual runs can set the optional `stress_seed` input to replay a
prior seed; an empty input or scheduled run retains the run-ID default. The shared
signed 64-bit parser validates either value. It uses Go 1.26.12, a thirty-minute
test timeout and a thirty-five-minute job limit. Native arbitrary-string mutation
remains an independent job with the same 1..10,000-byte callback bound, time budget
and corpus handling.

All three paths share test-only checks for nonnil extraction/semantic roots,
extraction condition invariants and recursively recovered panic diagnostics,
including the independent classifier error channel. Ordinary syntax/resource
rejection is permitted. Explicit empty and over-native-cap controls also call
the APIs without imposing native-only nonempty slice guarantees. Unexpected
escaping panics fail with their original error; stress failure logs include the
test, family, seed, iteration and full quoted input.

Download the `structured-stress-<run>-<attempt>` artifact. `metadata.txt` records
revision, Go version, seed, command and exit status; `tests.jsonl` is the raw Go
test log. `failures/<test>.txt`, when present, contains the complete failing input
in Go fuzz corpus format. Replay the structured sequence with the recorded seed:

```sh
SPL_STRESS=1 SPL_STRESS_SEED=123 go test . -run='^TestParserStress$' -count=1 -v -timeout=30m
```

Use the actual seed and failing test name from the artifact. For a hosted manual
replay, set `stress_seed` to that value in **Run workflow**; changing only the
workflow run ID would select a different structured sequence. To reproduce a
single nonempty input of at most 10,000 bytes through native seed replay, copy
the corpus file into `testdata/fuzz/FuzzSPLParser/structured-repro`, then run
`go test . -run='^FuzzSPLParser/structured-repro$' -count=1 -timeout=3m`.
Empty or larger inputs need the original structured replay or an explicit
bounded fixture because the native callback intentionally skips them. Local
runs can set `SPL_STRESS_FAILURE_DIR=/absolute/output/path` to retain input files;
the full failing input remains in the test log even without that variable.

## Contract evidence and failure triage

The protected Go check first validates `.github/parser-contract.json` against
its source hashes and named tests using the immutable-pinned
[parser-testkit](https://github.com/CraftedSignal/parser-testkit). The manifest
separates semantic, structural, syntax and robustness evidence and records each
bounded claim's remaining limits. This anchor check does not execute queries;
the existing Go and reference suites remain responsible for their assertions.

Each fuzz artifact also contains the raw `fuzz.log` and `report.json`: target,
actual Go version, source revision, workflow URL, exit status, corpus counts and
verified native Go reproducer paths with replay commands. Counterexample
fingerprints depend on target and input bytes, so the same input groups across
runs. A failure without a verified reproducer stays an explicit unclassified
failure; a timeout alone is not evidence of a parser bug. Every failing mutation
still fails its job.

Download and extract reports before model-led investigation. From a checkout of
the pinned testkit, group multiple reports without running their content:

```sh
python3 scripts/fuzz_report.py summarize /path/to/first/report.json /path/to/second/report.json
```

Start one scoped fix from a unique reproducer or a documented contract gap.
Reuse existing evidence before adding a new corpus or oracle. Exhaust a finite
query domain deterministically when practical; reserve mutation for broader
input domains. Preserve original failures and exact toolchain details.

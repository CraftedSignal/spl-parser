# SPL Boolean conformance

Extend automated semantic discovery without another manual query audit. Root
SPL tests compare selected expression fingerprints; the nested generator has
event-truth helpers, but root fuzzing currently checks crashes/basic shape.

Add one strict test-only Boolean truth evaluator and an exhaustive finite
conformance catalog. Use fully parenthesized `where` expressions over at most three present,
string-valued fields. Independently authored truth masks are the oracle; expected
answers must not come from the production parser or renderer. Evaluate all eight
assignments. Require complete expressions, exact authored predicate coverage and
correct typed literals. Reject unsupported nodes/operators/arity rather than
interpreting them as false. Validate all children, even if a Boolean result could
short-circuit. Missing/null/multivalue semantics remain outside this finite domain.

Ground the fixture syntax in Splunk Enterprise 10.2's `where` and predicate docs:

- https://help.splunk.com/en/splunk-enterprise/search/spl-search-reference/10.2/search-commands/where
- https://help.splunk.com/en/splunk-enterprise/search/search-manual/10.2/expressions-and-predicates/predicate-expressions

Catalog examples, assignment bits a=1,b=2,c=4:
`a AND (b OR c)` -> 0xA8; `(a AND b) OR c` -> 0xF8;
`NOT (a OR b)` -> 0x11; `NOT (a AND b)` -> 0x77.
Include exact case and literal wildcard witnesses without claiming Splunk server
execution. Keep field names safe and literal generation bounded/escaped correctly.

Check direct/context extraction and semantic APIs deterministically. Bounds:
4096 query bytes, three fields, eight assignments and bounded fixed templates.
Enumerate the complete 360-query catalog once per ordinary test run. A mutation
target over exactly the same finite catalog adds no query coverage and is omitted;
existing scheduled fuzz targets and workflow/toolchain files remain unchanged.
No production edits without a minimized, specification-backed failure and a
separately approved scoped correction.

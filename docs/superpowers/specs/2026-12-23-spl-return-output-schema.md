# SPL `return <field>` Output Schema

## Intent

Expose the documented static output schema for the narrow native form
`return <field>` in SPL ordered dataflow. Splunk documents that `return` emits
one output event with one attribute named `search`; the selected input field
contributes to that search fragment, but the parser does not know its runtime
value.

## Goals

- Recognize a generic pipeline command spelled `return` with exactly one plain
  field argument.
- Preserve the authored stage and represent one `search` output binding.
- Make the output scope closed to that one field and retain its input scope as
  the value dependency.
- Verify public output through the legacy and V2 extraction APIs.

## Non-goals

- Parse count arguments, aliases, multiple fields, `$field` arguments, or
  other documented `return` forms.
- Evaluate the search-fragment text, row selection, event values, or execution.
- Infer that the selected input field remains available after `return`.

## Approaches

- Keep every `return` stage opaque. This is safe but leaves the documented
  one-field result schema unavailable to field-scope consumers.
- Model all documented argument forms. This requires a broader syntax and
  validation surface for counts, aliases, and field forms that the current
  stage model does not need to describe the fixed output schema.
- **Selected:** model only `return <field>` with one plain field argument.
  This adds a precise bounded output-schema fact while all other forms remain
  opaque.

## Contract

For `| makeresults | return _time`, the `return` stage has command `return`,
effect `project`, one generated binding named `search`, and a closed output
scope whose parent is the input scope. The binding records the input scope as
its dependency. A following reference to `search` resolves to the binding;
the former `_time` field is absent from the closed output scope.

The contract describes a static field name and lineage only. It does not
describe the generated string, event count, field presence, or backend
execution. Other `return` argument forms remain opaque.

## Primary reference

Splunk Enterprise Search Reference, `return` command:
https://help.splunk.com/en/splunk-enterprise/search/spl-search-reference/10.0/search-commands/return

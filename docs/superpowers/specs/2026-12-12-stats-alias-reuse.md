# Bounded stats alias reuse validation

Splunk's [stats reference](https://help.splunk.com/en/splunk-enterprise/search/spl-search-reference/9.4/search-commands/stats#renaming-fields) declares `stats first(host) AS site, first(host) AS report` invalid. Reject the same parsed calculation assigned two distinct explicit aliases in one stats stage. Compare native argument token streams after existing public normalization (including `==` to `=`), normalizing function case only; preserve argument token boundaries, text, quotes and case. Decode aliases and compare their field identities case-sensitively. This is static syntax validation, not backend execution evidence.

Validate once natively and cache the outcome on the stats context. Extraction consumes that outcome to retain the diagnostic, withhold its authoritative expression/dataflow and invalid-stage output names, and preserve best-effort predicates and authored aliases. Later valid stage metadata remains available. Do not extend the rule to eventstats or streamstats. Do not equate shorthand, function synonyms, equivalent quote spellings, or different eval expressions.

The validator must be linear, budgeted before token-text materialization and safe around recovery. No partial native result may count as validation. Existing parser errors already withhold dataflow; no dataflow builder change is needed.

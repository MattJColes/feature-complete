// Package contract holds the Go types for the run contract between fcx and
// fc-runner: the request, the NDJSON events, the result, criteria, findings
// and the evidence index. The JSON Schemas in schemas/ are the source of
// truth, embedded by the schemas package.
//
// Validation uses github.com/santhosh-tekuri/jsonschema/v6. It supports
// draft 2020-12, asserts formats such as date-time and uri, and runs pattern
// keywords on Go's regexp package, whose RE2 syntax every schema pattern
// keeps to. It never fetches a schema: every $ref resolves to an embedded
// file.
package contract

package contract

import (
	"bytes"
	"fmt"
	"io/fs"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/MattJColes/feature-complete/schemas"
)

// Kind names a document the contract validates.
type Kind string

// The documents Validate accepts.
const (
	KindRequest       Kind = "run-request"
	KindEvent         Kind = "run-event"
	KindResult        Kind = "run-result"
	KindEvidenceIndex Kind = "evidence"
	KindCriterion     Kind = "criterion"
	KindFinding       Kind = "finding"
)

func kinds() []Kind {
	return []Kind{KindRequest, KindEvent, KindResult, KindEvidenceIndex, KindCriterion, KindFinding}
}

// versioned reports whether a kind carries contract_version. The evidence
// index has its own schema_version, and criteria and findings travel inside
// versioned documents.
func (k Kind) versioned() bool {
	return k == KindRequest || k == KindEvent || k == KindResult
}

const schemaBase = "https://feature-complete.coles.codes/schemas/v1/"

// Validator checks documents against the embedded schemas. Build one with
// NewValidator and reuse it; it is safe for concurrent use.
type Validator struct {
	strict  map[Kind]*jsonschema.Schema
	lenient map[Kind]*jsonschema.Schema
}

// NewValidator compiles every embedded schema twice: as written, and with
// additionalProperties relaxed for documents from a newer minor.
func NewValidator() (*Validator, error) {
	strict, err := compile(false)
	if err != nil {
		return nil, err
	}
	lenient, err := compile(true)
	if err != nil {
		return nil, err
	}
	return &Validator{strict: strict, lenient: lenient}, nil
}

// Validate checks data against the schema for kind. A versioned document
// from a different major is refused with a *VersionError. One from a newer
// minor of the same major is checked against every rule this build knows,
// but its unknown fields are ignored.
func (v *Validator) Validate(kind Kind, data []byte) error {
	strict, ok := v.strict[kind]
	if !ok {
		return fmt.Errorf("unknown document kind %q", kind)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("%s is not valid JSON: %w", kind, err)
	}
	schema := strict
	if kind.versioned() {
		if version, ok := contractVersion(doc); ok {
			newer, err := compareVersion(version)
			if err != nil {
				return fmt.Errorf("%s: %w", kind, err)
			}
			if newer {
				schema = v.lenient[kind]
			}
		}
	}
	if err := schema.Validate(doc); err != nil {
		return fmt.Errorf("%s does not match its schema: %w", kind, err)
	}
	return nil
}

// contractVersion returns the document's contract_version when it is a
// string. A missing or mistyped version is left to the schema to report.
func contractVersion(doc any) (string, bool) {
	obj, ok := doc.(map[string]any)
	if !ok {
		return "", false
	}
	version, ok := obj["contract_version"].(string)
	return version, ok
}

func compile(relax bool) (map[Kind]*jsonschema.Schema, error) {
	c := jsonschema.NewCompiler()
	c.DefaultDraft(jsonschema.Draft2020)
	c.AssertFormat()
	c.UseLoader(embeddedOnly{})

	files, err := fs.Glob(schemas.FS, "*.schema.json")
	if err != nil {
		return nil, fmt.Errorf("list embedded schemas: %w", err)
	}
	for _, name := range files {
		raw, err := schemas.FS.ReadFile(name)
		if err != nil {
			return nil, fmt.Errorf("read embedded schema %s: %w", name, err)
		}
		doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err != nil {
			return nil, fmt.Errorf("parse embedded schema %s: %w", name, err)
		}
		if relax {
			relaxAdditionalProperties(doc)
		}
		if err := c.AddResource(schemaBase+name, doc); err != nil {
			return nil, fmt.Errorf("add schema %s: %w", name, err)
		}
	}

	compiled := make(map[Kind]*jsonschema.Schema, len(kinds()))
	for _, k := range kinds() {
		s, err := c.Compile(schemaBase + string(k) + ".schema.json")
		if err != nil {
			return nil, fmt.Errorf("compile %s schema: %w", k, err)
		}
		compiled[k] = s
	}
	return compiled, nil
}

// relaxAdditionalProperties removes every "additionalProperties": false, so
// a newer minor's new optional fields pass while every other rule holds.
func relaxAdditionalProperties(node any) {
	switch n := node.(type) {
	case map[string]any:
		if ap, ok := n["additionalProperties"].(bool); ok && !ap {
			delete(n, "additionalProperties")
		}
		for _, child := range n {
			relaxAdditionalProperties(child)
		}
	case []any:
		for _, child := range n {
			relaxAdditionalProperties(child)
		}
	}
}

// embeddedOnly refuses every schema load. All schemas are added from the
// embedded files first, so a load means a $ref points outside them.
type embeddedOnly struct{}

func (embeddedOnly) Load(url string) (any, error) {
	return nil, fmt.Errorf("schema %s is not embedded; refusing to fetch it", strings.TrimSpace(url))
}

// Package schemas embeds the JSON Schemas in this folder, the source of truth
// for the run contract and the manifest. Both binaries validate against these
// copies, so neither reads schema files at run time.
package schemas

import "embed"

// FS holds every *.schema.json file in this folder.
//
//go:embed *.schema.json
var FS embed.FS

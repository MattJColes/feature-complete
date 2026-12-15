// Package schemas embeds the JSON Schemas in this folder, the source of truth
// for the run contract and the manifest. Both binaries validate against these
// copies, so neither reads schema files at run time.
//
// The model folder holds the schemas of model replies. Each stands alone,
// with no $ref, because it is sent to the model with the request.
package schemas

import "embed"

// FS holds every *.schema.json file in this folder and in model/.
//
//go:embed *.schema.json model/*.schema.json
var FS embed.FS

// Package schemas embeds the schemas of the Tudeo languages as written, in YAML.
package schemas

import "embed"

// FS holds 1/<name>.schema.yaml and 1/visual/<form>.schema.yaml.
//
//go:embed 1/*.schema.yaml 1/visual/*.schema.yaml
var FS embed.FS

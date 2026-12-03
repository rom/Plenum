// Package integrations embeds the sources of the presentation-tool and
// meeting integrations (PowerPoint add-in, Google Slides add-on, Microsoft
// Teams app, Zoom App). Plenum serves them at /integrations/... with the
// server's public URL filled into the manifests; see docs/INTEGRATIONS.md.
package integrations

import (
	"embed"
	"io/fs"
)

//go:embed shared powerpoint teams zoom google-slides
var files embed.FS

// FS returns the integration sources.
func FS() fs.FS { return files }

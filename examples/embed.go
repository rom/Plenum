// Package examples embeds the example presentations, which double as the
// built-in templates offered in the editor.
package examples

import (
	"embed"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/rom/plenum/internal/model"
)

//go:embed presentations/*.yaml
var files embed.FS

// Example is one example presentation.
type Example struct {
	ID           string
	Presentation *model.Presentation
	// Meta is the file's `template:` block: the purpose, tags and
	// running time the templates dialog filters by.
	Meta model.TemplateMeta
}

// file is the YAML of an example: a presentation plus its template
// metadata.
type file struct {
	model.Presentation `yaml:",inline"`
	Template           *model.TemplateMeta `yaml:"template"`
}

// Load parses and validates all examples.
func Load() ([]Example, error) { return load(files) }

func load(fsys fs.FS) ([]Example, error) {
	names, err := fs.Glob(fsys, "presentations/*.yaml")
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	var out []Example
	for _, n := range names {
		b, err := fs.ReadFile(fsys, n)
		if err != nil {
			return nil, err
		}
		var f file
		dec := yaml.NewDecoder(strings.NewReader(string(b)))
		dec.KnownFields(true)
		if err := dec.Decode(&f); err != nil {
			return nil, fmt.Errorf("%s: %w", n, err)
		}
		if f.Template == nil {
			return nil, fmt.Errorf("%s: the template block (category, tags) is missing", n)
		}
		if err := f.Template.Validate(); err != nil {
			return nil, fmt.Errorf("%s: %w", n, err)
		}
		p := f.Presentation
		if err := model.Normalize(&p); err != nil {
			return nil, fmt.Errorf("%s: %w", n, err)
		}
		out = append(out, Example{ID: strings.TrimSuffix(path.Base(n), ".yaml"), Presentation: &p, Meta: *f.Template})
	}
	return out, nil
}

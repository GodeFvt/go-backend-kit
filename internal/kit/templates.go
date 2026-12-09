package kit

import (
	"bytes"
	"embed"
	"fmt"
	"go/format"
	"text/template"
)

//go:embed templates
var templates embed.FS

func render(name, dest string, data any) ([]byte, error) {
	content, err := templates.ReadFile("templates/" + name)
	if err != nil {
		return nil, err
	}
	tmpl, err := template.New(name).Option("missingkey=error").Parse(string(content))
	if err != nil {
		return nil, err
	}
	var buffer bytes.Buffer
	if err := tmpl.Execute(&buffer, data); err != nil {
		return nil, err
	}
	if len(dest) >= 3 && dest[len(dest)-3:] == ".go" {
		body, err := format.Source(buffer.Bytes())
		if err != nil {
			return nil, fmt.Errorf("format %s: %w", dest, err)
		}
		return body, nil
	}
	return buffer.Bytes(), nil
}

type featureData struct {
	project
	feature
}

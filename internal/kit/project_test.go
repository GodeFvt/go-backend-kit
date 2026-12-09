package kit

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestRenderAndBundleFeature(t *testing.T) {
	for _, mode := range []string{"sqlx", "gorm"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			p := project{Schema: manifestVersion, Module: "example.com/test-api", PostgresAccess: mode,
				Features: []feature{{Name: "products", DB: "postgres"}, {Name: "auditlogs", DB: "mongo", GRPC: true}}}
			for path, template := range projectTemplates {
				body, err := render(template, path, p)
				if err != nil {
					t.Fatal(err)
				}
				if err := writeStage(root, path, body); err != nil {
					t.Fatal(err)
				}
			}

			for _, f := range p.Features {
				changes, err := featureFiles(root, p, f)
				if err != nil {
					t.Fatal(err)
				}
				changes, err = completeFeature(t.Context(), root, p, f, changes)
				if err != nil {
					t.Fatal(err)
				}
				if err := apply(root, changes); err != nil {
					t.Fatal(err)
				}
				p, err = loadProject(root)
				if err != nil {
					t.Fatal(err)
				}
			}
			if _, err := render("feature/grpc.go.tmpl", "server.go", featureData{project: p, feature: p.Features[1]}); err != nil {
				t.Fatal(err)
			}
			body, err := readProjectFile(root, "api-spec/openapi_bundle.json")
			if err != nil {
				t.Fatal(err)
			}
			var bundle struct {
				Paths map[string]map[string]json.RawMessage
			}
			if err := json.Unmarshal(body, &bundle); err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"/v1/products", "/v1/auditlogs"} {
				path := bundle.Paths[name]
				if path["get"] == nil || path["post"] == nil {
					t.Fatalf("missing GET or POST from bundled %s", name)
				}
			}
			if bytes.Contains(body, []byte("../")) || bytes.Contains(body, []byte(".yml")) {
				t.Fatalf("bundled document contains external references")
			}
			before, err := readProjectFile(root, manifestPath)
			if err != nil {
				t.Fatal(err)
			}
			if err := addFeature(t.Context(), root, "products", "postgres"); err == nil {
				t.Fatal("adding duplicate feature succeeded")
			}
			after, err := readProjectFile(root, manifestPath)
			if err != nil || !bytes.Equal(after, before) {
				t.Fatal("manifest changed after a duplicate")
			}
		})
	}
}

func TestApplyPreservesExistingOutput(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "service.go")
	if err := os.WriteFile(path, []byte("user-owned"), 0644); err != nil {
		t.Fatal(err)
	}
	err := apply(root, []fileChange{
		{path: "new-file.go", after: []byte("new file")},
		{path: "service.go", after: []byte("generated")},
	})
	if err == nil {
		t.Fatal("overwriting an existing file succeeded")
	}
	content, err := os.ReadFile(path)
	if err != nil || string(content) != "user-owned" {
		t.Fatalf("existing file changed: %q, %v", content, err)
	}
	if _, err := os.Stat(filepath.Join(root, "new-file.go")); !os.IsNotExist(err) {
		t.Fatalf("a file was written before preflight completed: %v", err)
	}
}

func TestRegistryDigestAllowsCheckoutLineEndings(t *testing.T) {
	if digest([]byte("package app\n")) != digest([]byte("package app\r\n")) {
		t.Fatal("checkout line endings changed the registry digest")
	}
}

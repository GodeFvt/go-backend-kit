package kit

import (
	"bytes"
	"strings"
	"testing"
)

func TestIntegrationsUpgradeAnExistingProject(t *testing.T) {
	root := t.TempDir()
	p := project{
		Schema: manifestVersion, Module: "example.com/inventory", PostgresAccess: "sqlx",
		Features: []feature{{Name: "items", DB: "postgres"}},
	}
	for path, template := range projectTemplates {
		body, err := render(template, path, p)
		if err != nil {
			t.Fatal(err)
		}
		if path == "internal/app/app.go" {
			body = append(body, []byte("\n// This comment belongs to the application.\n")...)
		}
		if err := writeStage(root, path, body); err != nil {
			t.Fatal(err)
		}
	}
	initial, err := featureFiles(root, p, p.Features[0])
	if err != nil {
		t.Fatal(err)
	}
	initial, err = completeFeature(t.Context(), root, p, p.Features[0], initial)
	if err != nil {
		t.Fatal(err)
	}
	if err := apply(root, initial); err != nil {
		t.Fatal(err)
	}

	if err := addIntegration(t.Context(), root, "cookies"); err != nil {
		t.Fatal(err)
	}
	p, err = loadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Cookies || p.Redis || p.Schema != integrationManifestVersion {
		t.Fatalf("unexpected integration options: %+v", p.integrationOptions)
	}
	app, err := readProjectFile(root, "internal/app/app.go")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(app, []byte("// This comment belongs to the application.")) ||
		bytes.Count(app, []byte("openIntegrations(ctx, router)")) != 1 {
		t.Fatalf("startup integration did not preserve the application code")
	}
	spec, err := readProjectFile(root, "api-spec/openapi_bundle.json")
	if err != nil || !bytes.Contains(spec, []byte("/v1/preferences/theme")) {
		t.Fatalf("cookie path missing in bundle: %v", err)
	}
	if err := addIntegration(t.Context(), root, "cookies"); err == nil {
		t.Fatal("duplicate cookie installation succeeded")
	}
	p.Redis = true
	more, err := integrationFiles(t.Context(), root, p, integrationOptions{Redis: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := apply(root, more); err != nil {
		t.Fatal(err)
	}
	after, err := readProjectFile(root, "internal/app/app.go")
	if err != nil || !bytes.Equal(after, app) {
		t.Fatal("adding a second integration rewrote the application")
	}
	p, err = loadProject(root)
	if err != nil || !p.Redis || !p.Cookies {
		t.Fatalf("combined options not recorded: %+v, %v", p.integrationOptions, err)
	}
}

func TestAttachIntegrationsRefusesCustomStartupWithoutHooks(t *testing.T) {
	root := t.TempDir()
	const path = "internal/app/app.go"
	const app = "package app\nfunc Run() {}\n"
	if err := writeStage(root, path, []byte(app)); err != nil {
		t.Fatal(err)
	}
	if _, err := attachIntegrations(root); err == nil || !strings.Contains(err.Error(), "hooks") {
		t.Fatalf("unexpected result for custom startup: %v", err)
	}
	after, err := readProjectFile(root, path)
	if err != nil || string(after) != app {
		t.Fatal("custom startup changed")
	}
}

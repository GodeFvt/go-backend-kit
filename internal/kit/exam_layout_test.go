package kit

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestExamLayoutGeneratesVersionedServices(t *testing.T) {
	root := t.TempDir()
	p := project{
		Schema: examLayoutVersion, Module: "example.com/service", PostgresAccess: "sqlx",
		Features: []feature{{Name: "items", DB: "postgres"}},
	}
	for path, tmpl := range examProjectTemplates {
		body, err := render(tmpl, path, p)
		if err != nil {
			t.Fatal(err)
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

	p, err = loadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	initial, err = integrationFiles(t.Context(), root, p, integrationOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := apply(root, initial); err != nil {
		t.Fatal(err)
	}

	mainBefore, err := readProjectFile(root, "main.go")
	if err != nil {
		t.Fatal(err)
	}
	if err := addFeature(t.Context(), root, "admissions", "postgres"); err != nil {
		t.Fatal(err)
	}
	if err := addFeature(t.Context(), root, "auditlogs", "mongo"); err != nil {
		t.Fatal(err)
	}
	if err := addIntegration(t.Context(), root, "cookies"); err != nil {
		t.Fatal(err)
	}
	if err := rebuildBundle(t.Context(), root); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{
		"route/v1/admissions_route.go",
		"service/admissions/v1/handler.go",
		"service/admissions/v1/usecase.go",
		"service/admissions/v1/repository.go",
		"service/admissions/v1/repository/psql_admissions_repository.go",
		"service/auditlogs/v1/repository/mongo_auditlogs_repository.go",
		"models/dto/admissions_dto.go",
		"models/entity/admissions.go",
		"models/filter/admissions_filter.go",
		"migrations/database/postgres/000002_create_admissions.up.sql",
		"migrations/database/mongo/000001_create_auditlogs.up.json",
		"api-spec/admissions/v1/openapi_bundle.json",
		"api-spec/auditlogs/v1/openapi_bundle.yml",
		"api-spec/preference/v1/openapi_bundle.json",
	} {
		if _, err := os.Stat(filepath.Join(root, path)); err != nil {
			t.Errorf("%s: %v", path, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "internal")); !os.IsNotExist(err) {
		t.Errorf("generated service unexpectedly contains internal/: %v", err)
	}
	mainAfter, err := readProjectFile(root, "main.go")
	if err != nil || !bytes.Equal(mainBefore, mainAfter) {
		t.Fatal("feature or integration command rewrote the user-owned main.go")
	}

	doc, err := readProjectFile(root, "api-spec/openapi_bundle.json")
	if err != nil {
		t.Fatal(err)
	}
	var bundle struct {
		Paths map[string]map[string]json.RawMessage
	}
	if err := json.Unmarshal(doc, &bundle); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/v1/items", "/v1/admissions", "/v1/auditlogs", "/v1/preferences/theme"} {
		if bundle.Paths[path]["get"] == nil {
			t.Errorf("combined spec is missing GET %s", path)
		}
	}
}

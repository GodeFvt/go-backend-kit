package kit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const sampleFeature = "items"

var projectTemplates = map[string]string{
	"go.mod":                        "project/go.mod.tmpl",
	".gitignore":                    "project/gitignore.tmpl",
	".env.example":                  "project/env-example.tmpl",
	"compose.yml":                   "project/compose.yml.tmpl",
	"cmd/api/main.go":               "project/main.go.tmpl",
	"internal/app/app.go":           "project/app.go.tmpl",
	"internal/app/server.go":        "project/server.go.tmpl",
	"internal/app/manual.go":        "project/manual.go.tmpl",
	"internal/db/db.go":             "project/db.go.tmpl",
	"internal/httpx/http.go":        "project/http.go.tmpl",
	"api-spec/docs.go":              "project/docs.go.tmpl",
	"api-spec/openapi.yml":          "project/openapi.yml.tmpl",
	"api-spec/components/error.yml": "project/error.yml.tmpl",
	"README.md":                     "project/readme.md.tmpl",
	"docs/project-structure.md":     "project/structure.md.tmpl",
	"docs/migrations.md":            "project/migrations.md.tmpl",
	"docs/swagger.md":               "project/swagger.md.tmpl",
	"docs/grpc.md":                  "project/grpc.md.tmpl",
}

func newProject(ctx context.Context, name, module, access string, options integrationOptions) (string, error) {
	p := project{
		Schema: examLayoutVersion, Module: module, PostgresAccess: access,
		Features:           []feature{{Name: sampleFeature, DB: "postgres"}},
		integrationOptions: options,
	}
	if err := p.validate(); err != nil {
		return "", err
	}
	target, err := filepath.Abs(name)
	if err != nil {
		return "", err
	}
	parent := filepath.Dir(target)
	if _, err := os.Lstat(target); err == nil {
		return "", fmt.Errorf("project path %s already exists", target)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	stage, err := os.MkdirTemp(parent, ".bekit-new-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	for path, template := range examProjectTemplates {
		data, err := render(template, path, p)
		if err != nil {
			return "", err
		}
		if err := writeStage(stage, path, data); err != nil {
			return "", err
		}
	}

	changes, err := featureFiles(stage, p, p.Features[0])
	if err != nil {
		return "", err
	}
	changes, err = completeFeature(ctx, stage, p, p.Features[0], changes)
	if err != nil {
		return "", err
	}
	if err := apply(stage, changes); err != nil {
		return "", err
	}
	p, err = loadProject(stage)
	if err != nil {
		return "", err
	}
	extra, err := integrationFiles(ctx, stage, p, options)
	if err != nil {
		return "", err
	}
	if err := apply(stage, extra); err != nil {
		return "", err
	}
	if err := runGo(ctx, stage, "mod", "tidy"); err != nil {
		return "", err
	}
	changes, err = filesIn(stage)
	if err != nil {
		return "", err
	}
	if err := os.Mkdir(target, 0755); err != nil {
		return "", err
	}
	if err := apply(target, changes); err != nil {
		_ = os.Remove(target)
		return "", err
	}
	return target, nil
}

func addFeature(ctx context.Context, root, name, db string) error {
	if err := validateFeature(name, db); err != nil {
		return err
	}
	unlock, err := lockProject(root, ".bekit.lock")
	if err != nil {
		return err
	}
	defer unlock()
	p, err := loadProject(root)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(p.Features, func(f feature) bool { return name == f.Name }) {
		return fmt.Errorf("feature %q already exists", name)
	}
	f := feature{Name: name, DB: db}
	p.Features = append(p.Features, f)
	changes, err := featureFiles(root, p, f)
	if err != nil {
		return err
	}
	changes, err = completeFeature(ctx, root, p, f, changes)
	if err != nil {
		return err
	}
	return apply(root, changes)
}

func featureFiles(root string, p project, f feature) ([]fileChange, error) {
	base := "internal/" + f.Name + "/v1/"
	variant := f.DB
	if variant == "postgres" {
		variant = p.PostgresAccess
	}
	files := map[string]string{
		base + "model.go":                               "feature/model.go.tmpl",
		base + "usecase/service.go":                     "feature/service.go.tmpl",
		base + "handler/http.go":                        "feature/handler.go.tmpl",
		base + "handler/dto.go":                         "feature/dto.go.tmpl",
		base + "repository/repository.go":               "feature/" + variant + ".go.tmpl",
		specPath(f):                                     "feature/path.yml.tmpl",
		"api-spec/" + f.Name + "/v1/schemas/record.yml": "feature/record.yml.tmpl",
		"docs/specs/" + f.Name + ".md":                  "feature/spec.md.tmpl",
	}
	migrationDir := "migrations/" + f.DB
	if p.ExamLayout() {
		files = examFeatureTemplates(f, variant)
		migrationDir = "migrations/database/" + f.DB
	}
	version, err := nextMigration(root, migrationDir)
	if err != nil {
		return nil, err
	}
	ext := "sql"
	if f.DB == "mongo" {
		ext = "json"
	}
	for _, direction := range []string{"up", "down"} {
		path := fmt.Sprintf("%s/%06d_create_%s.%s.%s", migrationDir, version, f.Name, direction, ext)
		files[path] = "feature/" + f.DB + "." + direction + ".tmpl"
	}
	changes := make([]fileChange, 0, len(files))
	for path, tmpl := range files {
		body, err := render(tmpl, path, featureData{project: p, feature: f})
		if err != nil {
			return nil, err
		}
		changes = append(changes, fileChange{path: path, after: body})
	}
	return changes, nil
}

func completeFeature(ctx context.Context, root string, p project, f feature, changes []fileChange) ([]fileChange, error) {
	spec, err := addSpecPath(root, p, f)
	if err != nil {
		return nil, err
	}
	changes = append(changes, spec)
	bundles, err := specBundles(ctx, root, changes)
	if err != nil {
		return nil, err
	}
	return projectChanges(root, p, append(changes, bundles...))
}

func projectChanges(root string, p project, changes []fileChange) ([]fileChange, error) {
	registryFile, template, manual := registryPath, "project/wire.go.tmpl", "internal/app/manual.go"
	if p.ExamLayout() {
		registryFile, template, manual = "services_gen.go", "exam/services.go.tmpl", "route/v1/route.go or main.go"
	}
	oldRegistry, err := optionalFile(root, registryFile)
	if err != nil {
		return nil, err
	}
	if p.RegistryHash != "" && (oldRegistry == nil || p.RegistryHash != digest(oldRegistry)) {
		return nil, fmt.Errorf("%s changed outside bekit; put custom wiring in %s", registryFile, manual)
	}
	if p.RegistryHash == "" && oldRegistry != nil {
		return nil, fmt.Errorf("%s already exists without a matching manifest", registryFile)
	}
	registry, err := render(template, registryFile, p)
	if err != nil {
		return nil, err
	}
	p.RegistryHash = digest(registry)
	body, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return nil, err
	}
	before, err := optionalFile(root, manifestPath)
	if err != nil {
		return nil, err
	}
	return append(changes, fileChange{path: registryFile, before: oldRegistry, after: registry},
		fileChange{path: manifestPath, before: before, after: append(body, '\n')}), nil
}

func optionalFile(root, rel string) ([]byte, error) {
	content, err := readProjectFile(root, rel)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return content, err
}

func nextMigration(root, dir string) (int64, error) {
	if err := checkPath(root, dir); err != nil {
		return 0, err
	}
	entries, err := os.ReadDir(filepath.Join(root, dir))
	if errors.Is(err, fs.ErrNotExist) {
		return 1, nil
	}
	if err != nil {
		return 0, err
	}
	var greatest int64
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		prefix, _, found := strings.Cut(entry.Name(), "_")
		if !found {
			continue
		}
		v, err := strconv.ParseInt(prefix, 10, 64)
		if err == nil {
			greatest = max(greatest, v)
		}
	}
	if greatest == 1<<63-1 {
		return 0, fmt.Errorf("migration version is exhausted in %s", dir)
	}
	return greatest + 1, nil
}

func runCommand(ctx context.Context, dir, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "GOWORK=off")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %s: %w\n%s", name, strings.Join(args, " "), err, strings.TrimSpace(string(output)))
	}
	return nil
}

func runGo(ctx context.Context, dir string, args ...string) error {
	return runCommand(ctx, dir, "go", args...)
}

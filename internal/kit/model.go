package kit

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
)

const manifestPath = ".bekit.json"
const registryPath = "internal/app/wire_gen.go"
const manifestVersion = 1
const integrationManifestVersion = 2
const examLayoutVersion = 3

var featureName = regexp.MustCompile(`^[a-z][a-z0-9]{0,39}$`)

type feature struct {
	Name string `json:"name"`
	DB   string `json:"db"`
	GRPC bool   `json:"grpc,omitempty"`
}

func (f feature) Type() string {
	return strings.ToUpper(f.Name[:1]) + f.Name[1:]
}

type project struct {
	Schema          int       `json:"schema"`
	Module          string    `json:"module"`
	PostgresAccess  string    `json:"postgres_access"`
	RegistryHash    string    `json:"registry_sha256"`
	IntegrationHash string    `json:"integration_sha256,omitempty"`
	Features        []feature `json:"features"`
	integrationOptions
}

type integrationOptions struct {
	Redis   bool `json:"redis,omitempty"`
	Cookies bool `json:"cookies,omitempty"`
}

func (o integrationOptions) enabled() bool {
	return o.Redis || o.Cookies
}

func (p project) HasStore(name string) bool {
	return slices.ContainsFunc(p.Features, func(f feature) bool { return f.DB == name })
}

func (p project) HasGRPC() bool {
	return slices.ContainsFunc(p.Features, func(f feature) bool { return f.GRPC })
}

func (p project) ExamLayout() bool { return p.Schema == examLayoutVersion }

func (p project) validate() error {
	if p.Schema != manifestVersion && p.Schema != integrationManifestVersion && !p.ExamLayout() {
		return fmt.Errorf("unsupported .bekit.json schema %d", p.Schema)
	}
	if !p.ExamLayout() && p.integrationOptions.enabled() != (p.Schema == integrationManifestVersion) {
		return fmt.Errorf("integration options do not match .bekit.json schema %d", p.Schema)
	}
	if err := module.CheckPath(p.Module); err != nil {
		return fmt.Errorf("invalid --module: %w", err)
	}
	if p.PostgresAccess != "sqlx" && p.PostgresAccess != "gorm" {
		return fmt.Errorf("--postgres-access must be sqlx or gorm")
	}
	names := make(map[string]bool, len(p.Features))
	for _, f := range p.Features {
		if err := validateFeature(f.Name, f.DB); err != nil {
			return err
		}
		if names[f.Name] {
			return fmt.Errorf("feature %q appears more than once", f.Name)
		}
		names[f.Name] = true
	}
	return nil
}

func validateFeature(name, db string) error {
	if !featureName.MatchString(name) || token.Lookup(name).IsKeyword() || windowsName(name) {
		return fmt.Errorf("feature name %q must be a lowercase letter followed by up to 39 lowercase letters or digits, and portable across operating systems", name)
	}
	if db != "postgres" && db != "mongo" {
		return fmt.Errorf("--db must be postgres or mongo")
	}
	return nil
}

func windowsName(name string) bool {
	switch name {
	case "con", "prn", "aux", "nul":
		return true
	}
	return len(name) == 4 && (strings.HasPrefix(name, "com") || strings.HasPrefix(name, "lpt")) &&
		name[3] >= '0' && name[3] <= '9'
}

func loadProject(root string) (project, error) {
	var p project
	body, err := readProjectFile(root, manifestPath)
	if err != nil {
		return p, fmt.Errorf("read %s (run from a project created by bekit): %w", manifestPath, err)
	}
	if err := json.Unmarshal(body, &p); err != nil {
		return p, fmt.Errorf("read %s: %w", manifestPath, err)
	}
	if err := p.validate(); err != nil {
		return p, err
	}
	mod, err := readProjectFile(root, "go.mod")
	if err != nil {
		return p, err
	}
	if modfile.ModulePath(mod) != p.Module {
		return p, fmt.Errorf("%s does not match the module in go.mod", manifestPath)
	}
	return p, nil
}

func readProjectFile(root, rel string) ([]byte, error) {
	if err := checkPath(root, rel); err != nil {
		return nil, err
	}
	return os.ReadFile(filepath.Join(root, rel))
}

func digest(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))))
}

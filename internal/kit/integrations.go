package kit

import (
	"bytes"
	"context"
	"fmt"
	"go/format"

	"golang.org/x/mod/module"
)

const redisVersion = "v9.24.1"
const integrationRegistry = "internal/app/integrations_gen.go"

func (p project) RedisVersion() string {
	return redisVersion
}

func addIntegration(ctx context.Context, root, name string) error {
	unlock, err := lockProject(root, ".bekit.lock")
	if err != nil {
		return err
	}
	defer unlock()

	p, err := loadProject(root)
	if err != nil {
		return err
	}
	var added integrationOptions
	switch name {
	case "redis":
		if p.Redis {
			return fmt.Errorf("Redis is already enabled")
		}
		p.Redis, added.Redis = true, true
	case "cookies":
		if p.Cookies {
			return fmt.Errorf("cookies are already enabled")
		}
		p.Cookies, added.Cookies = true, true
	default:
		return fmt.Errorf("unknown integration %q", name)
	}
	p.Schema = integrationManifestVersion

	changes, err := integrationFiles(ctx, root, p, added)
	if err != nil {
		return err
	}
	if added.Redis {
		deps, err := moduleDependencies(ctx, root,
			module.Version{Path: "github.com/redis/go-redis/v9", Version: redisVersion})
		if err != nil {
			return err
		}
		changes = append(changes, deps...)
	}
	return apply(root, changes)
}

func integrationFiles(ctx context.Context, root string, p project, added integrationOptions) ([]fileChange, error) {
	const tmpl = "integration/"
	files := make(map[string]string)
	var changes []fileChange
	before, err := optionalFile(root, integrationRegistry)
	if err != nil {
		return nil, err
	}
	if p.IntegrationHash == "" {
		if before != nil {
			return nil, fmt.Errorf("%s already exists without a matching manifest", integrationRegistry)
		}
		app, err := attachIntegrations(root)
		if err != nil {
			return nil, err
		}
		changes = append(changes, app)
		files["internal/app/integrations_manual.go"] = tmpl + "manual.go.tmpl"
	} else if before == nil || p.IntegrationHash != digest(before) {
		return nil, fmt.Errorf("%s changed outside bekit; put application wiring in internal/app/integrations_manual.go", integrationRegistry)
	}

	if added.Redis {
		files["internal/redisx/client.go"] = tmpl + "redis.go.tmpl"
		files["compose.redis.yml"] = tmpl + "redis.compose.yml.tmpl"
		files["docs/redis.md"] = tmpl + "redis.md.tmpl"
	}
	if added.Cookies {
		files["internal/cookiex/cookie.go"] = tmpl + "cookie.go.tmpl"
		files["internal/preferences/v1/handler/http.go"] = tmpl + "preferences.go.tmpl"
		files["api-spec/preferences/v1/paths/theme.yml"] = tmpl + "theme.yml.tmpl"
		files["docs/cookies.md"] = tmpl + "cookies.md.tmpl"
	}

	for path, template := range files {
		body, err := render(template, path, p)
		if err != nil {
			return nil, err
		}
		changes = append(changes, fileChange{path: path, after: body})
	}
	if added.Cookies {
		spec, err := addPathRef(root, "/v1/preferences/theme", "./preferences/v1/paths/theme.yml")
		if err != nil {
			return nil, err
		}
		changes = append(changes, spec)
		bundles, err := specBundles(ctx, root, changes)
		if err != nil {
			return nil, err
		}
		changes = append(changes, bundles...)
	}

	registry, err := render(tmpl+"wiring.go.tmpl", integrationRegistry, p)
	if err != nil {
		return nil, err
	}
	p.IntegrationHash = digest(registry)
	changes = append(changes, fileChange{path: integrationRegistry, before: before, after: registry})
	return projectChanges(root, p, changes)
}

func attachIntegrations(root string) (fileChange, error) {
	const appPath = "internal/app/app.go"
	const start = "\trouter := echo.New()\n"
	const ready = "\t\tif err := databases.Ping(ctx); err != nil {"
	c := fileChange{path: appPath}
	before, err := readProjectFile(root, appPath)
	if err != nil {
		return c, err
	}
	startHook := start + `	integrations, err := openIntegrations(ctx, router)
	if err != nil {
		return err
	}
	defer integrations.close()
`
	body := bytes.ReplaceAll(before, []byte("\r\n"), []byte("\n"))
	if bytes.Count(body, []byte(start)) != 1 || bytes.Count(body, []byte(ready)) != 1 ||
		bytes.Contains(body, []byte("openIntegrations(")) {
		return c, fmt.Errorf("cannot locate the starter's startup and readiness hooks in %s", appPath)
	}
	body = bytes.Replace(body, []byte(start), []byte(startHook), 1)
	body = bytes.Replace(body, []byte(ready), []byte("\t\tif err := integrations.ready(ctx, databases.Ping); err != nil {"), 1)
	if _, err := format.Source(body); err != nil {
		return c, fmt.Errorf("validate integration wiring in %s: %w", appPath, err)
	}
	c.before, c.after = before, body
	return c, nil
}

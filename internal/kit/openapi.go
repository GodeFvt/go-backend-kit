package kit

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"

	"github.com/getkin/kin-openapi/openapi3"
	"go.yaml.in/yaml/v3"
)

const rootSpec = "api-spec/openapi.yml"

func specPath(f feature) string {
	return "api-spec/" + f.Name + "/v1/paths/collection.yml"
}

func addSpecPath(root string, p project, f feature) (fileChange, error) {
	if p.ExamLayout() {
		return addPathRef(root, "/v1/"+f.Name, "./"+f.Name+"/v1/openapi.yml#/paths/~1v1~1"+f.Name)
	}
	return addPathRef(root, "/v1/"+f.Name, "./"+f.Name+"/v1/paths/collection.yml")
}

func addPathRef(root, path, reference string) (fileChange, error) {
	change := fileChange{path: rootSpec}
	content, err := readProjectFile(root, rootSpec)
	if err != nil {
		return change, err
	}
	change.before = content
	var tree yaml.Node
	if err := yaml.Unmarshal(content, &tree); err != nil {
		return change, fmt.Errorf("read %s: %w", rootSpec, err)
	}
	if len(tree.Content) != 1 || tree.Content[0].Kind != yaml.MappingNode {
		return change, fmt.Errorf("expected an OpenAPI object in %s", rootSpec)
	}
	rootNode := tree.Content[0]
	var paths *yaml.Node
	for i := 0; i < len(rootNode.Content); i += 2 {
		if rootNode.Content[i].Value == "paths" {
			paths = rootNode.Content[i+1]
			break
		}
	}
	if paths == nil || paths.Kind != yaml.MappingNode {
		return change, fmt.Errorf("expected a paths mapping in %s", rootSpec)
	}
	for i := 0; i < len(paths.Content); i += 2 {
		if paths.Content[i].Value == path {
			return change, fmt.Errorf("OpenAPI path %s already exists", path)
		}
	}
	var ref yaml.Node
	if err := ref.Encode(map[string]string{"$ref": reference}); err != nil {
		return change, err
	}
	paths.Style = 0
	paths.Content = append(paths.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: path}, &ref)

	var buffer bytes.Buffer
	encoder := yaml.NewEncoder(&buffer)
	encoder.SetIndent(2)
	if err := encoder.Encode(&tree); err != nil {
		return change, err
	}
	if err := encoder.Close(); err != nil {
		return change, err
	}
	change.after = buffer.Bytes()
	return change, nil
}

func rebuildBundle(ctx context.Context, root string) error {
	unlock, err := lockProject(root, ".bekit.lock")
	if err != nil {
		return err
	}
	defer unlock()
	if _, err := loadProject(root); err != nil {
		return err
	}
	changes, err := specBundles(ctx, root, nil)
	if err != nil {
		return err
	}
	return apply(root, changes)
}

func specBundles(ctx context.Context, root string, changes []fileChange) ([]fileChange, error) {
	if err := checkPath(root, "api-spec"); err != nil {
		return nil, err
	}
	stage, err := os.MkdirTemp("", "bekit-openapi-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stage)
	specDir := filepath.Join(root, "api-spec")
	err = filepath.WalkDir(specDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		ext := filepath.Ext(path)
		if ext != ".yml" && ext != ".yaml" && ext != ".json" {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("OpenAPI file %s must not be a symlink", path)
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		body, err := readProjectFile(root, rel)
		if err != nil {
			return err
		}
		return writeStage(stage, rel, body)
	})
	if err != nil {
		return nil, err
	}
	for _, change := range changes {
		if change.path == rootSpec || filepath.Ext(change.path) == ".yml" {
			if err := writeStage(stage, change.path, change.after); err != nil {
				return nil, err
			}
		}
	}

	specs, err := filepath.Glob(filepath.Join(stage, "api-spec", "*", "v1", "openapi.yml"))
	if err != nil {
		return nil, err
	}
	specs = append(specs, filepath.Join(stage, rootSpec))
	var files []fileChange
	for _, spec := range specs {
		bundle, err := bundleSpec(ctx, root, stage, spec)
		if err != nil {
			return nil, err
		}
		files = append(files, bundle...)
	}
	return files, nil
}

func bundleSpec(ctx context.Context, root, stage, spec string) ([]fileChange, error) {
	loader := openapi3.NewLoader()
	loader.Context = ctx
	loader.IsExternalRefsAllowed = true
	loader.ReadFromURIFunc = func(_ *openapi3.Loader, uri *url.URL) ([]byte, error) {
		if uri.Scheme != "" || uri.Host != "" {
			return nil, fmt.Errorf("OpenAPI references must stay inside api-spec: %s", uri)
		}
		path := filepath.FromSlash(uri.Path)
		rel, err := filepath.Rel(filepath.Join(stage, "api-spec"), path)
		if err != nil || !filepath.IsLocal(rel) {
			return nil, fmt.Errorf("OpenAPI references must stay inside api-spec: %s", uri)
		}
		return os.ReadFile(path)
	}
	doc, err := loader.LoadFromFile(spec)
	if err != nil {
		return nil, fmt.Errorf("load OpenAPI: %w", err)
	}
	if err := doc.Validate(ctx); err != nil {
		return nil, fmt.Errorf("validate OpenAPI: %w", err)
	}
	doc.InternalizeRefs(ctx, nil)

	jsonBody, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	var flat yaml.Node
	if err := yaml.Unmarshal(jsonBody, &flat); err != nil {
		return nil, err
	}
	flat.Content[0].Style = 0
	yamlBody, err := yaml.Marshal(&flat)
	if err != nil {
		return nil, err
	}
	dir, err := filepath.Rel(stage, filepath.Dir(spec))
	if err != nil {
		return nil, err
	}
	dir = filepath.ToSlash(dir)
	var files []fileChange
	for _, item := range []struct {
		path string
		body []byte
	}{
		{dir + "/openapi_bundle.json", append(jsonBody, '\n')},
		{dir + "/openapi_bundle.yml", yamlBody},
	} {
		before, err := optionalFile(root, item.path)
		if err != nil {
			return nil, err
		}
		files = append(files, fileChange{path: item.path, before: before, after: item.body})
	}
	return files, nil
}

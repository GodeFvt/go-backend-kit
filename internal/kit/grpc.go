package kit

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/semver"
)

func addGRPC(ctx context.Context, root, name string) error {
	unlock, err := lockProject(root, ".bekit.lock")
	if err != nil {
		return err
	}
	defer unlock()
	p, err := loadProject(root)
	if err != nil {
		return err
	}
	index := slices.IndexFunc(p.Features, func(f feature) bool { return f.Name == name })
	if index < 0 {
		return fmt.Errorf("unknown feature %q; create it with bekit add feature first", name)
	}
	if p.Features[index].GRPC {
		return fmt.Errorf("feature %q already has gRPC", name)
	}
	protoc, err := exec.LookPath("protoc")
	if err != nil {
		return fmt.Errorf("protoc is required; see docs/grpc.md")
	}
	goPlugin, err := exec.LookPath("protoc-gen-go")
	if err != nil {
		return fmt.Errorf("protoc-gen-go is required; see docs/grpc.md")
	}
	grpcPlugin, err := exec.LookPath("protoc-gen-go-grpc")
	if err != nil {
		return fmt.Errorf("protoc-gen-go-grpc is required; see docs/grpc.md")
	}

	p.Features[index].GRPC = true
	f := p.Features[index]
	stage, err := os.MkdirTemp("", "bekit-grpc-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	protoPath := "proto/" + f.Name + "/v1/" + f.Name + ".proto"
	data := featureData{project: p, feature: f}
	body, err := render("feature/grpc.proto.tmpl", protoPath, data)
	if err != nil {
		return err
	}
	if err := writeStage(stage, protoPath, body); err != nil {
		return err
	}
	if err := runCommand(ctx, stage, protoc, "-I", ".", "--plugin=protoc-gen-go="+goPlugin,
		"--plugin=protoc-gen-go-grpc="+grpcPlugin, "--go_out=.", "--go_opt=paths=source_relative",
		"--go-grpc_out=.", "--go-grpc_opt=paths=source_relative", protoPath); err != nil {
		return err
	}
	adapterPath := "internal/" + f.Name + "/v1/grpcadapter/server.go"
	adapter, err := render("feature/grpc.go.tmpl", adapterPath, data)
	if err != nil {
		return err
	}
	changes, err := filesIn(stage)
	if err != nil {
		return err
	}
	changes = append(changes, fileChange{path: adapterPath, after: adapter})
	changes, err = projectChanges(root, p, changes)
	if err != nil {
		return err
	}
	dependencies, err := grpcDependencies(ctx, root)
	if err != nil {
		return err
	}
	return apply(root, append(changes, dependencies...))
}

func grpcDependencies(ctx context.Context, root string) ([]fileChange, error) {
	beforeMod, err := readProjectFile(root, "go.mod")
	if err != nil {
		return nil, err
	}
	beforeSum, err := optionalFile(root, "go.sum")
	if err != nil {
		return nil, err
	}
	mod, err := modfile.Parse("go.mod", beforeMod, nil)
	if err != nil {
		return nil, err
	}

	targets := []struct{ path, version string }{
		{"google.golang.org/grpc", "v1.85.1"},
		{"google.golang.org/protobuf", "v1.36.12"},
	}
	packages := make([]string, 0, len(targets))
	for _, target := range targets {
		version := target.version
		for _, req := range mod.Require {
			if req.Mod.Path == target.path && semver.Compare(req.Mod.Version, version) > 0 {
				version = req.Mod.Version
			}
		}
		packages = append(packages, target.path+"@"+version)
		if err := mod.AddRequire(target.path, version); err != nil {
			return nil, err
		}
	}
	mod.Cleanup()
	snapshot, err := mod.Format()
	if err != nil {
		return nil, err
	}
	stage, err := os.MkdirTemp("", "bekit-mod-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stage)
	if err := writeStage(stage, "go.mod", snapshot); err != nil {
		return nil, err
	}
	if beforeSum != nil {
		if err := writeStage(stage, "go.sum", beforeSum); err != nil {
			return nil, err
		}
	}
	flag := "-modfile=" + filepath.Join(stage, "go.mod")
	if err := runGo(ctx, root, append([]string{"get", flag}, packages...)...); err != nil {
		return nil, err
	}
	if err := runGo(ctx, root, "mod", "download", flag, "all"); err != nil {
		return nil, err
	}
	afterMod, err := os.ReadFile(filepath.Join(stage, "go.mod"))
	if err != nil {
		return nil, err
	}
	afterSum, err := os.ReadFile(filepath.Join(stage, "go.sum"))
	if err != nil {
		return nil, err
	}
	if len(afterSum) == 0 {
		return nil, errors.New("gRPC dependency update did not produce go.sum")
	}
	return []fileChange{
		{path: "go.mod", before: beforeMod, after: afterMod},
		{path: "go.sum", before: beforeSum, after: afterSum},
	}, nil
}

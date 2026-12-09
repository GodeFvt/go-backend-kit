package kit

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"

	"golang.org/x/mod/module"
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
	adapterPath, template := "internal/"+f.Name+"/v1/grpcadapter/server.go", "feature/grpc.go.tmpl"
	if p.ExamLayout() {
		adapterPath, template = "service/"+f.Name+"/v1/handler/grpc_handler.go", "exam/feature/grpc.go.tmpl"
	}
	adapter, err := render(template, adapterPath, data)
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
	dependencies, err := moduleDependencies(ctx, root,
		module.Version{Path: "google.golang.org/grpc", Version: "v1.85.1"},
		module.Version{Path: "google.golang.org/protobuf", Version: "v1.36.12"},
	)
	if err != nil {
		return err
	}
	return apply(root, append(changes, dependencies...))
}

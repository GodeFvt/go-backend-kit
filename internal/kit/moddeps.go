package kit

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

func moduleDependencies(ctx context.Context, root string, targets ...module.Version) ([]fileChange, error) {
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

	packages := make([]string, 0, len(targets))
	for _, target := range targets {
		version := target.Version
		for _, req := range mod.Require {
			if req.Mod.Path == target.Path && semver.Compare(req.Mod.Version, version) > 0 {
				version = req.Mod.Version
			}
		}
		packages = append(packages, target.Path+"@"+version)
		if err := mod.AddRequire(target.Path, version); err != nil {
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

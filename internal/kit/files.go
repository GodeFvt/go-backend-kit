package kit

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type fileChange struct {
	path   string
	before []byte // nil marks a new file
	after  []byte
}

func checkPath(root, rel string) error {
	rel = filepath.FromSlash(rel)
	if !filepath.IsLocal(rel) {
		return fmt.Errorf("invalid project path %q", rel)
	}
	path := root
	for part := range strings.SplitSeq(rel, string(filepath.Separator)) {
		path = filepath.Join(path, part)
		info, err := os.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing to follow symlink at %s", path)
		}
	}
	return nil
}

func lockProject(root, name string) (func(), error) {
	path := filepath.Join(root, name)
	if err := os.Mkdir(path, 0700); err != nil {
		return nil, fmt.Errorf("acquire lock %s: %w", path, err)
	}
	return func() { _ = os.Remove(path) }, nil
}

func apply(root string, changes []fileChange) error {
	slices.SortFunc(changes, func(a, b fileChange) int {
		if a.path == manifestPath {
			if b.path == manifestPath {
				return 0
			}
			return 1
		}
		if b.path == manifestPath {
			return -1
		}
		return strings.Compare(a.path, b.path)
	})
	for i, change := range changes {
		if i > 0 && change.path == changes[i-1].path {
			return fmt.Errorf("duplicate output path %s", change.path)
		}
		if err := checkCurrent(root, change); err != nil {
			return err
		}
	}
	var committed []fileChange
	var dirs []string
	for _, change := range changes {
		path := filepath.Join(root, change.path)
		err := checkCurrent(root, change)
		if err == nil {
			err = createParents(filepath.Dir(path), &dirs)
		}
		if err == nil {
			err = writeChange(path, change)
		}
		if err != nil {
			for i := len(committed) - 1; i >= 0; i-- {
				old := committed[i]
				err = errors.Join(err, undo(root, old))
			}
			for i := len(dirs) - 1; i >= 0; i-- {
				_ = os.Remove(dirs[i])
			}
			return err
		}
		committed = append(committed, change)
	}
	return nil
}

func checkCurrent(root string, change fileChange) error {
	current, err := readProjectFile(root, change.path)
	if change.before == nil && errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("check %s: %w", change.path, err)
	}
	if change.before == nil {
		return fmt.Errorf("%s already exists", change.path)
	}
	if !bytes.Equal(current, change.before) {
		return fmt.Errorf("%s changed during generation", change.path)
	}
	return nil
}

func createParents(path string, dirs *[]string) error {
	if info, err := os.Lstat(path); err == nil {
		if !info.IsDir() {
			return fmt.Errorf("%s is not a directory", path)
		}
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := createParents(filepath.Dir(path), dirs); err != nil {
		return err
	}
	if err := os.Mkdir(path, 0755); err != nil {
		return err
	}
	*dirs = append(*dirs, path)
	return nil
}

func writeChange(path string, change fileChange) error {
	if change.before == nil {
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			return err
		}
		_, writeErr := f.Write(change.after)
		if err := errors.Join(writeErr, f.Close()); err != nil {
			return errors.Join(err, os.Remove(path))
		}
		return nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".bekit-write-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := f.Chmod(info.Mode().Perm()); err != nil {
		_ = f.Close()
		return err
	}
	_, writeErr := f.Write(change.after)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func undo(root string, change fileChange) error {
	check := fileChange{path: change.path, before: change.after}
	if err := checkCurrent(root, check); err != nil {
		return fmt.Errorf("rollback: %w", err)
	}
	path := filepath.Join(root, change.path)
	if change.before == nil {
		return os.Remove(path)
	}
	return writeChange(path, fileChange{before: change.after, after: change.before})
}

func writeStage(dir, rel string, body []byte) error {
	path := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, body, 0644)
}

func filesIn(dir string) ([]fileChange, error) {
	var changes []fileChange
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		body, err := os.ReadFile(path)
		if err == nil {
			changes = append(changes, fileChange{path: filepath.ToSlash(rel), after: body})
		}
		return err
	})
	return changes, err
}

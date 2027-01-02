package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/shenwei356/util/pathutil"
	"github.com/shenwei356/xopen"
)

func splitDir(path string) (string, error) {
	// Join cleans paths lexically. Reject any ".." that would
	// discard a symlink, even if the destination does not yet exist.
	outdir := filepath.Clean(path)
	parts := strings.Split(filepath.ToSlash(path), "/")
	for i, part := range parts {
		if part != ".." || i == 0 {
			continue
		}
		parent := filepath.Clean(strings.Join(parts[:i], "/"))
		info, err := os.Lstat(parent)
		if err != nil && !os.IsNotExist(err) {
			return "", err
		}
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("output directory traverses a symlink followed by ..: %s", path)
		}
	}
	return outdir, nil
}

// splitOutputs owns the destination and input identities for one invocation.
type splitOutputs struct {
	config              Config
	dir, prefix, suffix string
	header              []string
	inputs              map[string]os.FileInfo
	original            os.FileInfo // Explicit output directory before waiting for input.
}

func splitDirInfo(dir string) (os.FileInfo, error) {
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("refusing to use a symlink as split output directory: %s", dir)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("not a directory: %s", dir)
	}
	return info, nil
}

// Stream into fresh directories. When replacing existing results, keep both
// trees on the same filesystem until every input and output has succeeded.
func (s *splitOutputs) run(force bool, write func() error) (err error) {
	if s.config.OutFile == "-" {
		return write()
	}
	dir := s.dir
	if s.original == nil {
		if err := os.MkdirAll(filepath.Dir(dir), 0777); err != nil {
			return err
		}
		if err := os.Mkdir(dir, 0777); err != nil {
			return err
		}
		return write()
	}
	current, err := splitDirInfo(dir)
	if err != nil {
		return err
	}
	if current == nil || !os.SameFile(current, s.original) {
		return fmt.Errorf("output directory changed during split: %s", dir)
	}
	empty, err := pathutil.IsEmpty(dir)
	if err != nil {
		return err
	}
	if empty {
		return write()
	}
	if !force {
		return fmt.Errorf("-o/--out-file not empty: %s, use --force to overwrite", dir)
	}

	// Use stable parent paths even if moving the old tree breaks an alias.
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dir), ".csvtk-split-*")
	if err != nil {
		return err
	}
	// Never clean up a backup after a failed rollback.
	cleanup := true
	defer func() {
		if cleanup {
			err = errors.Join(err, os.RemoveAll(tmp))
		}
	}()
	s.dir = filepath.Join(tmp, "new")
	if err := os.Mkdir(s.dir, s.original.Mode().Perm()); err != nil {
		return err
	}
	if err := write(); err != nil {
		return err
	}
	current, err = os.Lstat(dir)
	if err != nil {
		return err
	}
	if !os.SameFile(s.original, current) {
		return fmt.Errorf("output directory changed during split: %s", dir)
	}
	old := filepath.Join(tmp, "old")
	if err := os.Rename(dir, old); err != nil {
		return err
	}
	// An intermediate symlink in the old tree can be invisible in both
	// the original and fully resolved input paths. Verify before removal.
	for path, info := range s.inputs {
		if isStdin(path) {
			continue
		}
		if now, e := os.Stat(path); e != nil || !os.SameFile(now, info) {
			err = fmt.Errorf("output directory %q contains input path component for %q", dir, path)
			break
		}
	}
	if err == nil {
		err = os.Rename(s.dir, dir)
	}
	if err != nil {
		if restoreErr := os.Rename(old, dir); restoreErr != nil {
			cleanup = false
			return fmt.Errorf("%w; cannot restore previous results from %q: %v", err, old, restoreErr)
		}
	}
	return err
}

// Check the generated subdirectory as well as the leaf on every reopen.
// A missing append target must not silently become a headerless file.
func (s *splitOutputs) open(name string, appendMode bool) (*commandCSVWriter, error) {
	if !filepath.IsLocal(name) || name == "." || name == "-" {
		return nil, fmt.Errorf("invalid split filename: %q", name)
	}
	if subdir := filepath.Dir(name); subdir != "." {
		if _, err := splitDirInfo(filepath.Join(s.dir, subdir)); err != nil {
			return nil, err
		}
	}
	path := filepath.Join(s.dir, name)
	if appendMode {
		if value, ok := pendingOutputs.Load(path); ok {
			r := value.(*replacement)
			if err := verifyOutput(r.target, r.original); err != nil {
				return nil, err
			}
			if err := verifyOutput(r.temp, r.staged); err != nil {
				return nil, err
			}
			path = r.temp
		}
	}
	flags := os.O_WRONLY
	info, err := os.Lstat(path)
	switch {
	case os.IsNotExist(err) && !appendMode:
		flags |= os.O_CREATE | os.O_EXCL
	case err != nil:
		return nil, err
	default:
		linked := info.Mode()&os.ModeSymlink != 0
		if linked {
			info, err = os.Stat(path)
			if err != nil {
				return nil, fmt.Errorf("cannot resolve linked output file %s: %w", path, err)
			}
		}
		for input, src := range s.inputs {
			if os.SameFile(src, info) {
				return nil, fmt.Errorf("input %q and output %q are the same file; use a different output file", input, path)
			}
		}
		// Preserve existing pipe and device destinations, including /dev/full.
		if info.IsDir() {
			return nil, fmt.Errorf("split output is a directory: %s", path)
		}
		if info.Mode().IsRegular() {
			hardlinks, err := splitHasHardlinks(path, info)
			if err != nil {
				return nil, err
			}
			if linked || hardlinks {
				return nil, fmt.Errorf("refusing to write linked output file: %s", path)
			}
			// Batches of an existing group must all append to the same private file.
			if !appendMode {
				path, err = stageOutput(path)
				if err != nil {
					return nil, err
				}
			}
		}
	}
	if appendMode {
		flags |= os.O_APPEND
	} else {
		flags |= os.O_TRUNC
	}
	fh, err := xopen.WopenFile(path, flags, 0666)
	if err != nil {
		return nil, err
	}
	w := &commandCSVWriter{config: s.config, out: fh}
	if !appendMode && s.header != nil && !s.config.NoOutHeader {
		if err := w.Write(s.header); err != nil {
			return nil, errors.Join(err, w.finish())
		}
	}
	return w, nil
}

func (s *splitOutputs) batch(name string, rows [][]string, appendMode bool) (err error) {
	w, err := s.open(name, appendMode)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, w.finish()) }()
	for _, row := range rows {
		if err := w.Write(row); err != nil {
			return err
		}
	}
	return nil
}

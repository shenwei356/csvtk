package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/shenwei356/xopen"
)

// A replacement stays private until all command writers have closed.
type replacement struct {
	target, temp     string
	original, staged os.FileInfo
}

// split can open groups concurrently. checkError can also exit from a reader
// goroutine, bypassing deferred cleanup in the command.
var pendingOutputs sync.Map // requested path -> *replacement

func stageOutput(path string) (string, error) {
	if isStdin(path) {
		return path, nil
	}
	info, err := os.Stat(path)
	if os.IsNotExist(err) || (err == nil && !info.Mode().IsRegular()) {
		return path, nil // Keep new files, pipes and devices streaming.
	}
	if err != nil {
		return "", err
	}
	// Follow the original link, but infer the output format from the user's name.
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	// Directory write access alone must not bypass file permissions.
	probe, err := os.OpenFile(target, os.O_WRONLY, 0)
	if err != nil {
		return "", err
	}
	if err = probe.Close(); err != nil {
		return "", err
	}
	ext := filepath.Ext(path)
	if len(ext) > 32 || strings.Contains(ext, "*") {
		ext = "" // No supported format uses such an extension.
	}
	file, err := os.CreateTemp(filepath.Dir(target), ".csvtk-*"+ext)
	if err != nil {
		return "", err
	}
	tmp := file.Name()
	staged, err := file.Stat()
	if err = errors.Join(err, file.Close()); err != nil {
		return "", errors.Join(err, os.Remove(tmp))
	}
	r := &replacement{target, tmp, info, staged}
	if _, loaded := pendingOutputs.LoadOrStore(path, r); loaded {
		return "", errors.Join(fmt.Errorf("output already open: %s", path), os.Remove(tmp))
	}
	return tmp, nil
}

// Recheck both identities on split batch reopens and before publication.
func verifyOutput(path string, expected os.FileInfo) error {
	now, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !os.SameFile(now, expected) {
		return fmt.Errorf("output changed during processing: %s", path)
	}
	return nil
}

func finishOutput(path string, publish bool) error {
	value, ok := pendingOutputs.LoadAndDelete(path)
	if !ok {
		return nil
	}
	r := value.(*replacement)
	// Never delete an unrelated file that took the temporary name.
	if err := verifyOutput(r.temp, r.staged); err != nil {
		return err
	}
	if !publish {
		return os.Remove(r.temp)
	}
	err := verifyOutput(r.target, r.original)
	if err == nil {
		err = os.Chmod(r.temp, r.original.Mode().Perm())
	}
	if err == nil {
		err = os.Rename(r.temp, r.target)
	}
	if err != nil {
		return errors.Join(err, os.Remove(r.temp))
	}
	return nil
}

// Cobra's post-run hook runs after Run returns, including deferred closes.
func finishOutputs(publish bool) error {
	var err error
	pendingOutputs.Range(func(key, _ any) bool {
		err = errors.Join(err, finishOutput(key.(string), publish && err == nil))
		return true
	})
	return err
}

func openOutput(path string) (*xopen.Writer, error) {
	name, err := stageOutput(path)
	if err != nil {
		return nil, err
	}
	w, err := xopen.Wopen(name)
	if err != nil {
		return nil, errors.Join(err, finishOutput(path, false))
	}
	return w, nil
}

func outputPath(path string) string {
	name, err := stageOutput(path)
	checkError(err)
	return name
}

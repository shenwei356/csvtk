package cmd

import (
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestGenAutocompletePreservesOutputOnWriteFailure(t *testing.T) {
	for _, shell := range []string{"bash", "zsh", "fish", "powershell"} {
		t.Run(shell, func(t *testing.T) {
			path := writeAccuracyInput(t, "completion", "previous\n")
			cmd := exec.Command(os.Args[0], "-test.run=^TestGenAutocompleteFileSizeLimitHelper$", "--", "genautocomplete", "--shell", shell, "--file", path)
			cmd.Env = append(os.Environ(), "CSVTK_COMPLETION_FILE_LIMIT_HELPER=1")
			out, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(out), "file too large") {
				t.Fatalf("expected a write failure, got %v: %s", err, out)
			}
			if b, err := os.ReadFile(path); err != nil || string(b) != "previous\n" {
				t.Errorf("previous completion changed: %q, %v", b, err)
			}
			if entries, err := os.ReadDir(filepath.Dir(path)); err != nil || len(entries) != 1 {
				t.Errorf("unexpected output files: %v, %v", entries, err)
			}
		})
	}
}

func TestGenAutocompleteFileSizeLimitHelper(t *testing.T) {
	if os.Getenv("CSVTK_COMPLETION_FILE_LIMIT_HELPER") != "1" {
		return
	}
	signal.Ignore(syscall.SIGXFSZ)
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &syscall.Rlimit{Cur: 128, Max: 128}); err != nil {
		t.Fatal(err)
	}
	for i, arg := range os.Args {
		if arg == "--" {
			RootCmd.SetArgs(os.Args[i+1:])
			Execute()
			return
		}
	}
	t.Fatal("missing command arguments")
}

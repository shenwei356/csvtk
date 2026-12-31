package main

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestTimeZonesWithoutGo(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "csvtk.exe")
	goTool := filepath.Join(runtime.GOROOT(), "bin", "go.exe")
	if out, err := exec.Command(goTool, "build", "-buildvcs=false", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build csvtk.exe: %v\n%s", err, out)
	}

	for _, tc := range []struct {
		args []string
		want string
	}{
		{
			args: []string{"fmtdate", "-z", "Asia/Shanghai", "-"},
			want: "d\n2021-01-01 08:00:00\n",
		},
		{
			args: []string{"mutate3", "-n", "h", "-e",
				`date("2021-01-01T00:00:00Z").In(timezone("Asia/Shanghai")).Hour()`, "-"},
			want: "d,h\n1609459200,8\n",
		},
	} {
		t.Run(tc.args[0], func(t *testing.T) {
			cmd := exec.Command(binary, tc.args...)
			// Hide the Go toolchain's zoneinfo.zip from the built binary.
			cmd.Env = append(cmd.Environ(), "GOROOT="+filepath.Join(dir, "missing"), "ZONEINFO=")
			cmd.Stdin = strings.NewReader("d\n1609459200\n")
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("csvtk %v: %v\n%s", tc.args, err, out)
			}
			if string(out) != tc.want {
				t.Errorf("got %q, want %q", out, tc.want)
			}
		})
	}
}

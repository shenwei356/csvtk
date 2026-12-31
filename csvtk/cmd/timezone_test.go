package cmd

import (
	"path/filepath"
	"testing"
)

// TestTimeZonesWithoutGo hides the time zone database of the Go installation,
// the only one that Go finds on Windows. Users of the binaries do not have it.
func TestTimeZonesWithoutGo(t *testing.T) {
	t.Setenv("GOROOT", filepath.Join(t.TempDir(), "missing"))
	t.Setenv("ZONEINFO", "")
	input := writeAccuracyInput(t, "dates.csv", "d\n1609459200\n")

	out, _ := runAccuracyCLI(t, "fmtdate", "-z", "Asia/Shanghai", input)
	if want := "d\n2021-01-01 08:00:00\n"; out != want {
		t.Errorf("fmtdate: got %q, want %q", out, want)
	}

	out, _ = runAccuracyCLI(t, "mutate3", "-n", "h", "-e",
		`date("2021-01-01T00:00:00Z").In(timezone("Asia/Shanghai")).Hour()`, input)
	if want := "d,h\n1609459200,8\n"; out != want {
		t.Errorf("mutate3: got %q, want %q", out, want)
	}
}

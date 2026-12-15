package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/expr-lang/expr/vm"
)

func TestMutate3(t *testing.T) {
	cases := []struct {
		expect   string
		noHeader bool
		opts     mutate3Opts
		tabs     bool
	}{
		// Strings
		{
			opts: mutate3Opts{
				ExprStr: ` $first_name + " " + $last_name `,
				Files:   []string{"../../testdata/names.csv"},
				Name:    "full_name",
			},
			expect: `id,first_name,last_name,username,full_name
11,Rob,Pike,rob,Rob Pike
2,Ken,Thompson,ken,Ken Thompson
4,Robert,Griesemer,gri,Robert Griesemer
1,Robert,Thompson,abc,Robert Thompson
NA,Robert,Abel,123,Robert Abel
`,
		},

		// Constants
		{
			tabs:     true,
			noHeader: true,
			opts: mutate3Opts{
				ExprStr: ` "abc" `,
				Files:   []string{"../../testdata/digitals.tsv"},
			},
			expect: `4	5	6	abc
1	2	3	abc
7	8	0	abc
8	1,000	4	abc
`,
		},

		// Math
		{
			tabs:     true,
			noHeader: true,
			opts: mutate3Opts{
				ExprStr:      ` $1 + $3 `,
				Files:        []string{"../../testdata/digitals.tsv"},
				DecimalWidth: 0,
			},
			expect: `4	5	6	10
1	2	3	4
7	8	0	7
8	1,000	4	12
`,
		},

		// Bool
		{
			tabs:     true,
			noHeader: true,
			opts: mutate3Opts{
				ExprStr: ` $1 > 5 `,
				Files:   []string{"../../testdata/digitals.tsv"},
			},
			expect: `4	5	6	false
1	2	3	false
7	8	0	true
8	1,000	4	true
`,
		},

		// Ternary
		{
			tabs:     true,
			noHeader: true,
			opts: mutate3Opts{
				ExprStr: `$1 > 5 ? "big" : "small"`,
				Files:   []string{"../../testdata/digitals.tsv"},
			},
			expect: `4	5	6	small
1	2	3	small
7	8	0	big
8	1,000	4	big
`,
		},

		// Null coalescence
		{
			opts: mutate3Opts{
				ExprStr: `$one ?? $two`,
				Files:   []string{"../../testdata/null_coalescence.csv"},
				Name:    "three",
			},
			expect: `one,two,three
a1,a2,a1
,b2,b2
a2,,a2
`,
		},

		// Position: --at 1
		{
			opts: mutate3Opts{
				ExprStr:      `$a+$c`,
				Files:        []string{"../../testdata/positions.csv"},
				Name:         "x",
				DecimalWidth: 0,
				At:           1,
			},
			expect: `x,a,b,c
4,1,2,3
`,
		},

		// Position: --at 3
		{
			opts: mutate3Opts{
				ExprStr:      `$a+$c`,
				Files:        []string{"../../testdata/positions.csv"},
				Name:         "x",
				DecimalWidth: 0,
				At:           3,
			},
			expect: `a,b,x,c
1,2,4,3
`,
		},

		// Position: --after a
		{
			opts: mutate3Opts{
				ExprStr:      `$a+$c`,
				Files:        []string{"../../testdata/positions.csv"},
				Name:         "x",
				DecimalWidth: 0,
				After:        "a",
			},
			expect: `a,x,b,c
1,4,2,3
`,
		},

		// Position: --before c
		{
			opts: mutate3Opts{
				ExprStr:      `$a+$c`,
				Files:        []string{"../../testdata/positions.csv"},
				Name:         "x",
				DecimalWidth: 0,
				Before:       "c",
			},
			expect: `a,b,x,c
1,2,4,3
`,
		},

		// Date math
		{
			opts: mutate3Opts{
				ExprStr: `(date(${Out}) - date($In)).Hours() | int()`,
				Files:   []string{"../../testdata/datesub.csv"},
				Name:    "Hours",
			},
			expect: `ID,Name,In,Out,Hours
1,Tom,2023-08-25 11:24:00,2023-08-27 08:33:02,45
2,Sally,2023-08-25 11:28:00,2023-08-26 14:17:35,26
3,Alf,2023-08-26 11:29:00,2023-08-29 20:43:00,81
`,
		},

		// len
		{
			opts: mutate3Opts{
				ExprStr: `len($SD)`,
				Files:   []string{"../../testdata/mutate3len.csv"},
				Name:    "Len",
			},
			expect: `SD,Len
沈伟,2
`,
		},

		// ulen
		{
			opts: mutate3Opts{
				ExprStr: `ulen($SD)`,
				Files:   []string{"../../testdata/mutate3len.csv"},
				Name:    "Len",
			},
			expect: `SD,Len
沈伟,4
`,
		},
	}

	for _, c := range cases {
		f, err := os.CreateTemp("", "outfile")
		if err != nil {
			t.Fatalf("failed to open temp file: %s\n", err)
		}
		defer os.Remove(f.Name())

		config := Config{
			CommentChar:  '#',
			Delimiter:    ',',
			NoHeaderRow:  c.noHeader,
			NumCPUs:      runtime.NumCPU(),
			OutDelimiter: ',',
			OutFile:      f.Name(),
			Tabs:         c.tabs,
		}

		doMutate3(config, c.opts)

		output, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatalf("failed to read temp file %q: %s\n", f.Name(), err)
		}

		if string(output) != c.expect {
			t.Errorf("test failed:\noptions:\n\t%#v\nwant:\n\t%q\ngot:\n\t%q\n", c.opts, c.expect, output)
		}
	}
}

func TestMutate3ProgramCache(t *testing.T) {
	t.Run("small_key_hit_and_clear_on_cap", func(t *testing.T) {
		const nCols = 11
		params := make(map[string]interface{}, nCols)
		for i := 0; i < nCols; i++ {
			params[fmt.Sprintf("${c%02d}", i)] = float64(i)
		}
		cache := newMutate3ProgramCache(params)
		if cache.small == nil || cache.large != nil {
			t.Fatalf("expected small map for %d keys", nCols)
		}

		// Insert mutate3ProgramCacheCap + 5 distinct signatures.
		progs := make([]*vm.Program, mutate3ProgramCacheCap+5)
		kindsList := make([]map[string]byte, len(progs))
		for i := range progs {
			progs[i] = &vm.Program{}
			kinds := make(map[string]byte, nCols)
			for bit := 0; bit < nCols; bit++ {
				if (i>>bit)&1 == 1 {
					kinds[fmt.Sprintf("${c%02d}", bit)] = 2
				} else {
					kinds[fmt.Sprintf("${c%02d}", bit)] = 3
				}
			}
			kindsList[i] = kinds
			cache.put(kinds, progs[i])
		}

		if len(cache.small) != 5 {
			t.Fatalf("expected cache size 5 after clear-on-cap, got %d", len(cache.small))
		}
		if _, ok := cache.get(kindsList[0]); ok {
			t.Fatalf("entry 0: expected eviction after clear-on-cap")
		}
		for i := mutate3ProgramCacheCap; i < len(progs); i++ {
			got, ok := cache.get(kindsList[i])
			if !ok || got != progs[i] {
				t.Fatalf("entry %d: expected cache hit after clear-on-cap", i)
			}
		}
	})

	t.Run("large_key_hit_and_clear_on_cap", func(t *testing.T) {
		const nCols = 35
		params := make(map[string]interface{}, nCols)
		for i := 0; i < nCols; i++ {
			params[fmt.Sprintf("${c%02d}", i)] = float64(i)
		}
		cache := newMutate3ProgramCache(params)
		if cache.large == nil || cache.small != nil {
			t.Fatalf("expected large map for %d keys", nCols)
		}

		progs := make([]*vm.Program, mutate3ProgramCacheCap+3)
		kindsList := make([]map[string]byte, len(progs))
		for i := range progs {
			progs[i] = &vm.Program{}
			kinds := make(map[string]byte, nCols)
			for col := 0; col < nCols; col++ {
				if col < 11 && (i>>col)&1 == 1 {
					kinds[fmt.Sprintf("${c%02d}", col)] = 1
				} else {
					kinds[fmt.Sprintf("${c%02d}", col)] = 2
				}
			}
			kindsList[i] = kinds
			cache.put(kinds, progs[i])
		}

		if len(cache.large) != 3 {
			t.Fatalf("expected cache size 3 after clear-on-cap, got %d", len(cache.large))
		}
		if _, ok := cache.get(kindsList[0]); ok {
			t.Fatalf("entry 0: expected eviction after clear-on-cap")
		}
		for i := mutate3ProgramCacheCap; i < len(progs); i++ {
			got, ok := cache.get(kindsList[i])
			if !ok || got != progs[i] {
				t.Fatalf("entry %d: expected cache hit after clear-on-cap", i)
			}
		}
	})

	t.Run("boundary_32_vs_33_keys", func(t *testing.T) {
		for _, tc := range []struct {
			nCols     int
			wantSmall bool
		}{
			{32, true},
			{33, false},
		} {
			params := make(map[string]interface{}, tc.nCols)
			kindsA := make(map[string]byte, tc.nCols)
			kindsB := make(map[string]byte, tc.nCols)
			for i := 0; i < tc.nCols; i++ {
				k := fmt.Sprintf("${c%02d}", i)
				params[k] = float64(i)
				kindsA[k] = 2
				kindsB[k] = 2
			}
			// Differ only in the first sorted key (highest bits in uint64).
			kindsB["${c00}"] = 3

			cache := newMutate3ProgramCache(params)
			if (cache.small != nil) != tc.wantSmall || (cache.large != nil) == tc.wantSmall {
				t.Fatalf("nCols=%d: unexpected storage small=%v large=%v", tc.nCols, cache.small != nil, cache.large != nil)
			}
			pA, pB := &vm.Program{}, &vm.Program{}
			cache.put(kindsA, pA)
			cache.put(kindsB, pB)
			gotA, okA := cache.get(kindsA)
			gotB, okB := cache.get(kindsB)
			if !okA || !okB || gotA != pA || gotB != pB || gotA == gotB {
				t.Fatalf("nCols=%d: expected distinct cached programs for first-key difference", tc.nCols)
			}
		}
	})

	t.Run("getOrCompile_wiring_and_literal_bypass", func(t *testing.T) {
		params := map[string]interface{}{"${a}": nil, "${b}": 1.0}
		cache := newMutate3ProgramCache(params)
		sigA := map[string]byte{"${a}": 1, "${b}": 2}
		sigB := map[string]byte{"${a}": 2, "${b}": 2}

		compiles := 0
		compile := func() (*vm.Program, error) {
			compiles++
			return &vm.Program{}, nil
		}

		// A, B, A, B should compile only twice.
		var progA *vm.Program
		for i, sig := range []map[string]byte{sigA, sigB, sigA, sigB} {
			p, err := cache.getOrCompile(sig, false, compile)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if i == 0 {
				progA = p
			}
		}
		if compiles != 2 {
			t.Fatalf("expected 2 compiles for A/B/A/B, got %d", compiles)
		}

		// Literal rows must always compile and never overwrite cached programs.
		if _, err := cache.getOrCompile(sigA, true, compile); err != nil {
			t.Fatalf("unexpected error on literal row: %v", err)
		}
		if compiles != 3 {
			t.Fatalf("expected literal row to bypass cache, got %d compiles", compiles)
		}
		gotA, err := cache.getOrCompile(sigA, false, compile)
		if err != nil {
			t.Fatalf("unexpected error after literal row: %v", err)
		}
		if gotA != progA || compiles != 3 {
			t.Fatalf("expected cached program for sigA to survive literal row (compiles=%d)", compiles)
		}
	})

	t.Run("nil_string_key_separation_end_to_end", func(t *testing.T) {
		dir := t.TempDir()
		inPath := filepath.Join(dir, "in.csv")
		outPath := filepath.Join(dir, "out.csv")
		if err := os.WriteFile(inPath, []byte("x,y\na,b\n,b\na,1\nc,d\n"), 0o600); err != nil {
			t.Fatalf("write input: %v", err)
		}
		doMutate3(Config{
			CommentChar:  '#',
			Delimiter:    ',',
			NumCPUs:      runtime.NumCPU(),
			OutDelimiter: ',',
			OutFile:      outPath,
		}, mutate3Opts{
			ExprStr: `$x == "a" ? "yes" : ($y ?? "no")`,
			Files:   []string{inPath},
			Name:    "res",
		})
		got, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("read output: %v", err)
		}
		want := "x,y,res\na,b,yes\n,b,b\na,1,yes\nc,d,d\n"
		if string(got) != want {
			t.Fatalf("got %q, want %q", string(got), want)
		}
	})
}

const benchMutate3Rows = 2000

func writeBenchCSV(b *testing.B, dir, name, content string) string {
	b.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		b.Fatalf("failed to write benchmark fixture %s: %v", path, err)
	}
	return path
}

func runMutate3Bench(b *testing.B, inputFile string, noHeader bool, opts mutate3Opts) {
	b.Helper()
	outFile := filepath.Join(b.TempDir(), "out.csv")
	opts.Files = []string{inputFile}
	config := Config{
		CommentChar:  '#',
		Delimiter:    ',',
		NoHeaderRow:  noHeader,
		NumCPUs:      runtime.NumCPU(),
		OutDelimiter: ',',
		OutFile:      outFile,
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		doMutate3(config, opts)
	}
}

func generateNumericCSV(rows int) string {
	var sb strings.Builder
	sb.WriteString("a,b,c,d,e,f,g,h,i,j\n")
	for r := 0; r < rows; r++ {
		fmt.Fprintf(&sb, "%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n",
			r+1, r*2+1, r%17, r%31, r+10, r+20, r+30, r+40, r+50, r+60)
	}
	return sb.String()
}

func BenchmarkMutate3NumericByName(b *testing.B) {
	inFile := writeBenchCSV(b, b.TempDir(), "numeric_name.csv", generateNumericCSV(benchMutate3Rows))
	runMutate3Bench(b, inFile, false, mutate3Opts{
		ExprStr:      `$a + $b * 2`,
		Name:         "res",
		DecimalWidth: 2,
	})
}

func BenchmarkMutate3NumericByIndex(b *testing.B) {
	inFile := writeBenchCSV(b, b.TempDir(), "numeric_index.csv", generateNumericCSV(benchMutate3Rows))
	runMutate3Bench(b, inFile, false, mutate3Opts{
		ExprStr:      `$1 + $2`,
		Name:         "res",
		DecimalWidth: 2,
	})
}

func BenchmarkMutate3DuplicateRefs(b *testing.B) {
	inFile := writeBenchCSV(b, b.TempDir(), "duplicate_refs.csv", generateNumericCSV(benchMutate3Rows))
	runMutate3Bench(b, inFile, false, mutate3Opts{
		ExprStr:      `$1 + $1 * $1`,
		Name:         "res",
		DecimalWidth: 2,
	})
}

func BenchmarkMutate3NullCoalescence(b *testing.B) {
	var sb strings.Builder
	sb.WriteString("a,b,c,d\n")
	for r := 0; r < benchMutate3Rows; r++ {
		if r%2 == 0 {
			fmt.Fprintf(&sb, ",%d,x%d,y%d\n", r+1, r, r)
		} else {
			fmt.Fprintf(&sb, "%d,,x%d,y%d\n", r+1, r, r)
		}
	}
	inFile := writeBenchCSV(b, b.TempDir(), "null_coalescence.csv", sb.String())
	runMutate3Bench(b, inFile, false, mutate3Opts{
		ExprStr:      `$a ?? $b`,
		Name:         "res",
		DecimalWidth: 2,
	})
}

func BenchmarkMutate3ConstantWideCSV(b *testing.B) {
	var sb strings.Builder
	sb.WriteString("c1,c2,c3,c4,c5,c6,c7,c8,c9,c10,c11,c12,c13,c14,c15,c16,c17,c18,c19,c20\n")
	for r := 0; r < benchMutate3Rows; r++ {
		var mixed string
		switch r % 3 {
		case 0:
			mixed = fmt.Sprintf("%d", r)
		case 1:
			mixed = fmt.Sprintf("str_%d", r)
		default:
			mixed = ""
		}
		fmt.Fprintf(&sb, "%s,%d,v%d,%d,%d,s%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n",
			mixed, r, r, r+1, r+2, r, r+3, r+4, r+5, r+6, r+7, r+8, r+9, r+10, r+11, r+12, r+13, r+14, r+15, r+16)
	}
	inFile := writeBenchCSV(b, b.TempDir(), "wide_const.csv", sb.String())
	runMutate3Bench(b, inFile, false, mutate3Opts{
		ExprStr: `"const"`,
		Name:    "tag",
	})
}

func BenchmarkMutate3StringConcat(b *testing.B) {
	var sb strings.Builder
	sb.WriteString("id,first,last,dept\n")
	for r := 0; r < benchMutate3Rows; r++ {
		fmt.Fprintf(&sb, "%d,First%d,Last%d,Dept%d\n", r+1, r, r, r%10)
	}
	inFile := writeBenchCSV(b, b.TempDir(), "strings.csv", sb.String())
	runMutate3Bench(b, inFile, false, mutate3Opts{
		ExprStr: `$first + " " + $last`,
		Name:    "full_name",
	})
}

func BenchmarkMutate3PositionalInsertion(b *testing.B) {
	inFile := writeBenchCSV(b, b.TempDir(), "positional.csv", generateNumericCSV(benchMutate3Rows))

	b.Run("At", func(b *testing.B) {
		runMutate3Bench(b, inFile, false, mutate3Opts{
			ExprStr:      `$a + $b * 2`,
			Name:         "res",
			DecimalWidth: 2,
			At:           1,
		})
	})

	b.Run("After", func(b *testing.B) {
		runMutate3Bench(b, inFile, false, mutate3Opts{
			ExprStr:      `$a + $b * 2`,
			Name:         "res",
			DecimalWidth: 2,
			After:        "a",
		})
	})

	b.Run("Before", func(b *testing.B) {
		runMutate3Bench(b, inFile, false, mutate3Opts{
			ExprStr:      `$a + $b * 2`,
			Name:         "res",
			DecimalWidth: 2,
			Before:       "b",
		})
	})
}

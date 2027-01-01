# Download

`csvtk` is implemented in the [Go](https://golang.org/) programming language.
Executable binary files **for most popular operating systems** are freely available
on the [release](https://github.com/shenwei356/csvtk/releases) page.

## Current Version

- [csvtk v0.40.0](https://github.com/shenwei356/csvtk/releases/tag/v0.40.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.40.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.40.0)
    - `csvtk`:
        - **add `-Y/--keep-blank-lines`** to read blank lines as empty records after detecting a single input column. [#238](https://github.com/shenwei356/csvtk/issues/238)
        - **write empty single-column CSV/TSV records as `""`** so readers keep them. Contributed by @rawsun007. [#238](https://github.com/shenwei356/csvtk/issues/238), [#386](https://github.com/shenwei356/csvtk/pull/386)
        - **only `*` is a wildcard with `-F/--fuzzy-fields`**. It also matches line breaks. Replace patterns like `-f "sample[12]"` with `-f sample1,sample2`. Contributed by @baimocn. [#395](https://github.com/shenwei356/csvtk/pull/395)
        - accept single Unicode characters for delimiters (`-d`, `-D`) and comment markers (`-C`). Contributed by @monlex13. [#396](https://github.com/shenwei356/csvtk/pull/396)
        - reject invalid delimiters and comment markers, including malformed UTF-8, before opening output files.
        - quote records starting with the comment marker so csvtk reads them back as data.
        - give `-T/--out-tabs` precedence over `-D/--out-delimiter`.
        - warn consistently when column names override `-H/--no-header-row`.
        - preserve existing output files when column selection fails before the first record is written.
        - reject directory inputs before opening output files.
        - report out-of-range starts in open column ranges and selections that match no columns.
        - read compressed input file lists with `-X`, including lists supplied via stdin.
        - avoid allocating columns beyond the input width for large ranges, including blank padding with `cut -b`.
        - list the commands that support `-Z/--show-row-number` in the global help.
        - protect inputs when creating missing output directories would make a path such as `new/../input.csv` point back to the input.
    - `csvtk add-header/concat/matrix2long`:
        - preserve existing output when the initial header or matrix validation fails.
    - `csvtk cat`:
        - keep existing output intact when stdin requires a missing `-s/--total`.
    - `csvtk cat/csv2xlsx/splitxlsx`:
        - create missing parent directories for output files.
    - `csvtk dim`:
        - report zero dimensions for empty and comment-only inputs without crashing with `--cols`.
        - match the header to the data with `--tabular -n` and reject using `--cols` and `--rows` together.
    - `csvtk split`:
        - protect regular files redirected to stdin from deletion by `--force`.
        - preserve existing results with `--force` when grouping columns are invalid or match no columns.
        - reject output paths where following a symlink and then `..` could write files outside the checked directory.
        - reject directory components and overly long output prefixes before clearing existing results.
        - preserve existing results when the input contains no CSV records, including comment-only files.
        - preserve existing results with `--force` if the first data record is malformed.
    - `csvtk comb/fix-quotes/space2tab/split`:
        - skip empty input files.
    - `csvtk comb/fix`:
        - avoid copying unused columns on every row, especially when the first row is much wider than the rest.
    - `csvtk pretty`:
        - **preserve line breaks in headers and cells**. Use `--flatten` to replace them with spaces.
        - apply column width limits to headers and accept Unicode wrap delimiters (`-x`).
        - report unknown columns in alignment options.
    - `csvtk pretty/csv2html/csv2md`:
        - preserve previous output when table formatting options fail validation.
    - `csvtk cut`:
        - fix crashes and incorrect headers with `-b` when a missing column follows a duplicate name.
        - honor `-U` when column names override `-H`.
    - `csvtk concat`:
        - fix missing values with `-i` when duplicate column names differ in case across files.
    - `csvtk concat/watch`:
        - report rows skipped with `-I` or `-E` even for a single input file.
    - `csvtk join`:
        - reject nonempty tables with no matching key columns instead of silently skipping them.
        - disambiguate columns that share a key column name when using `-P` with `-p` or `-s`.
        - append new outer-join keys in order of first appearance and preserve their spelling with `-i`. Contributed by @Claniel. [#379](https://github.com/shenwei356/csvtk/pull/379)
        - generate column names such as `c2` for headerless files joined to a table with headers using `-H`.
        - keep column names from later tables with `-p` or `-s` when the first table has no header, including columns from header-only tables.
        - use less memory when collecting keys for an outer join.
    - `csvtk inter`:
        - **return matches in the order they first appear in the first file** and use less memory for large inputs. Contributed by @baimocn. [#388](https://github.com/shenwei356/csvtk/pull/388)
        - avoid retaining unselected columns from the first file.
    - `csvtk fold/freq`:
        - **keep groups in order of first appearance by default**. Contributed by @dchaudhari7177. [#391](https://github.com/shenwei356/csvtk/pull/391)
    - `csvtk freq`:
        - keep the first spelling of each key with `-i`. Contributed by @baimocn. [#400](https://github.com/shenwei356/csvtk/pull/400)
        - count distinct keys faster and with less memory.
    - `csvtk sort`:
        - preserve input order for ties, including in reverse sorts. Contributed by @buihdk. [#402](https://github.com/shenwei356/csvtk/pull/402)
        - support colons in `-L/--levels` paths, including Windows drive letters. Contributed by @wangsingjiesoul. [#387](https://github.com/shenwei356/csvtk/pull/387)
        - combine exclusions by name or index and sort by the remaining columns in input order. Multiple exclusions require one sort type and cannot use custom levels.
        - distinguish large integers that round to the same finite floating-point value during numeric sorting.
        - order ascending numeric keys as `-Inf`, finite numbers, `+Inf`, then NaN and other text.
    - `csvtk grep`:
        - match overlapping regexes in `-p` order, then `-P` file order, for reproducible `--delete-matched` results.
        - remove the unused `--verbose` flag.
    - `csvtk rename`:
        - reject headerless input requested through `CSVTK_H`, just as with `-H`.
    - `csvtk comma/fmtdate/rename2/replace/round`:
        - process each column once when selectors overlap.
    - `csvtk replace/rename2`:
        - use the last matching entry when `-i` merges keys differing only in case.
        - limit `--nr-width` to 1–1024 to prevent excessive padding and formatting errors.
    - `csvtk replace`:
        - honor `--incr-num` and detect overflow for `{nr}` and `{NR}`. Contributed by @GGGODLIN. [#392](https://github.com/shenwei356/csvtk/pull/392)
        - report overflow for `{gnr}`, `{enr}` and `{rnr}`.
        - reject group selectors that match no columns to prevent accidental numbering across the entire table.
    - `csvtk rename2`:
        - report column number overflow for `{nr}`.
    - `csvtk comb`:
        - **restore combinations of all sizes with `-n 0`**. Versions since v0.28.0 returned only the full set. Contributed by @ardazeybek-dev. [#383](https://github.com/shenwei356/csvtk/pull/383)
        - report overflow when counting fixed-size combinations instead of returning incomplete results.
        - preserve existing output when the first combination count overflows.
    - `csvtk comb/long2matrix`:
        - sort long digit sequences by numeric value and break natural sort ties by spelling, placing `S01` before `S1`.
    - `csvtk watch`:
        - honor custom output delimiters with `--pass -t -D` and flush forwarded rows at each report.
        - save images at every reporting interval with `--dump`, including the final complete interval.
        - detect conflicting new image and table paths through symlinks and report image write errors without crashing.
        - count decimal values correctly when histogram bins change. Memory use grows with the number of distinct values since the last reset.
        - show full-precision boundaries with `--dump` for bins narrower than 0.0001.
    - `csvtk plot/watch`:
        - create missing image directories and reject unsupported image formats before truncating output.
    - `csvtk plot bar/box/line`:
        - report a clear error when no usable data remain after filtering.
    - `csvtk plot line`:
        - process nominal X values faster and omit category labels from rows skipped by `--skip-na`.
    - `csvtk fix-quotes/space2tab`:
        - grow line buffers on demand and exclude line endings from the `-b/--buffer-size` limit. Contributed by @moorereason. [#373](https://github.com/shenwei356/csvtk/pull/373)
        - recognize multibyte comment markers and reject invalid ones. [#396](https://github.com/shenwei356/csvtk/pull/396)
    - `csvtk fix-quotes`:
        - reject invalid delimiters and preserve multibyte delimiters and field counts when repairing quotes. [#396](https://github.com/shenwei356/csvtk/pull/396)
    - `csvtk corr/filter/filter2/long2matrix/matrix2long/mutate2/mutate3/plot/sort/summary/watch`:
        - accept digit separators (`1_11`), binary, octal and hex integers with case-insensitive prefixes, and hex floats (`0x1p4`). Thousands separators require groups of three digits.
    - `csvtk filter/filter2/mutate2/mutate3/summary`:
        - **restore support for thousands separators** in numbers such as `-1,234.5`. Contributed by @Jetttyy777. [#378](https://github.com/shenwei356/csvtk/pull/378)
    - `csvtk filter2/mutate2/mutate3`:
        - keep numbers such as `1,000` as text with `-s/--numeric-as-string`. [#378](https://github.com/shenwei356/csvtk/pull/378)
        - handle column names such as `${,}` and `${a__sep__b}` without crashing or splitting the name.
    - `csvtk filter2/mutate2`:
        - **keep arithmetic and comparisons numeric alongside `len()` and `ulen()`**. Measure original text, including dates, and handle spaces and negative operands without reparsing the expression for each row. Contributed by @JRusak. [#389](https://github.com/shenwei356/csvtk/pull/389)
    - `csvtk filter2`:
        - **count Unicode characters instead of bytes with `len()`**. Contributed by @youdie006. [#377](https://github.com/shenwei356/csvtk/pull/377)
    - `csvtk mutate/mutate2/mutate3`:
        - require `-n/--name` when column names override `-H` and the output includes a header.
    - `csvtk mutate2`:
        - preserve existing output files when the required expression is missing.
        - print numbers in arrays such as `[1 2]` without `%!s(...)` errors.
    - `csvtk mutate2/mutate3/round/summary`:
        - limit `--decimal-width` to 0–1074 to prevent excessive memory use and formatting errors.
    - `csvtk mutate2/mutate3`:
        - write an empty cell instead of `%!s(<nil>)` when an expression returns no value. Contributed by @Jetttyy777. [#380](https://github.com/shenwei356/csvtk/pull/380)
        - allow `--after` and `--before` to reference columns unused by the expression. For duplicate names, `--after` uses the last match and `--before` the first. Contributed by @Jetttyy777. [#385](https://github.com/shenwei356/csvtk/pull/385)
    - `csvtk mutate3`:
        - evaluate rows with recurring column types faster and with fewer allocations. Contributed by @moorereason. [#376](https://github.com/shenwei356/csvtk/pull/376)
        - speed up expressions without column references and ignore out-of-range input numbers for these expressions. Contributed by @moorereason. [#393](https://github.com/shenwei356/csvtk/pull/393)
        - update Expr to v1.18.2. Deep nesting is limited, and large string operations such as `repeat()`, `+` and `join()` may now report `memory budget exceeded`. Contributed by @moorereason. [#394](https://github.com/shenwei356/csvtk/pull/394)
        - speed up result formatting and print numeric values in arrays and maps without `%!s(...)` errors. Contributed by @moorereason. [#406](https://github.com/shenwei356/csvtk/pull/406)
    - `csvtk fmtdate/mutate3`:
        - support named time zones on Windows without a Go installation. Contributed by @youssef061204. [#404](https://github.com/shenwei356/csvtk/pull/404)
    - `csvtk fmtdate`:
        - convert timestamps with known offsets to `-z/--time-zone`. Keep local clock times for unknown zone abbreviations. Contributed by @baimocn. [#405](https://github.com/shenwei356/csvtk/pull/405)
    - `csvtk corr`:
        - fix incorrect Pearson correlations for very large or small values.
    - `csvtk corr/watch`:
        - retain small values in the `log10(x+1)` transform with `-L`.
    - `csvtk filter/summary`:
        - distinguish large integers that previously compared equal when filtering or finding extrema and their positions.
    - `csvtk spread`:
        - reuse column positions and row buffers to reduce allocations.
    - `csvtk summary`:
        - fix Shannon entropy for unnormalized counts and proportions, including overflowing totals. Contributed by @Claniel. [#381](https://github.com/shenwei356/csvtk/pull/381)
        - sort `uniq` and `unique` results lexicographically for reproducible output. Contributed by @irvanmhndra. [#390](https://github.com/shenwei356/csvtk/pull/390)
        - warn once if `uniq`, `unique` or `collapse` values contain the list separator. [#390](https://github.com/shenwei356/csvtk/pull/390)
        - prevent quantile placement in `-f` from affecting sums, products and other statistics.
        - avoid intermediate overflow in the mean, variance and standard deviation, and underflow in the standard deviation.
        - avoid scientific notation for `argmin` and `argmax` positions while honoring `-w`. Contributed by @Th4phat. [#181](https://github.com/shenwei356/csvtk/issues/181), [#399](https://github.com/shenwei356/csvtk/pull/399)
        - reduce memory use for counts, extrema, first and last values, and repeated values in distinct counts.
        - reject group and data selectors that exclude all columns.
        - compute sums, means and products in constant space per group and column. Compensated addition reduces rounding errors in sums and means.
        - avoid retaining unrelated fields from wide rows.
        - avoid intermediate overflow and underflow in `prod` when multiplying very large and very small numbers.
    - `csvtk round`:
        - preserve precision for long numbers. Contributed by @ChinmayShringi. [#401](https://github.com/shenwei356/csvtk/pull/401)
        - round decimal ties to the nearest even digit for all input lengths.
    - `csvtk long2matrix/matrix2long`:
        - apply numeric bounds to `-Inf` and `+Inf` even with `--keep-non-numeric`.
    - `csvtk csv2json`:
        - reject duplicate output field names and invalid JSON indentation.
        - keep the first row when replacing invalid UTF-8 makes keys identical.
        - reject invalid and out-of-range column numbers in `--parse-num`.
    - `csvtk csv2xlsx`:
        - report the file and cell for text exceeding 32,767 UTF-16 code units instead of truncating it.
        - preserve literal Excel escape sequences such as `_x0041_`.
        - preserve control characters such as vertical tabs and NUL instead of replacing them with the Unicode replacement character.
    - `csvtk xlsx2csv/splitxlsx`:
        - **number sheets from 1 in workbook order**, defaulting to the first. Numeric selections may change after sheet deletion or reordering. Contributed by @jusbenny0. [#382](https://github.com/shenwei356/csvtk/pull/382)
        - correct ordinal suffixes in missing-sheet errors.
    - `csvtk xlsx2csv`:
        - **restore Excel date and time formatting** with lower memory use. Use `--raw` to export serial numbers.
        - preserve numeric precision with overridden or mixed date and number formats.
        - retain trailing empty rows and columns in rectangular sheets written by `csv2xlsx`.
        - leave existing output files intact when the requested sheet is missing.
    - `csvtk splitxlsx`:
        - add `--raw` to group by stored values instead of displayed values.
        - put explicit trailing empty rows only in the empty-key group.
        - split plain worksheets faster by copying only the rows in each group.
        - keep worksheet names unique when different grouping values contain control characters.
    - `csvtk version`:
        - avoid false update alerts for newer builds and report failed checks or invalid release versions.

### Links

OS     |Arch  |File                                                                                                                           |Download Count
:------|:-----|:------------------------------------------------------------------------------------------------------------------------------|:-----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------
Linux  |64-bit|[csvtk_linux_amd64.tar.gz](https://github.com/shenwei356/csvtk/releases/download/v0.40.0/csvtk_linux_amd64.tar.gz)             |[![Github Releases (by Asset)](https://img.shields.io/github/downloads/shenwei356/csvtk/latest/csvtk_linux_amd64.tar.gz.svg?maxAge=3600)](https://github.com/shenwei356/csvtk/releases/download/v0.40.0/csvtk_linux_amd64.tar.gz)
Linux  |arm64 |[csvtk_linux_arm64.tar.gz](https://github.com/shenwei356/csvtk/releases/download/v0.40.0/csvtk_linux_arm64.tar.gz)             |[![Github Releases (by Asset)](https://img.shields.io/github/downloads/shenwei356/csvtk/latest/csvtk_linux_arm64.tar.gz.svg?maxAge=3600)](https://github.com/shenwei356/csvtk/releases/download/v0.40.0/csvtk_linux_arm64.tar.gz)
macOS  |64-bit|[csvtk_darwin_amd64.tar.gz](https://github.com/shenwei356/csvtk/releases/download/v0.40.0/csvtk_darwin_amd64.tar.gz)           |[![Github Releases (by Asset)](https://img.shields.io/github/downloads/shenwei356/csvtk/latest/csvtk_darwin_amd64.tar.gz.svg?maxAge=3600)](https://github.com/shenwei356/csvtk/releases/download/v0.40.0/csvtk_darwin_amd64.tar.gz)
macOS  |arm64 |[csvtk_darwin_arm64.tar.gz](https://github.com/shenwei356/csvtk/releases/download/v0.40.0/csvtk_darwin_arm64.tar.gz)           |[![Github Releases (by Asset)](https://img.shields.io/github/downloads/shenwei356/csvtk/latest/csvtk_darwin_arm64.tar.gz.svg?maxAge=3600)](https://github.com/shenwei356/csvtk/releases/download/v0.40.0/csvtk_darwin_arm64.tar.gz)
Windows|64-bit|[csvtk_windows_amd64.exe.tar.gz](https://github.com/shenwei356/csvtk/releases/download/v0.40.0/csvtk_windows_amd64.exe.tar.gz) |[![Github Releases (by Asset)](https://img.shields.io/github/downloads/shenwei356/csvtk/latest/csvtk_windows_amd64.exe.tar.gz.svg?maxAge=3600)](https://github.com/shenwei356/csvtk/releases/download/v0.40.0/csvtk_windows_amd64.exe.tar.gz)
Windows|arm64 |[csvtk_windows_arm64.exe.tar.gz](https://github.com/shenwei356/csvtk/releases/download/v0.40.0/csvtk_windows_arm64.exe.tar.gz) |[![Github Releases (by Asset)](https://img.shields.io/github/downloads/shenwei356/csvtk/latest/csvtk_windows_arm64.exe.tar.gz.svg?maxAge=3600)](https://github.com/shenwei356/csvtk/releases/download/v0.40.0/csvtk_windows_arm64.exe.tar.gz)
FreeBSD|64-bit|[csvtk_freebsd_amd64.tar.gz](https://github.com/shenwei356/csvtk/releases/download/v0.40.0/csvtk_freebsd_amd64.tar.gz) |[![Github Releases (by Asset)](https://img.shields.io/github/downloads/shenwei356/csvtk/latest/csvtk_freebsd_amd64.tar.gz.svg?maxAge=3600)](https://github.com/shenwei356/csvtk/releases/download/v0.40.0/csvtk_freebsd_amd64.tar.gz)
FreeBSD|arm64 |[csvtk_freebsd_arm64.tar.gz](https://github.com/shenwei356/csvtk/releases/download/v0.40.0/csvtk_freebsd_arm64.tar.gz) |[![Github Releases (by Asset)](https://img.shields.io/github/downloads/shenwei356/csvtk/latest/csvtk_freebsd_arm64.tar.gz.svg?maxAge=3600)](https://github.com/shenwei356/csvtk/releases/download/v0.40.0/csvtk_freebsd_arm64.tar.gz)
OpenBSD|64-bit|[csvtk_openbsd_amd64.tar.gz](https://github.com/shenwei356/csvtk/releases/download/v0.40.0/csvtk_openbsd_amd64.tar.gz) |[![Github Releases (by Asset)](https://img.shields.io/github/downloads/shenwei356/csvtk/latest/csvtk_openbsd_amd64.tar.gz.svg?maxAge=3600)](https://github.com/shenwei356/csvtk/releases/download/v0.40.0/csvtk_openbsd_amd64.tar.gz)
OpenBSD|arm64 |[csvtk_openbsd_arm64.tar.gz](https://github.com/shenwei356/csvtk/releases/download/v0.40.0/csvtk_openbsd_arm64.tar.gz) |[![Github Releases (by Asset)](https://img.shields.io/github/downloads/shenwei356/csvtk/latest/csvtk_openbsd_arm64.tar.gz.svg?maxAge=3600)](https://github.com/shenwei356/csvtk/releases/download/v0.40.0/csvtk_openbsd_arm64.tar.gz)

**Notes**

- run `csvtk version` to check for updates.
- run `csvtk genautocomplete` to update Bash completion.


## Installation

[Download Page](https://github.com/shenwei356/csvtk/releases)

`csvtk` is implemented in the [Go](https://golang.org/) programming language.
Executable binary files **for most popular operating systems** are freely available
on the [release](https://github.com/shenwei356/csvtk/releases) page.

#### Method 1: Download binaries (latest stable/dev version)

[Download](https://github.com/shenwei356/csvtk/releases) the compressed
executable file for your operating system,
and decompress it with `tar -zxvf *.tar.gz` or another tool.
Then:

1. **For Linux-like systems**
    1. If you have root privileges, simply copy it to `/usr/local/bin`:

            sudo cp csvtk /usr/local/bin/

    1. Or copy it to a directory listed in the environment variable `PATH`:

            mkdir -p $HOME/bin/; cp csvtk $HOME/bin/

1. **For Windows**, just copy `csvtk.exe` to `C:\WINDOWS\system32`.

#### Method 2: Install via conda or pixi (latest stable version)  [![Anaconda Cloud](https://anaconda.org/conda-forge/csvtk/badges/version.svg)](https://anaconda.org/conda-forge/csvtk)

    # >= v0.31.0
    conda install -c conda-forge csvtk

    # <= v0.31.0
    conda install -c bioconda csvtk
    
    
    # pixi
    
    pixi global install csvtk

#### Method 3: Install via Homebrew

    brew install csvtk

#### Method 4: For ArchLinux AUR users (may not be the latest)

    yaourt -S csvtk

#### Method 5: Compiling from source (latest stable/dev version)

    # ------------------- install golang -----------------

    # download Go from https://go.dev/dl
    wget https://go.dev/dl/go1.27.3.linux-amd64.tar.gz
    
    tar -zxf go1.27.3.linux-amd64.tar.gz -C $HOME/
    
    # or 
    #   echo "export PATH=$PATH:$HOME/go/bin" >> ~/.bashrc
    #   source ~/.bashrc
    export PATH=$PATH:$HOME/go/bin
    
    # ------------------- compile csvtk ------------------

    git clone https://github.com/shenwei356/csvtk
    cd csvtk/csvtk/
    
    # optionally choose a release
    # git check v0.34.0
    
    go build -trimpath -ldflags="-s -w" -tags netgo

    # The executable binary file is located in:
    #   ./csvtk
    # You can also move it to anywhere in the $PATH
    mkdir -p $HOME/bin
    cp ./csvtk $HOME/bin/


## Shell-completion

Bash:

    # generate completion shell
    csvtk genautocomplete --shell bash

    # configure if never did.
    # install bash-completion if the "complete" command is not found.
    echo "for bcfile in ~/.bash_completion.d/* ; do source \$bcfile; done" >> ~/.bash_completion
    echo "source ~/.bash_completion" >> ~/.bashrc

Zsh:

    # generate completion shell
    csvtk genautocomplete --shell zsh --file ~/.zfunc/_csvtk

    # configure if never did
    echo 'fpath=( ~/.zfunc "${fpath[@]}" )' >> ~/.zshrc
    echo "autoload -U compinit; compinit" >> ~/.zshrc

fish:

    csvtk genautocomplete --shell fish --file ~/.config/fish/completions/csvtk.fish

## Release history

- [csvtk v0.39.0](https://github.com/shenwei356/csvtk/releases/tag/v0.39.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.39.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.39.0)
    - `csvtk`:
        - improve performance.
        - prevent overwriting input and auxiliary files.
        - report file I/O and compression errors, even with `-I/--ignore-illegal-row`.
        - fix column range selection.
        - prevent integer overflow when expanding column ranges.
        - avoid repeating duplicate-named columns during exclusions and fuzzy selection.
        - accept literal column names containing regular-expression characters.
        - make `--immediate-output` a global flag and flush both CSV and file output buffers.
        - preserve explicit stdin input when using `-X/--infile-list`.
        - infer column counts from retained records when skipping empty or illegal rows, and skip empty rows with differing widths under `-E`.
    - `csvtk add-header`:
        - reject mismatched column counts in subsequent input files.
    - `csvtk cat`:
        - preserve final lines without a newline and fix progress reporting and parameter validation.
    - `csvtk comb`:
        - fix reading of multiline fields, long records, comments, and many input files.
        - reduce memory usage when generating combinations.
    - `csvtk comma`:
        - preserve numeric precision and scientific notation.
    - `csvtk concat`:
        - report ambiguous column names.
    - `csvtk corr`:
        - reject multiple input files instead of silently ignoring extra files.
    - `csvtk csv2json`:
        - fix JSON escaping, numeric formatting, and trailing commas with `-K/--skip-key`.
        - require exactly one resolved key column.
    - `csvtk csv2md`:
        - **escape literal pipes and render cell line breaks without breaking the table**.
    - `csvtk csv2rst`:
        - preserve multiline cells and align borders with Unicode padding.
    - `csvtk csv2xlsx`:
        - fix data loss in wide tables.
        - generate distinct, valid sheet names for input files with conflicting names.
    - `csvtk cut`:
        - fix a panic when combining `-H`, `-m`, and excluded columns.
    - `csvtk filter`:
        - fix `--any` when selected fields contain non-numeric values.
    - `csvtk filter2/mutate2/mutate3`:
        - fix numeric precision and string handling, and allow mixing `$x` and `${x}` references.
    - `csvtk fix`:
        - honor `--na` when padding rows with `-n/--buf-rows`.
    - `csvtk fix-quotes`:
        - preserve valid escaped quotes and support regular-expression characters as delimiters.
    - `csvtk fix-quotes/space2tab`:
        - reject invalid and overflowing buffer sizes before opening output files.
    - `csvtk fold`:
        - honor `--ignore-case`, retaining the first spelling of each key.
    - `csvtk head/ncol/headers/space2tab/dim`:
        - fix failures when processing many input files (with `--cols` for `dim`).
    - `csvtk inter`:
        - fix intersections with empty inputs.
    - `csvtk join`:
        - fix joins with header-only inputs.
        - fix misplaced keys and missing values in outer joins with reordered key fields.
        - retain generated column names after an empty intermediate join and reject repeated key columns.
    - `csvtk long2matrix/matrix2long`:
        - validate value bounds and treat NaN as non-numeric when filtering.
    - `csvtk mutate`:
        - fix column insertion with `--remove` and validate capturing groups.
    - `csvtk plot`:
        - reject invalid field selections, non-finite dimensions, and invalid axis limits.
        - accept uppercase output format names.
    - `csvtk plot bar`:
        - fix grouped bar alignment and reject duplicate categories within a group.
        - honor X-axis limits and report unsupported logarithmic scales.
    - `csvtk plot box/line`:
        - pad large constant values without losing precision.
    - `csvtk plot box/line/hist`:
        - validate logarithmic domains and handle constant positive ranges before opening output files.
        - reject non-finite axis ranges before rendering.
    - `csvtk plot hist`:
        - fix the `MEAN` label with `--percentiles`.
        - support logarithmic counts with empty bins, reject non-finite values, and report empty samples before computing percentiles.
        - reject unrepresentable bin widths and ranges before rendering.
    - `csvtk plot line`:
        - fix categorical axis ticks for single categories and custom axis limits.
    - `csvtk pretty`:
        - fix named alignment with row numbers and reject out-of-range alignment fields.
        - validate alignment range bounds before expanding them.
    - `csvtk replace`:
        - fix group ranges and fuzzy selectors modifying unintended columns.
    - `csvtk replace/fold/spread`:
        - resolve field exclusions independently for each selector.
    - `csvtk replace/rename2`:
        - preserve literal dollar signs in key-value replacements.
    - `csvtk round`:
        - fix rounding of integers, decimals, and scientific notation.
    - `csvtk sample`:
        - reject NaN sampling proportions.
    - `csvtk sep`:
        - honor case-insensitive literal separators and keep output names and widths consistent when a named field overrides `-H`.
    - `csvtk sep/mutate/watch`:
        - require exactly one selected field, including after range and exclusion expansion.
    - `csvtk sort`:
        - fix default sorting of single-column input and open ranges selecting only the last column.
        - correctly sort by numeric-looking column names and negative open ranges.
    - `csvtk split`:
        - reject unsafe output directories before deleting files, even with `--force`.
        - honor `--buf-rows 1` and fix appending output when reading from stdin.
        - limit open files and memory when splitting by chunk count.
    - `csvtk split/csv2xlsx/splitxlsx`:
        - reject generated output filenames that overwrite input files.
    - `csvtk splitxlsx`:
        - fix panics on short or blank rows.
        - fix open field ranges and fuzzy field matching.
        - honor `-o/--out-file` when listing sheets and keep the workbook open until processing finishes.
    - `csvtk summary`:
        - fix field ranges with the default count operation and honor `--rand-seed`.
        - resolve data and group selectors independently, including exclusions, and reject overlapping columns.
        - reject overflowing field numbers.
        - avoid overflow when computing medians and quartiles of finite values.
    - `csvtk summary/spread/sep/rename/rename2/csv2rst/corr/watch/pretty/fix/del-quotes/split/splitxlsx/space2tab/fix-quotes/transpose`:
        - honor `-U/--delete-header`.
    - `csvtk watch`:
        - prevent image output from overwriting inputs or tabular output.
        - reject invalid report frequencies and handle inputs without finite numeric values.
        - preserve non-numeric and non-finite records with `--pass`.
    - `csvtk xlsx2csv`:
        - honor `-o/--out-file` when listing sheets.

- [csvtk v0.38.0](https://github.com/shenwei356/csvtk/releases/tag/v0.38.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.38.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.38.0)
    - `csvtk`:
        - correct help text, documentation examples, and spelling.
        - added a new flag `--quote-all` to quote all output fields, even when not necessary. [#297](https://github.com/shenwei356/csvtk/issues/297)
    - new commands:
        - `csvtk csv2html`: convert CSV/TSV to a standalone responsive HTML table. [#132](https://github.com/shenwei356/csvtk/issues/132)
        - **`csvtk long2matrix`: convert the long format to a matrix**. [#91](https://github.com/shenwei356/csvtk/issues/91)
        - **`csvtk matrix2long`: convert a matrix to the long format**.
        - **`csvtk paste`: paste CSV/TSV files by columns**. [#139](https://github.com/shenwei356/csvtk/issues/139)
    - `csvtk filter/filter2/mutate2/mutate3/sort/summary/round`:
        - fix incorrectly converting `.` to the number zero. [#359](https://github.com/shenwei356/csvtk/issues/359)
    - `csvtk cut`:
        - support `-Z/--show-row-number`. [#360](https://github.com/shenwei356/csvtk/issues/360)
        - if there's only one input file, it will be output directly.
    - `csvtk corr`:
        - write correlations to stdout or `-o` by default; with `--pass`, keep forwarding input to output and writing correlations to stderr. [#370](https://github.com/shenwei356/csvtk/issues/370)
    - `csvtk sort`:
        - **support sorting by Unicode text length with `-k field:l` and reverse order with `-k field:lr`**. [#357](https://github.com/shenwei356/csvtk/issues/357)
    - `csvtk concat`:
        - add `--original-file` to append each row's input filename. [#369](https://github.com/shenwei356/csvtk/issues/369)
    - `csvtk unfold`:
        - **support unfolding multiple fields in parallel**. [#363](https://github.com/shenwei356/csvtk/issues/363)
    - `csvtk fold`:
        - **support folding multiple value fields in parallel**. [#320](https://github.com/shenwei356/csvtk/issues/320) [#363](https://github.com/shenwei356/csvtk/issues/363)
    - `csvtk mutate2`:
        - **fix the function `len` for Unicode strings**. [#368](https://github.com/shenwei356/csvtk/issues/368)
    - `csvtk join/freq/inter/uniq/summary/fold/spread/replace`:
        - fix rare collisions between multi-column keys, when a field contains `_shenwei356_`.
    - `csvtk join`:
        - fix `-n` for empty fields in multi-column keys and retain unmatched rows in left and outer joins.
        - retain columns from header-only input files in outer joins. [#266](https://github.com/shenwei356/csvtk/issues/266)
    - `csvtk uniq`:
        - **add `-d/--repeated` to print one record per repeated key and `-u/--unique` to print records whose keys occur exactly once**. [#133](https://github.com/shenwei356/csvtk/issues/133)
        - use `--delimiter` instead of `-d` to set the input delimiter for this command.
    - `csvtk freq`:
        - make `-i` ignore case.
    - `csvtk summary`:
        - **add `-n/--names` to rename summary columns**. [#273](https://github.com/shenwei356/csvtk/issues/273)
        - preserve input row positions for `argmin` and `argmax` when used with quantiles.
    - `csvtk split`:
        - **add `-n/--nlines` to split input into chunks containing up to N records, and `-c/--nchunks` to distribute records among N chunks in a round-robin manner**. An input header row is repeated in every chunk. [#122](https://github.com/shenwei356/csvtk/issues/122)
        - encode key values in output filenames to prevent collisions and invalid paths.
    - `csvtk splitxlsx`:
        - generate distinct, valid sheet names for keys that produce the same name.
- [csvtk v0.37.0](https://github.com/shenwei356/csvtk/releases/tag/v0.37.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.37.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.37.0)
    - `csvtk`:
        - add support for reading and writing the LZ4 compression format. [#353](https://github.com/shenwei356/csvtk/issues/353)
    - `csvtk cut`:
        - allow setting `-f/--fields` multiple times, useful for selecting a long column list.
    - `csvtk csv2jon`:
        - fix `-b/--blanks` and `-n/--parse-num`. [#352](https://github.com/shenwei356/csvtk/issues/352)
        - add a new flag `-K/--skip-key` to skip putting KEY in the data when using -k KEY. [#351](https://github.com/shenwei356/csvtk/issues/351)
    - `csvtk pretty`:
        - add a new style `regular`.
        - adjust styles `3line` and `round`.
- [csvtk v0.36.0](https://github.com/shenwei356/csvtk/releases/tag/v0.36.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.36.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.36.0)
    - new command `csvtk shuf`: shuffle rows. [#151](https://github.com/shenwei356/csvtk/issues/151)
    - `csvtk plot line/hist/bar/box`
        - forgot to scale the font size of legend keys.
    - `csvtk pretty`
        - fix formatting Unicode text.
- [csvtk v0.35.0](https://github.com/shenwei356/csvtk/releases/tag/v0.35.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.35.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.35.0)
    - `csvtk`:
        - do not support i386 architecture anymore.
    - `csvtk sort`:
        - **sort on all columns by default**, in a similar way to GNU sort (but the results might be different).  [#337](https://github.com/shenwei356/csvtk/issues/337)
        - **support field ranges**, e.g., `-k 1-3:N`.
        - fix sort inconsistency for rows with the same key(s). [#337](https://github.com/shenwei356/csvtk/issues/337)
    - `csvtk mutate2/filter2`:
        - use a new fork of the expression evaluation package. [#172](https://github.com/shenwei356/csvtk/issues/172)
    - `csvtk filter2`:
        - fix the panic when using `-Z`. [#332](https://github.com/shenwei356/csvtk/issues/332)
    - `csvtk plot bar`:
        - fix label order [#335](https://github.com/shenwei356/csvtk/issues/335), [#339](https://github.com/shenwei356/csvtk/issues/339).
    - `csvtk summary`:
        - support field ranges, e.g., `-f 2-5:sum` [#143](https://github.com/shenwei356/csvtk/issues/143)
- [csvtk v0.34.0](https://github.com/shenwei356/csvtk/releases/tag/v0.34.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.34.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.34.0)
    - new command `csvtk plot bar`. Contributed by @lovromazgon [#323](https://github.com/shenwei356/csvtk/pull/323)
    - `csvtk`:
        - fix panic when the first field is empty, e.g., `-f ,2,3`.
    - `csvtk cut`:
        - fix `-b`. [#156](https://github.com/shenwei356/csvtk/issues/156)
        - fix `-i`. [#317](https://github.com/shenwei356/csvtk/issues/317)
    - `csvtk plot box`:
        - fix `--horiz` not swapping axis labels. [#314](https://github.com/shenwei356/csvtk/issues/314)
    - `csvtk plot line`:
        - add a new flag `--data-field-x-nominal` to plot lines with sortable nominal X axis values, such as dates.
        [#308](https://github.com/shenwei356/csvtk/pull/308) by @lovromazgon
    - `csvtk plot`:
        - add two new flags `--hide-x-labs` and `--hide-y-labs`, for hiding the X/Y axes, ticks, and tick labels. [#326](https://github.com/shenwei356/csvtk/issues/326)
    - `csvtk fix`:
        - add a new flag `--na` to set content to fill. [#316](https://github.com/shenwei356/csvtk/issues/316)
    - `csvtk replace`:
        - add new replacement symbols/placeholders for group-specific numbering: `{gnr}`, `{enr}`, `{rnr}`. [#322](https://github.com/shenwei356/csvtk/issues/322)
    - `csvtk sort`:
        - add support for sorting by date/time. [#278](https://github.com/shenwei356/csvtk/issues/278)
- [csvtk v0.33.0](https://github.com/shenwei356/csvtk/releases/tag/v0.33.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.33.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.33.0)
    - new command `csvtk comma`: make numbers more readable by adding commas. [#300](https://github.com/shenwei356/csvtk/issues/300)
    - `csvtk`:
        - add a global flag `-V/--version`. [#304](https://github.com/shenwei356/csvtk/issues/304)
    - `csvtk plot box/hist/line`:
        - adds `--x-scale-ln` and `--y-scale-ln` for natural log scaling of the X & Y axes. [#302](https://github.com/shenwei356/csvtk/pull/302) by @xxxserxxx
    - `csvtk fold`:
        - allow folding fields with no separator. [#299](https://github.com/shenwei356/csvtk/pull/299) by @fgvieira
    - `csvtk summary`:
        - numbers in scientific notation are output as is.
- [csvtk v0.32.0](https://github.com/shenwei356/csvtk/releases/tag/v0.32.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.32.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.32.0)
    - `csvtk filter2/mutate2/mutate3`:
        - fix a mismatch between column names and values introduced in v0.31.1. [#295](https://github.com/shenwei356/csvtk/issues/295)
        - add some unit tests.
    - `csvtk pretty`:
        - `-w/--min-width` and `-W/--max-width` accept multiple values for setting column-specific thresholds.
        - add a new format style `round` for rounded corners.
- [csvtk v0.31.1](https://github.com/shenwei356/csvtk/releases/tag/v0.31.1)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.31.1/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.31.1)
    - `csvtk filter2/mutate2/mutate3`:
        - **fix the slow speed**, I was stupid before. [#269](https://github.com/shenwei356/csvtk/issues/269)
    - `csvtk csv2json`:
        - further fix values with double quotes and newline characters. [#291](https://github.com/shenwei356/csvtk/issues/291)
- [csvtk v0.31.0](https://github.com/shenwei356/csvtk/releases/tag/v0.31.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.31.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.31.0)
    - new command:
        - `csvtk mutate3`: create a new column from selected fields with Go-like expressions. Contributed by @moorereason [172](https://github.com/shenwei356/csvtk/issues/172)
    - `csvtk sort/join`:
        - faster speed and lower memory use.
    - `csvtk sort`:
        - do not panic for empty input. [#287](https://github.com/shenwei356/csvtk/issues/287)
    - `csvtk summary`:
        - fix the order of columns. [#282](https://github.com/shenwei356/csvtk/issues/282)
    - `csvtk rename2`:
        - fix `-n/--start-num`. [#286](https://github.com/shenwei356/csvtk/issues/286)
        - add flag `--nr-width`.
    - `csvtk replace`:
        - fix the implementation of `{nr}`. [#286](https://github.com/shenwei356/csvtk/issues/286)
    - `csvtk csv2json`:
        - fix values with double quotes and newline characters. [#291](https://github.com/shenwei356/csvtk/issues/291)
    - `csvtk split`:
        - support customizing the output file prefix and subdirectory using key prefixes. [#288](https://github.com/shenwei356/csvtk/issues/288)
    - `csvtk spread`:
        - add a new alias "scatter" to "spread". [#265](https://github.com/shenwei356/csvtk/issues/265)
    - `csvtk grep`:
        - do not show progress.
    - `csvtk fix-quotes`:
        - new flag `-b, --buffer-size`.
    - `csvtk plot`:
        - new flag `--scale` for scaling the image width/height, tick, axes, line/point and font sizes proportionally, suggested by @tseemann.
    - `csvtk plot line`:
        - only add a legend for more than one group. [#279](https://github.com/shenwei356/csvtk/issues/279)
        - sort points by X for plotting lines. [#280](https://github.com/shenwei356/csvtk/issues/280)
    - `csvtk hist`:
        - new flags: `--line-width`.
    - `csvtk box`:
        - plots of different groups have different colors now.
        - new flags: `--line-width`, `--point-size`, and `color-index`.
- [csvtk v0.30.0](https://github.com/shenwei356/csvtk/releases/tag/v0.30.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.30.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.30.0)
  - `csvtk`:
      - group subcommands in the help message.
      - add a new global flag `--quiet`. [#261](https://github.com/shenwei356/csvtk/issues/261)
      - add a new global flag `-U, --delete-header` to disable output of the header row. Supported commands: concat, csv2tab/tab2csv, csv2xlsx/xlsx2csv, cut, filter, filter2, freq, fold/unfold, gather, fmtdate, grep, head, join, mutate, mutate2, replace, round, sample. [#258](https://github.com/shenwei356/csvtk/issues/258)
      - support more commands with `-Z/--show-row-number`: head.
  - `csvtk dim`:
      - fix duplicated rows for multiple input files; this bug was introduced in v0.27.0.
  - `csvtk concat`:
      - fix panic when no data is found. [#259](https://github.com/shenwei356/csvtk/issues/259)
  - `csvtk spread`:
      - fix flag checking of `-k` and `-v`.
  - `csvtk sort`:
      - fix ordering when given multiple custom levels.
  - `csvtk filter/filter2`:
      - fix printing row number with `-Z`.
  - `csvtk xls2csv`:
      - output raw data. [#262](https://github.com/shenwei356/csvtk/issues/262)
  - `csvtk pretty`:
      - change the default value of `-n/--buf-rows` from 128 to 1024; use 0 to load all data.
  - `csvtk join`:
      - new flag `-s/--suffix` for adding suffixes to colnames from each file. [#263](https://github.com/shenwei356/csvtk/issues/263)
- [csvtk v0.29.0](https://github.com/shenwei356/csvtk/releases/tag/v0.29.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.29.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.29.0)
  - new commands:
      - [`fix-quotes`](https://bioinf.shenwei.me/csvtk/usage/#fix-quotes): fix malformed CSV/TSV caused by double-quotes. [#260](https://github.com/shenwei356/csvtk/issues/260)
      - [`del-quotes`](https://bioinf.shenwei.me/csvtk/usage/#del-quotes): remove extra double-quotes added by `fix-quotes`.
  - `csvtk del-header`:
      - fix deleting headers of 2nd and later files. [#257](https://github.com/shenwei356/csvtk/issues/257)
  - `csvtk concat`:
      - fix panic when no data is found.
  - `csvtk sort`:
      - support column names containing colons. [#254](https://github.com/shenwei356/csvtk/issues/254)
  - `csvtk filter2`:
      - update doc: add the `in` keyword. [#195](https://github.com/shenwei356/csvtk/pull/195)
      - fix specifying the position for the new column containing only a constant string. [#252](https://github.com/shenwei356/csvtk/issues/252)
  - `csvtk plot`:
      - add a new flag `--tick-label-size`.
  - `csvtk pretty`:
      - fix showing cell data containing "tabs", by replacing tabs with spaces.
- [csvtk v0.28.0](https://github.com/shenwei356/csvtk/releases/tag/v0.28.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.28.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.28.0)
  - `csvtk`:
      - add the shortcut `-X` for the flag `--infile-list`. [#249](https://github.com/shenwei356/csvtk/issues/249)
  - `csvtk pretty`:
      - support field ranges for `-m/--align-center` and `-r/--align-right`. [#244](https://github.com/shenwei356/csvtk/issues/244)
  - `csvtk spread`:
      - support values sharing the same keys. [#248](https://github.com/shenwei356/csvtk/issues/248)
  - `csvtk join`:
      - a new flag `-P/--prefix-duplicates`: add filenames as colname prefixes only for duplicated colnames. [#246](https://github.com/shenwei356/csvtk/issues/246)
  - `csvtk mutate2`:
      - fix changing the order of the header row; the code was accidentally omitted during code refactoring in v0.27.0. [#252](https://github.com/shenwei356/csvtk/issues/252)
  - `csvtk xlsx2csv`:
      - fix `open /tmp/excelize-: no such file or directory` error for big `.xlsx` files. [#251](https://github.com/shenwei356/csvtk/issues/251)
  - `csvtk comb`:
      - fix the empty result bug for alphabet sizes greater than 64.
- [csvtk v0.27.2](https://github.com/shenwei356/csvtk/releases/tag/v0.27.2)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.27.2/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.27.2)
  - `csvtk pretty`:
      - fix the bug of an empty first row with `-H/--no-header-row`, introduced in v0.27.0.
      - new style `3line` for a three-line table.
  - `csvtk csv2xlsx`:
      - binaries compiled with go1.21 would result in a broken xlsx file. [#243](https://github.com/shenwei356/csvtk/issues/243)
  - `csvtk splitxlsx`:
      - fix the error of `invalid worksheet index`. [#1617](https://github.com/qax-os/excelize/issues/1617)
- [csvtk v0.27.1](https://github.com/shenwei356/csvtk/releases/tag/v0.27.1)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.27.1/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.27.1)
  - `csvtk filter2/mutate2`:
      - fix the bug of selecting with field numbers, introduced in v0.27.0. [#242](https://github.com/shenwei356/csvtk/issues/242)
- [csvtk v0.27.0](https://github.com/shenwei356/csvtk/releases/tag/v0.27.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.27.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.27.0)
  - `csvtk`:
      - code refactoring and simplifying code, with 16% less code.
      - **most commands support open column range syntax**, e.g.,  `csvtk grep -f 2-`. [#120](https://github.com/shenwei356/csvtk/issues/120)
      - **only selected column names are not allowed to be duplicated in the input data**: box, corr, filter, filter2, fold, freq, gather, historysort, inter, join, line, mutate, mutate2, rename, replace, sep, split, summary, unfold, uniq, watch. Other commands do not have the restriction. [#235](https://github.com/shenwei356/csvtk/issues/235)
      - add a new global flag `-Z/--show-row-number`, supported commands: cut, csv2tab, csv2xlsx, tab2csv, pretty.
      - the column name for the row number changes from "n" to "row":  csv2xlsx, csv2tab, cut, filter, filter2, grep, pretty, sample, tab2csv.
  - **new command**:
      - **`csvtk spread`: spread a key-value pair across multiple columns, like tidyr::spread/pivot_wider**.
       [#91](https://github.com/shenwei356/csvtk/issues/91), [#236](https://github.com/shenwei356/csvtk/issues/236), [#239](https://github.com/shenwei356/csvtk/issues/239)
  - `csvtk mutate/mutate2`:
      - **new flags `--at`, `--before`, `--after` for specifying the position of the new column**. [#193](https://github.com/shenwei356/csvtk/issues/193)
  - `csvtk cut`:
      - fix unselect range error. [#234](https://github.com/shenwei356/csvtk/issues/234)
      - fix `-i/--ignore-case`.
  - `csvtk pretty`:
      - **allow align-center and align-right for specific columns**. [#240](https://github.com/shenwei356/csvtk/issues/240)
  - `csvtk round`:
      - fix bug of failing to round scientific notation with a value smaller than one, e.g., `7.1E-1`.
  - `csvtk summary`:
      - fix duplicated columns.
      - fix result error when multiple stats are applied to the same column.
  - `csvtk corr/watch`:
      - rewrite and fix bug, support choosing fields with column names.
- [csvtk v0.26.0](https://github.com/shenwei356/csvtk/releases/tag/v0.26.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.26.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.26.0)
  - `csvtk`:
      - **nearly all commands skip empty files now**. [#204](https://github.com/shenwei356/csvtk/issues/204)
      - the global flag `--infile-list` accepts stdin "-". [#210](https://github.com/shenwei356/csvtk/issues/210)
  - new command `csvtk fix`: **fix CSV/TSV with different numbers of columns in rows**. [#226](https://github.com/shenwei356/csvtk/issues/226)
  - `csvtk pretty`: **rewrite to support wrapping cells**. [#206](https://github.com/shenwei356/csvtk/issues/206) [#209](https://github.com/shenwei356/csvtk/issues/209)  [#228](https://github.com/shenwei356/csvtk/issues/228)
  - `csvtk cut/fmtdate/freq/grep/rename/rename2/replace/round`: allow duplicated column names.
  - `csvtk csv2xlsx`: optionally store numbers as floats. [#217](https://github.com/shenwei356/csvtk/issues/217)
  - `csvtk xlsx2csv`: fix bug where `xlsx2csv` treats small numbers (padj < 1e-25) as 0. It's solved by updating the excelize package. [#261](https://github.com/shenwei356/csvtk/issues/201)
  - `csvtk join`: a new flag for adding a filename as a column name prefix. by @tetedange13 [#202](https://github.com/shenwei356/csvtk/issues/202)
  - `csvtk mutate2`: fix wrongly treating strings like `E10` as numbers in scientific notation. [#219](https://github.com/shenwei356/csvtk/issues/219)
  - `csvtk sep`: fix the logic. [#218](https://github.com/shenwei356/csvtk/issues/218)
  - `csvtk space2tab`: fix "bufio.Scanner: token too long". [#231](https://github.com/shenwei356/csvtk/issues/231)
- [csvtk v0.25.0](https://github.com/shenwei356/csvtk/releases/tag/v0.25.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.25.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.25.0)
    - `csvtk`: report empty files.
    - `csvtk join`: fix loading file with no records.
    - `csvtk filter2/muate2`:
        - support variable format of `${var}` with special characters including commas, spaces, and parentheses, e.g., `${a,b}`, `${a b}`, or `${a (b)}`. [#186](https://github.com/shenwei356/csvtk/issues/186)
    - `csvtk sort`: fix checking nonexistent fields.
    - `csvtk plot box/hist/line`: new flag `--skip-na` for skipping missing data. [#188](https://github.com/shenwei356/csvtk/issues/188)
    - `csvtk csv2xlsx`: store numbers as floats. [#192](https://github.com/shenwei356/csvtk/issues/192)
    - `csvtk summary`: new functions `argmin`  and `argmax`. [#181](https://github.com/shenwei356/csvtk/issues/181)
- [csvtk v0.24.0](https://github.com/shenwei356/csvtk/releases/tag/v0.24.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.24.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.24.0)
    - **Incompatible changes**:
        - `csvtk mutate2/summary`:
          - `mutate2`: remove the option `-L/--digits`.
          - use the same option `-w/--decimal-width` to limit floats to N decimal points.
    - new command `csvtk fmtdate`: format date of selected fields. [#159](https://github.com/shenwei356/csvtk/issues/159)
    - `csvtk grep`: fix bug for searching with `-r -p .`.
    - `csvtk csv2rst`: fix bug for data containing Unicode. [#137](https://github.com/shenwei356/csvtk/issues/137)
    - `csvtk filter2`: fix bug for date expression. [#146](https://github.com/shenwei356/csvtk/issues/146)
    - `csvtk mutate2/filter2`:
        - change how expressions are evaluated.
        - add custom functions: `len()`. [#153](https://github.com/shenwei356/csvtk/issues/153)
        - **fix bug when using two or more columns with common prefixes in column names**. [#173](https://github.com/shenwei356/csvtk/issues/173)
        - fix value with single or double quotes. [#174](https://github.com/shenwei356/csvtk/issues/174)
    - `csvtk cut`: new flags `-m/--allow-missing-col` and `-b/--blank-missing-col`. [#156](https://github.com/shenwei356/csvtk/issues/156)
    - `csvtk pretty`: still add header row for empty column.
    - `csvtk csv2md`: better format.
    - `csvtk join`: new flag `-n/--ignore-null`. [#163](https://github.com/shenwei356/csvtk/issues/163)
- [csvtk v0.23.0](https://github.com/shenwei356/csvtk/releases/tag/v0.23.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.23.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.23.0)
    - new command: `csvtk csv2rst` for converting CSV to reStructuredText format. [#137](https://github.com/shenwei356/csvtk/issues/137)
    - `csvtk pretty`: add header separator line. [#123](https://github.com/shenwei356/csvtk/issues/123)
    - `csvtk mutate2/summary`: fix message and doc. Thanks @VladimirAlexiev  [#127](https://github.com/shenwei356/csvtk/issues/127)
    - `csvtk mutate2`: fix null coalescence: ??. [#129](https://github.com/shenwei356/csvtk/issues/129)
    - `csvtk genautocomplete`: supports bash|zsh|fish|powershell. [#126](https://github.com/shenwei356/csvtk/issues/126)
    - `csvtk cat`: fix progress bar. [#130](https://github.com/shenwei356/csvtk/issues/130)
    - `csvtk grep`: new flag `immediate-output`.
    - `csvtk csv2xlsx`: fix bug for table with > 26 columns. [138](https://github.com/shenwei356/csvtk/issues/138)
- [csvtk v0.22.0](https://github.com/shenwei356/csvtk/releases/tag/v0.22.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.22.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.22.0)
    - `csvtk`:
        - **global flag `-t` does not override `-D` anymore**. [#114](https://github.com/shenwei356/csvtk/issues/114)
        - **If the executable/symlink name is `tsvtk` the `-t/--tabs` option for tab input is set**. Thanks @bsipos. [#117](https://github.com/shenwei356/csvtk/pull/117)
    - new command: `csvtk csv2xlsx` for converting CSV/TSV file(s) to a single `.xlsx` file.
    - new command: `csvtk unfold` for unfolding multiple values in cells of a field. [#103](https://github.com/shenwei356/csvtk/issues/103)
    - rename `csvtk collapse` to `csvtk fold`, for folding multiple values of a field into cells of groups.
    - `csvtk cut`: **support range format `2-` to choose 2nd column to the end**. [#106](https://github.com/shenwei356/csvtk/issues/106)
    - `csvtk round`: fix bug of failing to round scientific notation with a value smaller than one, e.g., `7.1E-1`.
- [csvtk v0.21.0](https://github.com/shenwei356/csvtk/releases/tag/v0.21.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.21.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.21.0)
    - new command: `csvtk nrow/ncol` for printing number of rows or columns.
    - new command: `round` to round float to n decimal places. [#112](https://github.com/shenwei356/csvtk/issues/112)
    - `csvtk headers`: the file name and column index are optionally output with the new flag `-v/--verbose`.
    - `csvtk dim`: new flags `--tabluar`, `--cols`, `--rows`, `-n/--no-files`.
    - `csvtk dim/ncol/nrow`: can handle empty files now. [#108](https://github.com/shenwei356/csvtk/issues/108)
    - `csvtk csv2json` [#104](https://github.com/shenwei356/csvtk/issues/104):
        - new flag `-b/--blank`: do not convert "", "na", "n/a", "none", "null", "." to null
        - new flag `-n/--parse-num`: parse numeric values for nth column(s), multiple values are supported and "a"/"all" for all columns.
    - `csvtk xlsx2csv`: fix output for ragged table. [#110](https://github.com/shenwei356/csvtk/issues/110)
    - `csvtk join`: fix bug for joining >2 files.
    - `csvtk uniq`: new flag `-n/--keep-n` for keeping first N records of every key.
    - `csvtk cut`: support repeatedly selecting columns. [#106](https://github.com/shenwei356/csvtk/issues/106)
- [csvtk v0.20.0](https://github.com/shenwei356/csvtk/releases/tag/v0.20.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.20.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.20.0)
    - new command `csvtk comb`: compute combinations of items at every row.
    - new command `csvtk sep`: separate column into multiple columns. [#96](https://github.com/shenwei356/csvtk/issues/96)
    - `csvtk`:
        - list line numbers of illegal (`-I`) and empty (`-E`) rows. [#97](https://github.com/shenwei356/csvtk/issues/97)
        - new flag `--infile-list` for providing a list of input files (one file per line); these are appended to files from CLI arguments
    - `csvtk join`:
        - reenable flag `-i/--ignore-case`. [#99](https://github.com/shenwei356/csvtk/issues/99)
        - **outer join is supported**. [#23](https://github.com/shenwei356/csvtk/issues/23)
        - new flag `-L/--left-join`: left join, equivalent to -k/--keep-unmatched, mutually exclusive with `--outer-join`
        - new flag `-O/--outer-join`: outer join, mutually exclusive with --left-join
        - rename flag `--fill` to `--na`.
    - `csvtk filter2`: fix bug when column names start with digits, e.g., `1000g2015aug`. Thank @VorontsovIE ([#44](https://github.com/shenwei356/csvtk/issues/44))
    - `csvtk concat`: allow one input file. [#98](https://github.com/shenwei356/csvtk/issues/98)
    - `csvtk mutate`: new flag `-R/--remove` for removing input column.
- [csvtk v0.19.1](https://github.com/shenwei356/csvtk/releases/tag/v0.19.1)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.19.1/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.19.1)
    - `csvtk`:
        - fix checking file existence.
        - show friendly error message when giving empty field like `csvtk cut -f a, b`.
    - `csvtk summary`: fix err of q1 and q3. [#90](https://github.com/shenwei356/csvtk/issues/90)
    - `csvtk version`: make checking for updates optional.
- [csvtk v0.19.0](https://github.com/shenwei356/csvtk/releases/tag/v0.19.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.19.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.19.0)
    - [new commands by @bsipos](https://github.com/shenwei356/csvtk/pull/84):
        - `watch`: online monitoring and histogram of selected field.
        - `corr`: calculate Pearson correlation between numeric columns.
        - `cat`: stream file and report progress.
    - `csvtk split`: fix bug of repeatedly outputting the header line when the number of output files exceeds the value of `--buf-groups`. [#83](https://github.com/shenwei356/csvtk/issues/83)
    - `csvtk plot hist`: new option `--percentiles` to add percentiles to histogram x label. [#88](https://github.com/shenwei356/csvtk/pull/88)
- [csvtk v0.18.2](https://github.com/shenwei356/csvtk/releases/tag/v0.18.2)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.18.2/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.18.2)
    - `csvtk replace/rename2/splitxlsx`: fix flag conflicts with global flag `-I` since v0.18.0.
    - `csvtk replace/rename2`: removing shorthand flag `-I` for `--key-capt-idx`.
    - `csvtk splitxlsx`: changing shorthand flag of `--sheet-index` from `-I` to `-N`.
- [csvtk v0.18.1](https://github.com/shenwei356/csvtk/releases/tag/v0.18.1)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.18.1/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.18.1)
    - `csvtk sort`: fix multi-key sorting that includes natural order. [#79](https://github.com/shenwei356/csvtk/issues/79)
    - `csvtk xlsx2csv`: reacts to global flags `-t`, `-T`, `-D` and `-E`. [#78](https://github.com/shenwei356/csvtk/issues/78)
- [csvtk v0.18.0](https://github.com/shenwei356/csvtk/releases/tag/v0.18.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.18.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.18.0)
    - `csvtk`: add new flag `--ignore-illegal-row` to skip illegal rows. [#72](https://github.com/shenwei356/csvtk/issues/72)
    - `csvtk summary`: add more textual/numeric operations. [#64](https://github.com/shenwei356/csvtk/issues/64)
    - `csvtk sort`: fix bug for sorting by columns with empty values. [#70](https://github.com/shenwei356/csvtk/issues/70)
    - `csvtk grep`: add new flag `--delete-matched` to delete a pattern right after it is matched; this keeps the first matching data and speeds up searches when using regular expressions. [#77](https://github.com/shenwei356/csvtk/issues/77)
- [csvtk v0.17.0](https://github.com/shenwei356/csvtk/releases/tag/v0.17.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.17.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.17.0)
    - new commands: `csvtk add-header` and `csvtk del-header` for adding/deleting column names. [#62](https://github.com/shenwei356/csvtk/issues/62)
- [csvtk v0.16.0](https://github.com/shenwei356/csvtk/releases/tag/v0.16.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.16.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.16.0)
    - new command: `csvtk csv2json`: convert CSV to JSON format.
    - remove command: `csvtk stats2`.
    - new command `csvtk summary`: summary statistics of selected numeric fields (grouped by group fields), [usage and examples](https://bioinf.shenwei.me/csvtk/usage/#stats). [#59](https://github.com/shenwei356/csvtk/issues/59)
    - `csvtk replace`: add flag `--nr-width`: minimum width for {nr} in flag -r/--replacement. e.g., formatting "1" to "001" by `--nr-width 3` (default 1)
    - `csvtk rename2/replace`: add flag `-A, --kv-file-all-left-columns-as-value`, for treating all columns except the 1st as the value for a kv-file with more than 2 columns. [#56](https://github.com/shenwei356/csvtk/issues/56)
- [csvtk v0.15.0](https://github.com/shenwei356/csvtk/releases/tag/v0.15.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.15.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.15.0)
    - `csvtk`: add global flag `-E/--ignore-empty-row` to skip empty row. [#50](https://github.com/shenwei356/csvtk/issues/50)
    - `csvtk mutate2`: add flag `-s/--digits-as-string` for not converting big digits into scientific notation. [#46](https://github.com/shenwei356/csvtk/issues/46)
    - `csvtk sort`: add support for sorting in natural order. [#49](https://github.com/shenwei356/csvtk/issues/49)
- [csvtk v0.14.0](https://github.com/shenwei356/csvtk/releases/tag/v0.14.0)
    [![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.14.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.14.0)
    - `csvtk`: **supporting multi-line fields by replacing [multicorecsv](https://github.com/mzimmerman/multicorecsv ) with standard library [encoding/csv](https://golang.org/pkg/encoding/csv/),
    while losing [support for metaline](https://github.com/shenwei356/csvtk/issues/13) which was supported since v0.7.0**. It also gains a little speedup.
    - `csvtk sample`: add flag `-n/--line-number` to print line number as the first column ("n")
    - `csvtk filter2`: fix bug when column names start with digits, e.g., `1000g2015aug` ([#44](https://github.com/shenwei356/csvtk/issues/44))
    - `csvtk rename2`: add support for similar replacement symbols `{kv} and {nr}` in `csvtk replace`
- [csvtk v0.13.0](https://github.com/shenwei356/csvtk/releases/tag/v0.13.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.13.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.13.0)
    - new command `concat` for concatenating CSV/TSV files by rows [#38](https://github.com/shenwei356/csvtk/issues/38)
    - `csvtk`: add support for environment variables for frequently used global flags [#39](https://github.com/shenwei356/csvtk/issues/39)
        - `CSVTK_T` for flag `-t/--tabs`
        - `CSVTK_H` for flag `-H/--no-header-row`
    - `mutate2`: add support for eval expression WITHOUT column index symbol, so we can add some string constants [#37](https://github.com/shenwei356/csvtk/issues/37)
    - `pretty`: better support for files with duplicated column names
- [csvtk v0.12.0](https://github.com/shenwei356/csvtk/releases/tag/v0.12.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.12.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.12.0)
    - new command `collapse`: collapsing one field with selected fields as keys
    - `freq`: keeping original order of keys by default
    - `split`:
        - performance improvement
        - add option `-G/--out-gzip` to force gzipped output
- [csvtk v0.11.0](https://github.com/shenwei356/csvtk/releases/tag/v0.11.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.11.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.11.0)
    - add command `split` to split CSV/TSV into multiple files according to column values
    - add command `splitxlxs` to split XLSX sheet into multiple sheets according to column values
    - `csvtk`, automatically check BOM (byte-order mark) and discard it
- [csvtk v0.10.0](https://github.com/shenwei356/csvtk/releases/tag/v0.10.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.10.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.10.0)
    - add subcommand `xlsx2csv` to convert XLSX to CSV format
    - `grep`, `filter`, `filter2`: add flag `-n/--line-number` to print line-number as the first column
    - `cut`: add flag `-i/--ignore-case` to ignore case of column name
- [csvtk v0.9.1](https://github.com/shenwei356/csvtk/releases/tag/v0.9.1)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.9.1/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.9.1)
    - `csvtk replace`: fix bug when replacing with key-value pairs brought in v0.8.0
- [csvtk v0.9.0](https://github.com/shenwei356/csvtk/releases/tag/v0.9.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.9.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.9.0)
    - add subcommand `csvtk mutate2`: create new column from selected fields by **awk-like arithmetic/string expressions**
    - add new command `genautocomplete` to generate **shell autocompletion** script!
- [csvtk v0.8.0](https://github.com/shenwei356/csvtk/releases/tag/v0.8.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.8.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.8.0)
    - **new command `csvtk gather` for gathering columns into key-value pairs**.
    - `csvtk sort`: support **sorting by user-defined order**.
    - fix bug of *unselecting field*: wrongly reporting error of fields not existing.
    affected commands: `cut`, `filter`, `fitler2`, `freq`, `grep`, `inter`, `mutate`,
    `rename`, `rename2`, `replace`, `stats2`, `uniq`.
    - update help message of flag `-F/--fuzzy-fields`.
    - update help message of global flag `-t`, which overrides both `-d` and `-D`.
      If you want another delimiter for tabular input, use `-t $'\t' -D "delimiter"`.
- [csvtk v0.7.1](https://github.com/shenwei356/csvtk/releases/tag/v0.7.1)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.7.1/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.7.1)
    - `csvtk plot box` and `csvtk plot line`: fix bugs for special cases of input
    - compile with go1.8.1
- [csvtk v0.7.0](https://github.com/shenwei356/csvtk/releases/tag/v0.7.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.7.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.7.0)
    - fix bug of "stricter field checking" in v0.6.0 and v0.6.1 when using flag `-F/--fuzzy-fields`
    - `csvtk pretty` and `csvtk csv2md`: add attention that
      these commands treat the first row as a header line and require column names to be unique.
    - `csvtk stat` renamed to `csvtk stats`, old name is still available as an alias.
    - `csvtk stat2` renamed to `csvtk stats2`, old name is still available as an alias.
    - [issues/13](https://github.com/shenwei356/csvtk/issues/13) **seamless support for data with a metadata line declaring the separator used by MS Excel**.
- [csvtk v0.6.1](https://github.com/shenwei356/csvtk/releases/tag/v0.6.1)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.6.1/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.6.1)
    - `csvtk cut`: minor bug: panic when no fields given. i.e., `csvtk cut`.
All relevant commands have been fixed.
- [csvtk v0.6.0](https://github.com/shenwei356/csvtk/releases/tag/v0.6.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.6.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.6.0)
    - `csvtk grep`: **large performance improvement by discarding goroutine** (multiple threads),
      and **keeping output in order of input**.
    - Better column name checking and **stricter field checking,
      fields out of range are not ignored now**.
      Affected commands include `cut`, `filter`, `freq`, `grep`, `inter`, `mutate`,
      `rename`, `rename2`, `replace`, `stat2`, and `uniq`.
    - **New command: `csvtk filter2`, filtering rows by arithmetic/string expressions like `awk`**.
- [csvtk v0.5.0](https://github.com/shenwei356/csvtk/releases/tag/v0.5.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.5.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.5.0)
    - `csvtk cut`: delete flag `-n/--names`, move it to a new command `csvtk headers`
    - new command: `csvtk headers`
    - new command: `csvtk head`
    - new command: `csvtk sample`
- [csvtk v0.4.6](https://github.com/shenwei356/csvtk/releases/tag/v0.4.6)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.4.6/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.4.6)
    - `csvtk grep`: fix result highlight when flag `-v` is on.
- [csvtk v0.4.5](https://github.com/shenwei356/csvtk/releases/tag/v0.4.5)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.4.5/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.4.5)
    - `csvtk join`: support the 2nd or later files with entries with same ID.
- [csvtk v0.4.4](https://github.com/shenwei356/csvtk/releases/tag/v0.4.4)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.4.4/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.4.4)
    - add command `csvtk freq`: frequencies of selected fields
    - add lots of examples in [usage page](http://bioinf.shenwei.me/csvtk/usage/)
- [csvtk v0.4.3](https://github.com/shenwei356/csvtk/releases/tag/v0.4.3)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.4.3/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.4.3)
    - improvement to the user experience: flag `-n` is not required anymore when flag `-H` is set in `csvtk mutate`
- [csvtk v0.4.2](https://github.com/shenwei356/csvtk/releases/tag/v0.4.2)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.4.2/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.4.2)
    - fix highlight bug of `csvtk grep`: if the pattern matches multiple parts,
    the text will be wrongly edited.
    - changes: disable highlight when pattern file given.
    - change the default output of all plotting commands to STDOUT; now you can
    pipe the image to the "display" command of ImageMagick.
- [csvtk v0.4.1](https://github.com/shenwei356/csvtk/releases/tag/v0.4.1)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.4.1/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.4.1)
    - Nothing changed. Just fix the links due to inappropriate deployment of v0.4.0
- [csvtk v0.4.0](https://github.com/shenwei356/csvtk/releases/tag/v0.4.0)
[![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.4.0/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.4.0)
    - add flag for `csvtk replace`: `-K` (`--keep-key`) keep the key as value when
    no value is found for the key. This was enabled by default in previous versions.
- [csvtk v0.3.9](https://github.com/shenwei356/csvtk/releases/tag/v0.3.9)
  [![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.3.9/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.4.0)
    - fix bug: header row incomplete in `csvtk sort` result
- [csvtk v0.3.8.1](https://github.com/shenwei356/csvtk/releases/tag/v0.3.8.1)
  [![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.3.8.1/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.3.8.1)
    - fix bug of flag parsing library [pflag](https://github.com/spf13/pflag),
    [detail](https://github.com/spf13/pflag/pull/98).
    The bug affected `csvtk grep -r -p`: when the value of `-p` contains "[" and "]"
    at the beginning or end, they are parsed incorrectly.
- [csvtk v0.3.8](https://github.com/shenwei356/csvtk/releases/tag/v0.3.8)
  [![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.3.8/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.3.8)
    - new feature: `csvtk cut` supports ordered fields output. e.g., `csvtk cut -f 2,1`
      outputs the 2nd column in front of the 1st column.
    - new commands: `csvtk plot` can plot three types of plots by subcommands:
        - `csvtk plot hist`: histogram
        - `csvtk plot box`: boxplot
        - `csvtk plot line`: line plot and scatter plot
- [csvtk v0.3.7](https://github.com/shenwei356/csvtk/releases/tag/v0.3.7)
  [![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.3.7/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.3.7)
    - fix a serious bug of using negative field of column name, e.g. `-f "-id"`
- [csvtk v0.3.6](https://github.com/shenwei356/csvtk/releases/tag/v0.3.6)
  [![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.3.6/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.3.6)
    - `csvtk replace` supports replacement symbols `{nr}` (record number)
      and `{kv}` (corresponding value of the key ($1) by key-value file)
- [csvtk v0.3.5.2](https://github.com/shenwei356/csvtk/releases/tag/v0.5.2)
  [![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.3.5.2/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.3.5.2)
    - add flag `--fill` for `csvtk join`, so we can fill the unmatched data
    - fix typo
- [csvtk v0.3.5.1](https://github.com/shenwei356/csvtk/releases/tag/v0.3.5.1)
  [![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.3.5.1/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.3.5.1)
    - fix minor bug of reading lines ending with `\r\n` from a dependency package
- [csvtk v0.3.5](https://github.com/shenwei356/csvtk/releases/tag/v0.3.5)
  [![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.3.5/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.3.5)
    - fix minor bug of `csv2md`
    - add subcommand `version` which could check for updates
- [csvtk v0.3.4](https://github.com/shenwei356/csvtk/releases/tag/v0.3.4)
  [![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.3.4/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.3.4)
    - fix bug of `csvtk replace` that incorrectly edited the header row.
- [csvtk v0.3.3](https://github.com/shenwei356/csvtk/releases/tag/v0.3.3)
  [![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.3.3/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.3.3)
    - fix bug of `csvtk grep -t -P`
- [csvtk v0.3.2](https://github.com/shenwei356/csvtk/releases/tag/v0.3.2)
  [![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.3.2/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.3.2)
    - fix bug of `inter`
- [csvtk v0.3.1](https://github.com/shenwei356/csvtk/releases/tag/v0.3.1)
  [![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.3.1/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.3.1)
    - add support for searching multiple fields for `grep`
- [csvtk v0.3](https://github.com/shenwei356/csvtk/releases/tag/v0.3)
  [![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.3/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.3)
    - add subcommand `csv2md`
- [csvtk v0.2.9](https://github.com/shenwei356/csvtk/releases/tag/v0.2.9)
  [![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.2.9/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.2.9)
    - add more flags to subcommand `pretty`
    - fix bug of `csvtk cut -n`
    - add subcommand `filter`
- [csvtk v0.2.8](https://github.com/shenwei356/csvtk/releases/tag/v0.2.8)
  [![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.2.8/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.2.8)
    - add subcommand `pretty` -- convert CSV to readable aligned table
- [csvtk v0.2.7](https://github.com/shenwei356/csvtk/releases/tag/v0.2.7)
  [![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.2.7/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.2.7)
    - fix highlighting failures in Windows
- [csvtk v0.2.6](https://github.com/shenwei356/csvtk/releases/tag/v0.2.6)
  [![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.2.6/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.2.6)
    - fix one error message of `grep`
    - highlight matched fields in result of `grep`
- [csvtk v0.2.5](https://github.com/shenwei356/csvtk/releases/tag/v0.2.5)
  [![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.2.5/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.2.5)
    - fix bug of `stat` that failed to handle files with a header row
    - add subcommand `stat2` - summary of selected number fields
    - make the output of `stat` prettier
- [csvtk v0.2.4](https://github.com/shenwei356/csvtk/releases/tag/v0.2.4)
  [![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.2.4/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.2.4)
    - fix bug of handling comment lines
    - add some notes before using csvtk
- [csvtk v0.2.3](https://github.com/shenwei356/csvtk/releases/tag/v0.2.3)
  [![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.2.3/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.2.3)
    - add flag `--colnames` to `cut`
    - flag `-f` (`--fields`) of `join` supports single value now
- [csvtk v0.2.2](https://github.com/shenwei356/csvtk/releases/tag/v0.2.2)
  [![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.2.2/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.2.2)
    - add flag `--keep-unmathed` to `join`
- [csvtk v0.2](https://github.com/shenwei356/csvtk/releases/tag/v0.2)
  [![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.2/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.2)
    - finish most functions
- [csvtk v0.2.1](https://github.com/shenwei356/csvtk/releases/tag/v0.2.1)
  [![Github Releases (by Release)](https://img.shields.io/github/downloads/shenwei356/csvtk/v0.2.1/total.svg)](https://github.com/shenwei356/csvtk/releases/tag/v0.2.1)
    - fix bug of `mutate`


<div id="disqus_thread"></div>
<script>
/**
* RECOMMENDED CONFIGURATION VARIABLES: EDIT AND UNCOMMENT THE SECTION BELOW TO INSERT DYNAMIC VALUES FROM YOUR PLATFORM OR CMS.
* LEARN WHY DEFINING THESE VARIABLES IS IMPORTANT: https://disqus.com/admin/universalcode/#configuration-variables
*/
/*
var disqus_config = function () {
this.page.url = PAGE_URL; // Replace PAGE_URL with your page's canonical URL variable
this.page.identifier = PAGE_IDENTIFIER; // Replace PAGE_IDENTIFIER with your page's unique identifier variable
};
*/
(function() { // DON'T EDIT BELOW THIS LINE
var d = document, s = d.createElement('script');

s.src = '//csvtk.disqus.com/embed.js';

s.setAttribute('data-timestamp', +new Date());
(d.head || d.body).appendChild(s);
})();
</script>
<noscript>Please enable JavaScript to view the <a href="https://disqus.com/?ref_noscript" rel="nofollow">comments powered by Disqus.</a></noscript>

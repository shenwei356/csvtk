// Copyright © 2016-2023 Wei Shen <shenwei356@gmail.com>
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to deal
// in the Software without restriction, including without limitation the rights
// to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
// copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in
// all copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
// OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
// THE SOFTWARE.

package cmd

import (
	"fmt"
	"os"
	"runtime"

	"github.com/spf13/cobra"
)

// RootCmd represents the base command when called without any subcommands
var RootCmd = &cobra.Command{
	Use:   "csvtk",
	Short: "A cross-platform, efficient and practical CSV/TSV toolkit",
	Long: fmt.Sprintf(`csvtk -- a cross-platform, efficient and practical CSV/TSV toolkit

Version: %s

Author: Wei Shen <shenwei356@gmail.com>

Documentation: http://shenwei356.github.io/csvtk
Source code  : https://github.com/shenwei356/csvtk

Attention:

  1. By default, csvtk assumes input files have a header row. If not, enable flag "-H".
  2. By default, csvtk handles CSV files. Use flag "-t" for tab-delimited files.
  3. Column names should be unique.
  4. By default, lines starting with "#" are ignored. If the header row
     starts with "#", set flag "-C" to another uncommon symbol, e.g. '$'.
  5. Within a field selection, use either column numbers or column names.
     Selecting columns by name overrides "-H" and emits a warning (unless --quiet).
     Field lists use CSV quoting even for TSV input. In a shell, -f '"a,b",c'
     selects two columns named a,b and c. Double any embedded double quote.
     For exclusions, include the minus sign inside the quotes, e.g., -f '"-a,b"'.
     In filter2, mutate2 and mutate3 expressions, use ${a,b}.
     With "-F/--fuzzy-fields", only "*" is a wildcard. All other characters
     in the field pattern match literally. The wildcard also matches line breaks.
  6. The CSV parser requires all lines to have the same number of fields/columns.
     - Even lines containing only spaces will cause an error.
       Use '-I/--ignore-illegal-row' to skip these lines if necessary.
     - Blank lines between records are skipped by default. Use "-Y/--keep-blank-lines"
       to read them as empty records after detecting a single input column.
       Single-column output uses "" for empty fields so they can be read back.
       CSV output quotes records starting with the active comment marker.
     - Use '-E/--ignore-empty-row' to skip records whose fields are all empty.
       Skipped records do not determine the expected number of columns.
       File I/O and decompression errors are not skipped.
     You can also use "csvtk fix" to fix files with different numbers of columns in rows.
  7. If double-quotes exist in fields not enclosed with double-quotes, e.g.,
         x,a "b" c,1
     It would report an error:
         bare " in non-quoted-field.
     Please switch on the flag "-l" or use "csvtk fix-quotes" to fix it.
  8. If some fields have a double-quote only at the beginning or end, e.g.,
         x,d "e","a" b c,1
     It would report an error:
         extraneous or missing " in quoted-field
     Please use "csvtk fix-quotes" to fix it, and use "csvtk del-quotes" to reset to the
     original format as needed.
  9. csvtk writes gzip files very fast, much faster than the multi-threaded pigz;
     therefore there's no need to pipe the result to gzip/pigz.
     csvtk also supports reading and writing xz (.xz), zstd (.zst) and Bzip2 (.bz2) formats.
 10. Fewer than half of the subcommands support >1 file.
     With -X, listed files are appended to explicitly supplied inputs, including "-".
 11. Output paths must differ from all input files, including file lists and
     auxiliary files. Symbolic and hard links are checked.
 12. Output write and compression errors cause a nonzero exit status.
     Regular output files are written to temporary files in the same directory
     and published only on success, even with --immediate-output. This requires
     directory write access and space for both old and new contents.
     Streams and new split files can contain partial results on error.
 13. Use --immediate-output to flush each output record or raw chunk in a pipeline.
     Commands may still buffer input for sorting, grouping, or formatting;
     compression may also buffer data.

Environment variables for frequently used global flags:

  - "CSVTK_T" for flag "-t/--tabs"
  - "CSVTK_H" for flag "-H/--no-header-row"
  - "CSVTK_QUIET" for flag "--quiet"

You can also create a symbolic link named "tsvtk" to csvtk, or simply create a copy
of the executable called "tsvtk". When invoked as "tsvtk", csvtk will automatically
enable the "-t/--tabs" flag.

`, VERSION),

	PersistentPostRun: func(cmd *cobra.Command, args []string) { checkError(outputFiles.Commit()) },

	Run: func(cmd *cobra.Command, args []string) {
		if getFlagBool(cmd, "version") {
			fmt.Printf("csvtk v%s\n", VERSION)
			os.Exit(0)
		} else {
			cmd.Help()
		}
	},
}

// Execute adds all child commands to the root command sets flags appropriately.
// This is called by main.main(). It only needs to happen once to the rootCmd.
func Execute() {
	if err := RootCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(-1)
	}
}

func init() {
	RootCmd.AddGroup(
		&cobra.Group{
			ID:    "info",
			Title: "Commands for Information:",
		},
		&cobra.Group{
			ID:    "format",
			Title: "Format Conversion:",
		},
		&cobra.Group{
			ID:    "set",
			Title: "Commands for Set Operations:",
		},
		&cobra.Group{
			ID:    "edit",
			Title: "Commands for Editing:",
		},
		&cobra.Group{
			ID:    "transform",
			Title: "Commands for Data Transformation:",
		},
		&cobra.Group{
			ID:    "order",
			Title: "Commands for Ordering:",
		},
		&cobra.Group{
			ID:    "plot",
			Title: "Commands for Plotting:",
		},
		&cobra.Group{
			ID:    "misc",
			Title: "Commands for Miscellaneous Functions:",
		},
	)

	defaultThreads := runtime.NumCPU()
	if defaultThreads > 4 {
		defaultThreads = 4
	}
	RootCmd.PersistentFlags().IntP("num-cpus", "j", defaultThreads, `number of CPUs to use`)

	RootCmd.PersistentFlags().BoolP("quiet", "", false, "be quiet and do not show extra information and warnings")

	RootCmd.PersistentFlags().StringP("delimiter", "d", ",", `input CSV delimiter (one Unicode character)`)
	RootCmd.PersistentFlags().StringP("out-delimiter", "D", ",", `output CSV delimiter (one Unicode character), e.g., -D $'\t' for tab`)
	// RootCmd.PersistentFlags().StringP("quote-char", "q", `"`, `character used to quote strings in the input CSV file`)
	RootCmd.PersistentFlags().StringP("comment-char", "C", `#`, "line comment marker (one Unicode character). An empty value disables comments. "+
		`If your header row starts with '#', set "-C" to another uncommon symbol, e.g. '$'`)
	RootCmd.PersistentFlags().BoolP("lazy-quotes", "l", false, `if given, a quote may appear in an unquoted field and a non-doubled quote may appear in a quoted field`)

	RootCmd.PersistentFlags().BoolP("tabs", "t", false, `specifies that the input CSV file is delimited with tabs. Overrides "-d"`)
	RootCmd.PersistentFlags().BoolP("out-tabs", "T", false, `specifies that the output is delimited with tabs. Overrides "-D"`)
	RootCmd.PersistentFlags().BoolP("no-header-row", "H", false, `specifies that the input CSV file does not have a header row`)
	RootCmd.PersistentFlags().BoolP("delete-header", "U", false, `do not output the header row`)
	RootCmd.PersistentFlags().StringP("out-file", "o", "-", `output file ("-" for stdout, suffix .gz for gzipped output)`)
	RootCmd.PersistentFlags().BoolP("quote-all", "", false, `quote all output fields, even when not necessary`)
	RootCmd.PersistentFlags().Bool("immediate-output", false, "flush output after each record or chunk")

	RootCmd.PersistentFlags().BoolP("show-row-number", "Z", false, `prepend row numbers, skipping the header. Supported by concat, csv2tab, csv2xlsx, cut, del-quotes, filter, filter2, grep, head, paste, pretty, sample and tab2csv`)

	RootCmd.PersistentFlags().BoolP("ignore-empty-row", "E", false, `ignore empty rows`)
	RootCmd.PersistentFlags().BoolP("keep-blank-lines", "Y", false, "read blank lines as empty records after detecting a single input column")
	RootCmd.PersistentFlags().BoolP("ignore-illegal-row", "I", false, `ignore illegal rows. You can also use 'csvtk fix' to fix files with different numbers of columns in rows`)
	RootCmd.PersistentFlags().StringP("infile-list", "X", "", "append input paths from a plain or compressed file (one path per line, - for stdin)")

	RootCmd.PersistentFlags().BoolP("version", "V", false, "print version information")

	RootCmd.CompletionOptions.DisableDefaultCmd = true
	RootCmd.SetHelpCommand(&cobra.Command{Hidden: true})
	RootCmd.SetUsageTemplate(usageTemplate(""))
}

func usageTemplate(s string) string {
	return fmt.Sprintf(`Usage:{{if .Runnable}}
  {{.UseLine}}{{end}}{{if .HasAvailableSubCommands}}
  {{.CommandPath}} [command]{{end}} %s{{if gt (len .Aliases) 0}}

Aliases:
  {{.NameAndAliases}}{{end}}{{if .HasExample}}

Examples:
{{.Example}}{{end}}{{if .HasAvailableSubCommands}}{{$cmds := .Commands}}{{if eq (len .Groups) 0}}

Available Commands:{{range $cmds}}{{if (or .IsAvailableCommand (eq .Name "help"))}}
  {{rpad .Name .NamePadding }} {{.Short}}{{end}}{{end}}{{else}}{{range $group := .Groups}}

{{.Title}}{{range $cmds}}{{if (and (eq .GroupID $group.ID) (or .IsAvailableCommand (eq .Name "help")))}}
  {{rpad .Name .NamePadding }} {{.Short}}{{end}}{{end}}{{end}}{{if not .AllChildCommandsHaveGroup}}

Additional Commands:{{range $cmds}}{{if (and (eq .GroupID "") (or .IsAvailableCommand (eq .Name "help")))}}
  {{rpad .Name .NamePadding }} {{.Short}}{{end}}{{end}}{{end}}{{end}}{{end}}{{if .HasAvailableLocalFlags}}

Flags:
{{.LocalFlags.FlagUsagesWrapped 110 | trimTrailingWhitespaces}}{{end}}{{if .HasAvailableInheritedFlags}}

Global Flags:
{{.InheritedFlags.FlagUsagesWrapped 110 | trimTrailingWhitespaces}}{{end}}{{if .HasHelpSubCommands}}

Additional help topics:{{range .Commands}}{{if .IsAdditionalHelpTopicCommand}}
  {{rpad .CommandPath .CommandPathPadding}} {{.Short}}{{end}}{{end}}{{end}}{{if .HasAvailableSubCommands}}

Use "{{.CommandPath}} [command] --help" for more information about a command.{{end}}
`, s)
}

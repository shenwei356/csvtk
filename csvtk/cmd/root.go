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
Documentation: https://bioinf.shenwei.me/csvtk/
Source code: https://github.com/shenwei356/csvtk

Input defaults to comma-separated records with a header. Use -t for TSV,
-H for headerless input, and -C "" to read lines starting with # as data.
With -t, table output defaults to tabs. Use tab2csv for comma-separated output.
Use -I to skip malformed records, -E to skip all-empty records, and -Y to
retain blank lines after detecting single-column input.

Most field lists take 1-based indices or column names. Selecting by name
usually overrides -H. Field lists use CSV quoting even in TSV mode:
-f '"a,b",c' selects the columns a,b and c. To select a name with a line
break, use Bash $'...' to expand \n and keep the CSV double quotes.
  csvtk cut -f $'"column\ntwo"' testdata/with-new-line.csv
With -F, * is the only wildcard and also matches line breaks.

Use -X to append paths from a plain or compressed file list. CSV/TSV
readers detect gzip, xz, zstd, bzip2 and LZ4 by content. Table output
uses the filename suffix to select compression.

Use --immediate-output to flush each output record or chunk in a pipeline.
Sorting, grouping, formatting and compression may still buffer data.
With -o, regular output files are created or replaced after success.
Streams and new split files may contain partial output after an error.

Set CSVTK_T=1, CSVTK_H=1 or CSVTK_QUIET=1 to enable -t, -H or --quiet.
Invoking the executable as tsvtk also enables -t.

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

	RootCmd.PersistentFlags().BoolP("quiet", "", false, "suppress warnings and informational messages")

	RootCmd.PersistentFlags().StringP("delimiter", "d", ",", `input CSV delimiter (one Unicode character)`)
	RootCmd.PersistentFlags().StringP("out-delimiter", "D", ",", `output CSV delimiter (one Unicode character)`)
	// RootCmd.PersistentFlags().StringP("quote-char", "q", `"`, `character used to quote strings in the input CSV file`)
	RootCmd.PersistentFlags().StringP("comment-char", "C", `#`, "line comment marker (one Unicode character, empty to disable)")
	RootCmd.PersistentFlags().BoolP("lazy-quotes", "l", false, `if given, a quote may appear in an unquoted field and a non-doubled quote may appear in a quoted field`)

	RootCmd.PersistentFlags().BoolP("tabs", "t", false, `use tabs as the input delimiter (overrides -d)`)
	RootCmd.PersistentFlags().BoolP("out-tabs", "T", false, `use tabs as the output delimiter (overrides -D)`)
	RootCmd.PersistentFlags().BoolP("no-header-row", "H", false, `read input without a header`)
	RootCmd.PersistentFlags().BoolP("delete-header", "U", false, `do not output the header row`)
	RootCmd.PersistentFlags().StringP("out-file", "o", "-", `output file ("-" for stdout, suffix .gz for gzipped output)`)
	RootCmd.PersistentFlags().BoolP("quote-all", "", false, `quote all output fields, even when not necessary`)
	RootCmd.PersistentFlags().Bool("immediate-output", false, "flush output after each record or chunk")

	RootCmd.PersistentFlags().BoolP("show-row-number", "Z", false, `prepend row numbers, skipping the header. Supported by concat, csv2tab, csv2xlsx, cut, del-quotes, filter, filter2, grep, head, paste, pretty, sample and tab2csv`)

	RootCmd.PersistentFlags().BoolP("ignore-empty-row", "E", false, `skip records whose fields are all empty`)
	RootCmd.PersistentFlags().BoolP("keep-blank-lines", "Y", false, "read blank lines as empty records after detecting a single input column")
	RootCmd.PersistentFlags().BoolP("ignore-illegal-row", "I", false, `skip malformed CSV/TSV records`)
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

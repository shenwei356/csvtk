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
	"errors"
	"fmt"
	"io"
	"os"

	homedir "github.com/mitchellh/go-homedir"
	"github.com/spf13/cobra"
)

// genautocompleteCmd represents the fq2fa command
var genautocompleteCmd = &cobra.Command{
	Use:   "genautocomplete",
	Short: "generate a shell autocompletion script (bash|zsh|fish|powershell)",
	Long: `generate a shell autocompletion script

Supported shells: bash|zsh|fish|powershell

Bash:

    # generate shell completion
    csvtk genautocomplete --shell bash

    # configure if not already done.
    # install bash-completion if the "complete" command is not found.
    echo "for bcfile in ~/.bash_completion.d/* ; do source \$bcfile; done" >> ~/.bash_completion
    echo "source ~/.bash_completion" >> ~/.bashrc

Zsh:

    # generate shell completion
    csvtk genautocomplete --shell zsh --file ~/.zfunc/_csvtk

    # configure if not already done
    echo 'fpath=( ~/.zfunc "${fpath[@]}" )' >> ~/.zshrc
    echo "autoload -U compinit; compinit" >> ~/.zshrc

fish:

    csvtk genautocomplete --shell fish --file ~/.config/fish/completions/csvtk.fish

`,
	Run: func(cmd *cobra.Command, args []string) {
		outfile := getFlagString(cmd, "file")
		shell := getFlagString(cmd, "shell")

		var generate func(io.Writer) error
		switch shell {
		case "bash":
			generate = cmd.Root().GenBashCompletion
		case "zsh":
			generate = cmd.Root().GenZshCompletion
		case "fish":
			generate = func(w io.Writer) error { return cmd.Root().GenFishCompletion(w, true) }
		case "powershell":
			generate = cmd.Root().GenPowerShellCompletion
		default:
			checkError(fmt.Errorf("unsupported shell: %s", shell))
		}
		if outfile == "-" {
			outfile = "./-" // --file takes a filename, including a literal hyphen.
		}
		checkError(makeOutputParent(outfile, 0744))
		out, err := os.Create(outputPath(outfile))
		checkError(err)
		checkError(errors.Join(generate(out), out.Close()))
		checkError(outputFiles.CommitFile(outfile))

		log.Infof("%s completion file for csvtk saved to %s", shell, outfile)
	},
}

func init() {
	RootCmd.AddCommand(genautocompleteCmd)
	defaultCompletionFile, err := homedir.Expand("~/.bash_completion.d/csvtk.sh")
	checkError(err)
	genautocompleteCmd.Flags().StringP("file", "", defaultCompletionFile, "autocompletion file")
	genautocompleteCmd.Flags().StringP("shell", "", "bash", "autocompletion type (bash|zsh|fish|powershell)")
}

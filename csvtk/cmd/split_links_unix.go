//go:build unix

package cmd

import (
	"os"
	"syscall"
)

// Check link counts without retaining an identity for every output chunk.
func splitHasHardlinks(_ string, info os.FileInfo) (bool, error) {
	return info.Sys().(*syscall.Stat_t).Nlink > 1, nil
}

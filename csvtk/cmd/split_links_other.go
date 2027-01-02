//go:build !unix && !windows

package cmd

import "os"

// Other targets have no portable link count in FileInfo.
func splitHasHardlinks(_ string, _ os.FileInfo) (bool, error) { return false, nil }

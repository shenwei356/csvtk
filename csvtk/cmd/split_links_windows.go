package cmd

import (
	"os"
	"syscall"
)

// Windows FileInfo does not expose the link count.
func splitHasHardlinks(path string, _ os.FileInfo) bool {
	file, err := os.Open(path)
	checkError(err)
	var info syscall.ByHandleFileInformation
	err = syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &info)
	file.Close()
	checkError(err)
	return info.NumberOfLinks > 1
}

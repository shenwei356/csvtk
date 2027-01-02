package cmd

import (
	"os"
	"syscall"
)

// Windows FileInfo does not expose the link count.
func splitHasHardlinks(path string, _ os.FileInfo) (bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return false, err
	}
	var info syscall.ByHandleFileInformation
	err = syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &info)
	closeErr := file.Close()
	if err != nil {
		return false, err
	}
	return info.NumberOfLinks > 1, closeErr
}

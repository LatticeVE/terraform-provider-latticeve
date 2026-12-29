//go:build !unix

package main

import "os"

func openImageFileNoFollow(path string) (*os.File, error) {
	return os.Open(path)
}

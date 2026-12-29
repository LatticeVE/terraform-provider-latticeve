//go:build unix

package main

import (
	"path/filepath"
	"syscall"
	"testing"
)

func TestOpenTemplateImageFileRejectsFIFOImmediately(t *testing.T) {
	root := t.TempDir()
	fifo := filepath.Join(root, "pipe.raw")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatalf("mkfifo: %v", err)
	}
	if _, _, _, err := openTemplateImageFileInDir(fifo, root, 1024); err == nil {
		t.Fatal("expected FIFO to be rejected")
	}
}

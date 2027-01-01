package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func findTFBinary() (string, error) {
	if path, err := exec.LookPath("tofu"); err == nil {
		return path, nil
	}
	if path, err := exec.LookPath("terraform"); err == nil {
		return path, nil
	}
	return "", fmt.Errorf("neither tofu nor terraform found in PATH")
}

func copyDirFiles(srcDir, dstDir string) error {
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		return err
	}
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if !strings.HasSuffix(entry.Name(), ".tf") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(srcDir, entry.Name()))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dstDir, entry.Name()), data, 0o600); err != nil {
			return err
		}
	}
	return nil
}

func TestValidateExampleScenarios(t *testing.T) {
	tfBin, err := findTFBinary()
	if err != nil {
		t.Skip(err.Error())
	}

	// Verify formatting across all examples.
	fmtCmd := exec.Command(tfBin, "fmt", "-check", "-recursive", "examples")
	if out, err := fmtCmd.CombinedOutput(); err != nil {
		t.Fatalf("%s fmt -check -recursive examples failed: %v\n%s", filepath.Base(tfBin), err, string(out))
	}

	// Build provider binary once into temp dir for dev_overrides.
	tmpRoot := t.TempDir()
	binDir := filepath.Join(tmpRoot, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("mkdir binDir: %v", err)
	}
	providerBin := filepath.Join(binDir, "terraform-provider-latticeve")
	buildCmd := exec.Command("go", "build", "-o", providerBin, ".")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build provider failed: %v\n%s", err, string(out))
	}

	tfrcPath := filepath.Join(tmpRoot, "dev.tfrc")
	tfrc := fmt.Sprintf(`provider_installation {
  dev_overrides {
    "registry.opentofu.org/latticeve/latticeve" = %q
    "latticeve/latticeve" = %q
  }
  direct {}
}
`, binDir, binDir)
	if err := os.WriteFile(tfrcPath, []byte(tfrc), 0o600); err != nil {
		t.Fatalf("write dev.tfrc: %v", err)
	}

	dirs := []string{
		filepath.Join("examples", "basic"),
		filepath.Join("examples", "k3s"),
	}
	scenarioEntries, err := os.ReadDir(filepath.Join("examples", "scenarios"))
	if err != nil {
		t.Fatalf("read examples/scenarios: %v", err)
	}
	for _, entry := range scenarioEntries {
		if entry.IsDir() {
			dirs = append(dirs, filepath.Join("examples", "scenarios", entry.Name()))
		}
	}

	env := append(os.Environ(), "TF_CLI_CONFIG_FILE="+tfrcPath)
	for _, dir := range dirs {
		t.Run(filepath.ToSlash(dir), func(t *testing.T) {
			workDir := filepath.Join(tmpRoot, strings.ReplaceAll(dir, string(filepath.Separator), "_"))
			if err := copyDirFiles(dir, workDir); err != nil {
				t.Fatalf("copy %s: %v", dir, err)
			}
			cmd := exec.Command(tfBin, "validate", "-no-color")
			cmd.Dir = workDir
			cmd.Env = env
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%s validate failed in %s: %v\n%s", filepath.Base(tfBin), dir, err, string(out))
			}
		})
	}
}

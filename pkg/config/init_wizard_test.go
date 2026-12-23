package config

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/milselarch/zrok-startup-bot/pkg/constants"
)

func TestRunInitWizardWritesConfig(t *testing.T) {
	root := t.TempDir()
	outputPath := filepath.Join(root, "nested", "deeper", constants.ConfigPath)

	writeErr := RunInitWizard(InitWizardOptions{
		In:         strings.NewReader("123:abc\n42\n"),
		Out:        io.Discard,
		OutputPath: outputPath,
	})
	if writeErr != nil {
		t.Fatalf("unexpected error: %v", writeErr)
	}

	fileInfo, statErr := os.Stat(outputPath)
	if statErr != nil {
		t.Fatalf("expected %s to be created: %v", outputPath, statErr)
	}
	// the file holds the bot secret, so it must not be world readable
	if permissions := fileInfo.Mode().Perm(); permissions != 0o600 {
		t.Errorf("permissions = %o, want 600", permissions)
	}

	contents, readErr := os.ReadFile(outputPath)
	if readErr != nil {
		t.Fatalf("read %s: %v", outputPath, readErr)
	}
	for _, expected := range []string{"telegram_bot_secret: 123:abc", "42"} {
		if !strings.Contains(string(contents), expected) {
			t.Errorf("config %q should contain %q", contents, expected)
		}
	}

	// a second init must not clobber the file without --force
	overwriteErr := RunInitWizard(InitWizardOptions{
		In:         strings.NewReader("456:def\n\n"),
		Out:        io.Discard,
		OutputPath: outputPath,
	})
	if overwriteErr == nil {
		t.Error("expected an error when the config already exists")
	}
	if !strings.Contains(overwriteErr.Error(), "--force") {
		t.Errorf("error %q should mention --force", overwriteErr)
	}
}

func TestRunInitWizardDryRunCreatesNothing(t *testing.T) {
	root := t.TempDir()
	outputPath := filepath.Join(root, "nested", constants.ConfigPath)

	var out strings.Builder
	dryRunErr := RunInitWizard(InitWizardOptions{
		In:         strings.NewReader("123:abc\n\n"),
		Out:        &out,
		DryRun:     true,
		OutputPath: outputPath,
	})
	if dryRunErr != nil {
		t.Fatalf("unexpected error: %v", dryRunErr)
	}
	if !strings.Contains(out.String(), "dry run") {
		t.Errorf("output %q should mention the dry run", out.String())
	}
	if _, statErr := os.Stat(filepath.Dir(outputPath)); !os.IsNotExist(statErr) {
		t.Errorf("%s should not be created by a dry run", filepath.Dir(outputPath))
	}
}

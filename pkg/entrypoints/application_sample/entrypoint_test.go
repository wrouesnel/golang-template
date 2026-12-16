package application_sample_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wrouesnel/ctxstdio"
	"github.com/wrouesnel/golang-template/pkg/entrypoints/application_sample"
	"github.com/wrouesnel/golang-template/version"
)

// runEntrypoint invokes the entrypoint as though from the command line and captures its output.
func runEntrypoint(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	stdOut, stdErr := new(bytes.Buffer), new(bytes.Buffer)
	ctx := ctxstdio.Set(context.Background(), stdOut, stdErr, os.Stdin)
	exitCode := application_sample.Entrypoint(ctx, args)
	return exitCode, stdOut.String(), stdErr.String()
}

// writeConfig writes a config file to a temporary directory and returns its path.
func writeConfig(t *testing.T, content string) string {
	t.Helper()
	configPath := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(configPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return configPath
}

func TestVersion(t *testing.T) {
	exitCode, stdOut, _ := runEntrypoint(t, "--version")
	if exitCode != 0 {
		t.Fatalf("exit code: got %d, want 0", exitCode)
	}
	if !strings.Contains(stdOut, version.Version) {
		t.Errorf("stdout %q does not contain version %q", stdOut, version.Version)
	}
}

func TestRun(t *testing.T) {
	configPath := writeConfig(t, "{}\n")
	if exitCode, _, _ := runEntrypoint(t, "--config-file", configPath); exitCode != 0 {
		t.Fatalf("exit code: got %d, want 0", exitCode)
	}
}

func TestMissingConfigFileFails(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "missing.yml")
	if exitCode, _, _ := runEntrypoint(t, "--config-file", configPath); exitCode != 1 {
		t.Fatalf("exit code: got %d, want 1", exitCode)
	}
}

func TestInvalidFlagFails(t *testing.T) {
	exitCode, _, stdErr := runEntrypoint(t, "--no-such-flag")
	if exitCode == 0 {
		t.Fatal("exit code: got 0, want non-zero")
	}
	if !strings.Contains(stdErr, "no-such-flag") {
		t.Errorf("stderr %q does not mention the bad flag", stdErr)
	}
}

func TestConfigFileFromEnvironment(t *testing.T) {
	envName := application_sample.EnvPrefix() + "_CONFIG_FILE"
	if strings.ContainsAny(envName, "-.") {
		t.Fatalf("environment variable %q can't be set from a shell", envName)
	}
	t.Setenv(envName, filepath.Join(t.TempDir(), "missing.yml"))
	if exitCode, _, _ := runEntrypoint(t); exitCode != 1 {
		t.Fatalf("exit code with %s naming a missing file: got %d, want 1", envName, exitCode)
	}
	t.Setenv(envName, writeConfig(t, "{}\n"))
	if exitCode, _, _ := runEntrypoint(t); exitCode != 0 {
		t.Fatalf("exit code with %s naming a config file: got %d, want 0", envName, exitCode)
	}
}

func TestVersionNotReadFromEnvironment(t *testing.T) {
	t.Setenv(application_sample.EnvPrefix()+"_VERSION", "true")
	configPath := writeConfig(t, "{}\n")
	exitCode, stdOut, _ := runEntrypoint(t, "--config-file", configPath)
	if exitCode != 0 || strings.Contains(stdOut, version.Version) {
		t.Fatalf("setting %s_VERSION printed the version: exit %d, stdout %q", application_sample.EnvPrefix(), exitCode, stdOut)
	}
}

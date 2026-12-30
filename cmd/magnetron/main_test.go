package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Run the real CLI entry point in a subprocess, since several actions call
// log.Fatal on invalid files and therefore cannot be tested in-process.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "--magnetron-cli" {
		os.Args = append([]string{"magnetron"}, os.Args[2:]...)
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func runCLI(t *testing.T, args ...string) (string, error) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, append([]string{"--magnetron-cli"}, args...)...)
	output, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("CLI timed out: %v\n%s", args, output)
	}
	return string(output), err
}

func expectCLI(t *testing.T, want string, args ...string) {
	t.Helper()
	output, err := runCLI(t, args...)
	if err != nil || !strings.Contains(output, want) {
		t.Fatalf("CLI %v: got err=%v, output=%q; want successful output containing %q", args, err, output, want)
	}
}

func TestConfigPathEnvironment(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config with spaces.yml")
	t.Setenv("MAGNETRON_CONFIG_FILE", configPath)
	expectCLI(t, configPath, "config", "init")
	expectCLI(t, "Validated configuration", "config", "validate")
	expectCLI(t, "ClientHost:", "config", "show")
	if _, err := os.Stat(configPath); err != nil {
		t.Fatal(err)
	}
}

func TestPasswordPathEnvironment(t *testing.T) {
	dir := t.TempDir()
	passwordPath := filepath.Join(dir, "passwords with spaces.yml")
	t.Setenv("MAGNETRON_PASSWORD_FILE", passwordPath)
	expectCLI(t, passwordPath, "password", "init")
	expectCLI(t, "Validated password configuration", "password", "validate")
	if _, err := os.Stat(passwordPath); err != nil {
		t.Fatal(err)
	}

	// A missing file proves that check uses the environment-selected path
	// before its interactive password prompt.
	missing := filepath.Join(dir, "missing.yml")
	t.Setenv("MAGNETRON_PASSWORD_FILE", missing)
	output, err := runCLI(t, "password", "check")
	if err == nil || !strings.Contains(output, missing) {
		t.Fatalf("password check: err=%v, output=%q; want missing file error for %s", err, output, missing)
	}
}

func TestExplicitPathPrecedesEnvironment(t *testing.T) {
	dir := t.TempDir()
	for _, mode := range []struct {
		command string
		env     string
		valid   string
	}{
		{"config", "MAGNETRON_CONFIG_FILE", "Validated configuration"},
		{"password", "MAGNETRON_PASSWORD_FILE", "Validated password configuration"},
	} {
		t.Run(mode.command, func(t *testing.T) {
			envPath := filepath.Join(dir, mode.command+"-env.yml")
			explicitPath := filepath.Join(dir, mode.command+"-explicit.yml")
			t.Setenv(mode.env, envPath)
			expectCLI(t, explicitPath, mode.command, "init", explicitPath)
			expectCLI(t, mode.valid, mode.command, "validate", explicitPath)
			if _, err := os.Stat(envPath); !os.IsNotExist(err) {
				t.Fatalf("unexpected environment-path write: %v", err)
			}
		})
	}
}

func TestMissingOrExtraPathRejected(t *testing.T) {
	dir := t.TempDir()
	for _, mode := range []struct {
		command string
		env     string
	}{
		{"config", "MAGNETRON_CONFIG_FILE"},
		{"password", "MAGNETRON_PASSWORD_FILE"},
	} {
		t.Run(mode.command, func(t *testing.T) {
			t.Setenv(mode.env, "")
			output, err := runCLI(t, mode.command, "init")
			if err == nil || !strings.Contains(output, mode.env) {
				t.Fatalf("missing path: err=%v, output=%q; want usage error", err, output)
			}

			envPath := filepath.Join(dir, mode.command+"-env.yml")
			explicitPath := filepath.Join(dir, mode.command+"-explicit.yml")
			t.Setenv(mode.env, envPath)
			output, err = runCLI(t, mode.command, "init", explicitPath, "extra")
			if err == nil || !strings.Contains(output, mode.env) {
				t.Fatalf("extra paths: err=%v, output=%q; want usage error", err, output)
			}
			for _, path := range []string{envPath, explicitPath} {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatalf("unexpected file created: %s (%v)", path, err)
				}
			}
		})
	}
}

func TestServePasswordPathEnvironment(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.yml")
	missingYAML := "missing-yaml-password.yml"
	missingEnv := filepath.Join(dir, "missing-env-password.yml")
	if err := os.WriteFile(configPath, []byte("EnablePasswords: true\nPasswordFile: "+missingYAML+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MAGNETRON_CONFIG_FILE", configPath)
	t.Setenv("MAGNETRON_PASSWORD_FILE", missingEnv)
	expectCLI(t, missingEnv, "config", "show")

	output, err := runCLI(t, "serve")
	if err == nil || !strings.Contains(output, missingEnv) {
		t.Fatalf("serve: err=%v, output=%q; want password file error for %s", err, output, missingEnv)
	}

	t.Setenv("MAGNETRON_PASSWORD_FILE", "")
	expectCLI(t, missingYAML, "config", "show")
	output, err = runCLI(t, "serve")
	if err == nil || !strings.Contains(output, missingYAML) {
		t.Fatalf("serve without password env: err=%v, output=%q; want YAML password file error", err, output)
	}
}

package runner

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/404tk/cloudtoolkit/utils/logger"
)

func TestLoadEnvExplicitConfigOverridesDefaults(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "custom.yaml")
	content := `common:
  log_enable: true
  list_policies: true
  timeout_minutes: 3
  log_format: json
rds-account-check:
  username: validator
  password: CustomPassword!1
`
	if err := os.WriteFile(cfgPath, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}

	gotEnv, gotFormat, err := LoadEnv(cfgPath)
	if err != nil {
		t.Fatalf("LoadEnv(%q) failed: %v", cfgPath, err)
	}
	if !gotEnv.LogEnable || !gotEnv.ListPolicies {
		t.Fatalf("expected log_enable and list_policies true, got %+v", gotEnv)
	}
	if gotEnv.RunTimeout != 3*time.Minute {
		t.Fatalf("RunTimeout = %s, want 3m", gotEnv.RunTimeout)
	}
	if gotEnv.RDSAccount != "validator:CustomPassword!1" {
		t.Fatalf("RDSAccount = %q, want validator:CustomPassword!1", gotEnv.RDSAccount)
	}
	if len(gotEnv.Cloudlist) == 0 {
		t.Fatal("expected omitted cloudlist field to inherit defaults")
	}
	if gotFormat != logger.FormatJSON {
		t.Fatalf("logFormat = %q, want %q", gotFormat, logger.FormatJSON)
	}
}

func TestLoadEnvRejectsInvalidLogFormatAndMissingFile(t *testing.T) {
	if _, _, err := LoadEnv(filepath.Join(t.TempDir(), "missing.yaml")); err == nil {
		t.Fatal("expected error for missing explicit config file")
	}

	cfgPath := filepath.Join(t.TempDir(), "bad.yaml")
	if err := os.WriteFile(cfgPath, []byte("common:\n  log_format: xml\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadEnv(cfgPath); err == nil {
		t.Fatal("expected error for invalid log_format")
	}
}

func TestLoadEnvDoesNotSeedDefaultConfigWhenAbsent(t *testing.T) {
	home := t.TempDir()
	work := t.TempDir()
	t.Setenv("HOME", home)

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(work); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chdir(origWD)
	})

	gotEnv, gotFormat, err := LoadEnv("")
	if err != nil {
		t.Fatalf("LoadEnv(\"\") failed: %v", err)
	}
	if gotFormat != logger.FormatText {
		t.Fatalf("logFormat = %q, want %q", gotFormat, logger.FormatText)
	}
	if gotEnv.RunTimeout != 10*time.Minute {
		t.Fatalf("RunTimeout = %s, want 10m", gotEnv.RunTimeout)
	}

	seededPath := filepath.Join(home, ".config", "cloudtoolkit", "config.yaml")
	if _, err := os.Stat(seededPath); !os.IsNotExist(err) {
		t.Fatalf("LoadEnv should not seed %s on disk", seededPath)
	}
}

package runner

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/404tk/cloudtoolkit/pkg/runtime/env"
	"github.com/404tk/cloudtoolkit/utils/logger"
	"gopkg.in/yaml.v3"
)

const legacyFilename = "config.yaml"

type userValidationConfig struct {
	Action   string `yaml:"action"`
	Username string `yaml:"username"`
	Password string `yaml:"password"`
}

type databaseAccountConfig struct {
	Username string `yaml:"username"`
	Password string `yaml:"password"`
}

type Config struct {
	Common struct {
		LogEnable      bool   `yaml:"log_enable"`
		ListPolicies   bool   `yaml:"list_policies"`
		LogDir         string `yaml:"log_dir"`
		TimeoutMinutes int    `yaml:"timeout_minutes"`
		LogFormat      string `yaml:"log_format"`
	} `yaml:"common"`
	Cloudlist       []string              `yaml:"cloudlist"`
	IAMUserCheck    userValidationConfig  `yaml:"iam-user-check"`
	RDSAccountCheck databaseAccountConfig `yaml:"rds-account-check"`
}

func resolveConfigPath() string {
	if _, err := os.Stat(legacyFilename); err == nil {
		return legacyFilename
	}

	home, err := os.UserHomeDir()
	if err != nil {
		logger.Error("Could not resolve home directory:", err)
		return legacyFilename
	}
	path := filepath.Join(home, ".config", "cloudtoolkit", legacyFilename)
	if _, err := os.Stat(path); err == nil {
		return path
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		logger.Error("Could not create config directory:", err)
		return path
	}
	if err := os.WriteFile(path, []byte(defaultConfigFile), 0600); err != nil {
		logger.Error("Could not seed default config:", err)
	}
	return path
}

// InitConfig parses config.yaml (CWD or XDG) and returns the resulting *env.Env.
// As a side effect it pins the same env via env.SetActive and applies the
// configured log format.
//
// cmd/main.go calls this once when entering the interactive console.
func InitConfig() *env.Env {
	filename := resolveConfigPath()

	cfg := defaultConfig()
	data, err := os.ReadFile(filename)
	if err != nil {
		logger.Error(fmt.Sprintf("Read config failed (%s): %v — falling back to defaults", filename, err))
	} else if err := yaml.Unmarshal(data, &cfg); err != nil {
		logger.Error(fmt.Sprintf("Parse config failed (%s): %v — falling back to defaults", filename, err))
		cfg = defaultConfig()
	}

	e, logFormat := buildEnv(cfg)
	logger.SetFormat(logFormat)
	env.SetActive(e)
	return e
}

// LoadEnv loads configuration for one-shot headless execution without mutating
// process-global state or seeding files on disk. When configPath is empty it
// checks ./config.yaml then ~/.config/cloudtoolkit/config.yaml if present,
// falling back to DefaultEnv() when neither exists.
func LoadEnv(configPath string) (*env.Env, logger.Format, error) {
	cfg := defaultConfig()
	path := strings.TrimSpace(configPath)
	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, "", fmt.Errorf("read config %s: %w", path, err)
		}
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			return nil, "", fmt.Errorf("parse config %s: %w", path, err)
		}
	} else if existing := findExistingConfigPath(); existing != "" {
		data, err := os.ReadFile(existing)
		if err != nil {
			return nil, "", fmt.Errorf("read config %s: %w", existing, err)
		}
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			return nil, "", fmt.Errorf("parse config %s: %w", existing, err)
		}
	}

	e, rawFormat := buildEnv(cfg)
	logFormat, err := ParseLogFormat(string(rawFormat))
	if err != nil {
		return nil, "", err
	}
	return e, logFormat, nil
}

// ParseLogFormat validates a log_format setting for strict callers such as
// headless mode. Empty input resolves to logger.FormatText.
func ParseLogFormat(raw string) (logger.Format, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", string(logger.FormatText):
		return logger.FormatText, nil
	case string(logger.FormatJSON):
		return logger.FormatJSON, nil
	default:
		return "", fmt.Errorf("invalid log format %q: expected text or json", raw)
	}
}

func DefaultEnv() *env.Env {
	e, _ := buildEnv(defaultConfig())
	return e
}

func defaultConfig() Config {
	var cfg Config
	_ = yaml.Unmarshal([]byte(defaultConfigFile), &cfg)
	return cfg
}

func findExistingConfigPath() string {
	if _, err := os.Stat(legacyFilename); err == nil {
		return legacyFilename
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	path := filepath.Join(home, ".config", "cloudtoolkit", legacyFilename)
	if _, err := os.Stat(path); err == nil {
		return path
	}
	return ""
}

func buildEnv(cfg Config) (*env.Env, logger.Format) {
	e := &env.Env{
		LogEnable:    cfg.Common.LogEnable,
		ListPolicies: cfg.Common.ListPolicies,
		LogDir:       cfg.Common.LogDir,
		Cloudlist:    append([]string(nil), cfg.Cloudlist...),
	}
	if cfg.Common.TimeoutMinutes > 0 {
		e.RunTimeout = time.Duration(cfg.Common.TimeoutMinutes) * time.Minute
	} else {
		e.RunTimeout = 10 * time.Minute
	}
	logFormat := logger.Format(strings.ToLower(strings.TrimSpace(cfg.Common.LogFormat)))

	e.IAMUserCheck = fmt.Sprintf("%s %s %s",
		cfg.IAMUserCheck.Action,
		cfg.IAMUserCheck.Username,
		cfg.IAMUserCheck.Password,
	)
	e.RDSAccount = fmt.Sprintf("%s:%s",
		cfg.RDSAccountCheck.Username,
		cfg.RDSAccountCheck.Password,
	)
	return e, logFormat
}

const defaultConfigFile = `common:
  log_enable: false
  list_policies: false
  log_dir: logs
  timeout_minutes: 10
  log_format: text  # text | json — json emits one JSON Line per record for SIEM ingestion

cloudlist:
  - balance
  - host
  - domain
  - account
  - database
  - bucket
  - sms
  - log

iam-user-check:
  action: add
  username: ctkguest
  password: 1QAZ2wsx@Asdlkj

rds-account-check:
  username: ctkguest
  password: 1QAZ2wsx@Asdlkj
`

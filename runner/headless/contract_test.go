package headless

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/404tk/cloudtoolkit/runner/payloads"
	"github.com/404tk/cloudtoolkit/utils/logger"
)

func TestExitCodeContract(t *testing.T) {
	contract := map[string]int{
		"success":           ExitSuccess,
		"partial":           ExitPartial,
		"approval_required": ExitApprovalRequired,
		"config_error":      ExitConfigError,
		"unsupported":       ExitUnsupported,
		"execution_error":   ExitExecutionError,
		"deadline_exceeded": ExitDeadlineExceeded,
		"canceled":          ExitCanceled,
	}
	want := map[string]int{
		"success":           0,
		"partial":           2,
		"approval_required": 3,
		"config_error":      4,
		"unsupported":       5,
		"execution_error":   6,
		"deadline_exceeded": 124,
		"canceled":          130,
	}
	for name, value := range contract {
		if value != want[name] {
			t.Fatalf("%s exit code changed: got %d, want %d", name, value, want[name])
		}
	}
}

func TestRunTimeoutPreservesEarlierParentDeadline(t *testing.T) {
	parentDeadline := time.Now().Add(time.Minute)
	parent, parentCancel := context.WithDeadline(context.Background(), parentDeadline)
	defer parentCancel()

	ctx, cancel := withRunTimeout(parent, 10*time.Minute)
	defer cancel()
	got, ok := ctx.Deadline()
	if !ok {
		t.Fatal("run context has no deadline")
	}
	if got.After(parentDeadline) {
		t.Fatalf("run deadline %s exceeds parent deadline %s", got, parentDeadline)
	}
}

func TestErrorCodeExitMapping(t *testing.T) {
	tests := map[payloads.ErrorCode]int{
		payloads.CodeOK:               ExitSuccess,
		payloads.CodePartialFailure:   ExitPartial,
		payloads.CodeApprovalRequired: ExitApprovalRequired,
		payloads.CodeApprovalRejected: ExitApprovalRequired,
		payloads.CodeInvalidArgument:  ExitConfigError,
		payloads.CodeUnsupported:      ExitUnsupported,
		payloads.CodeExecutionFailed:  ExitExecutionError,
		payloads.CodeOutputFailed:     ExitExecutionError,
		payloads.CodeDeadlineExceeded: ExitDeadlineExceeded,
		payloads.CodeCanceled:         ExitCanceled,
	}
	for code, want := range tests {
		if got := exitCodeFor(code); got != want {
			t.Errorf("exitCodeFor(%q) = %d, want %d", code, got, want)
		}
	}
}

func TestErrorCodeContract(t *testing.T) {
	contract := map[payloads.ErrorCode]string{
		payloads.CodeOK:               "ok",
		payloads.CodeInvalidArgument:  "invalid_argument",
		payloads.CodePartialFailure:   "partial_failure",
		payloads.CodeApprovalRequired: "approval_required",
		payloads.CodeApprovalRejected: "approval_rejected",
		payloads.CodeUnsupported:      "unsupported",
		payloads.CodeExecutionFailed:  "execution_failed",
		payloads.CodeOutputFailed:     "output_failed",
		payloads.CodeDeadlineExceeded: "deadline_exceeded",
		payloads.CodeCanceled:         "canceled",
	}
	for code, want := range contract {
		if string(code) != want {
			t.Errorf("error code changed: got %q, want %q", code, want)
		}
	}
}

func TestResultEnvelopeContract(t *testing.T) {
	data, err := json.Marshal(resultEnvelope{
		SchemaVersion: resultSchemaVersion,
		Status:        payloads.ResultFailure,
		Code:          payloads.CodeExecutionFailed,
		ExitCode:      ExitExecutionError,
		Result:        map[string]string{"provider": "replay"},
		Error:         "remote operation failed",
	})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"schema_version", "status", "code", "exit_code", "result", "error"} {
		if _, ok := got[field]; !ok {
			t.Errorf("result envelope missing %q", field)
		}
	}
}

func TestDatabaseAccountActionResolution(t *testing.T) {
	tests := []struct {
		name        string
		command     string
		args        []string
		wantPayload string
		wantMeta    string
	}{
		{
			name:        "dbadd",
			command:     "dbadd",
			args:        []string{"rm-12345"},
			wantPayload: "rds-account-check",
			wantMeta:    "useradd rm-12345",
		},
		{
			name:        "dbdel",
			command:     "dbdel",
			args:        []string{"rm-12345"},
			wantPayload: "rds-account-check",
			wantMeta:    "userdel rm-12345",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			payloadName, metadata, err := resolveRunRequest(tc.command, tc.args, commandFlags{})
			if err != nil {
				t.Fatalf("resolveRunRequest(%q) failed: %v", tc.command, err)
			}
			if payloadName != tc.wantPayload || metadata != tc.wantMeta {
				t.Fatalf("got (%q, %q), want (%q, %q)", payloadName, metadata, tc.wantPayload, tc.wantMeta)
			}
			sensitivity := payloads.DescribeSensitivity(payloadName, metadata)
			if !sensitivity.RequiresConfirmation() {
				t.Fatalf("expected %s to require sensitive action approval", tc.command)
			}
		})
	}
}

func TestResolveRunEnvConfigAndFlagOverrides(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "headless.yaml")
	content := `common:
  timeout_minutes: 4
  log_format: text
rds-account-check:
  username: dbcheck
  password: TestPassword!1
`
	if err := os.WriteFile(cfgPath, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}

	flags, remaining, err := parseFlags([]string{
		"aws", "dbadd", "db-1",
		"--config", cfgPath,
		"--timeout", "45s",
		"--log-format", "json",
	})
	if err != nil {
		t.Fatalf("parseFlags failed: %v", err)
	}
	if len(remaining) != 3 || remaining[0] != "aws" || remaining[1] != "dbadd" || remaining[2] != "db-1" {
		t.Fatalf("unexpected remaining args: %v", remaining)
	}

	gotEnv, gotFormat, err := resolveRunEnv(flags)
	if err != nil {
		t.Fatalf("resolveRunEnv failed: %v", err)
	}
	if gotEnv.RunTimeout != 45*time.Second {
		t.Fatalf("RunTimeout = %s, want 45s", gotEnv.RunTimeout)
	}
	if gotEnv.RDSAccount != "dbcheck:TestPassword!1" {
		t.Fatalf("RDSAccount = %q, want dbcheck:TestPassword!1", gotEnv.RDSAccount)
	}
	if gotFormat != logger.FormatJSON {
		t.Fatalf("logFormat = %q, want %q", gotFormat, logger.FormatJSON)
	}

	if _, _, err := resolveRunEnv(commandFlags{ConfigPath: cfgPath, Timeout: "-5s"}); err == nil {
		t.Fatal("expected error for non-positive --timeout")
	}
	if _, _, err := resolveRunEnv(commandFlags{ConfigPath: cfgPath, LogFormat: "yaml"}); err == nil {
		t.Fatal("expected error for invalid --log-format")
	}
}

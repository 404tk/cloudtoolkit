package iam

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/404tk/cloudtoolkit/pkg/providers/jdcloud/api"
	"github.com/404tk/cloudtoolkit/pkg/providers/jdcloud/auth"
)

func TestDriverListUsersMapsUsers(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/subUsers" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		requests++
		switch requests {
		case 1:
			if got := r.URL.Query().Get("pageNumber"); got != "1" {
				t.Fatalf("unexpected pageNumber: %s", got)
			}
			if got := r.URL.Query().Get("pageSize"); got != "100" {
				t.Fatalf("unexpected pageSize: %s", got)
			}
			_, _ = w.Write([]byte(`{"requestId":"req-1","result":{"subUsers":[{"name":"alice","account":"1001","createTime":"2026-04-19T12:00:00Z"}],"total":2}}`))
		case 2:
			if got := r.URL.Query().Get("pageNumber"); got != "2" {
				t.Fatalf("unexpected pageNumber: %s", got)
			}
			if got := r.URL.Query().Get("pageSize"); got != "100" {
				t.Fatalf("unexpected pageSize: %s", got)
			}
			_, _ = w.Write([]byte(`{"requestId":"req-2","result":{"subUsers":[{"name":"bob","account":"1002","createTime":"2026-04-19T13:00:00Z"}],"total":2}}`))
		default:
			t.Fatalf("unexpected request count: %d", requests)
		}
	}))
	defer server.Close()

	driver := &Driver{Client: newTestClient(server.URL)}
	got, err := driver.ListUsers(context.Background())
	if err != nil {
		t.Fatalf("ListUsers() error = %v", err)
	}
	if len(got) != 2 || got[0].UserName != "alice" || got[1].UserId != "1002" {
		t.Fatalf("unexpected users: %+v", got)
	}
	if requests != 2 {
		t.Fatalf("unexpected request count: %d", requests)
	}
}

func TestDriverValidateCredentialReturnsPin(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/regions/cn-north-1/user:describeUserPin" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("accessKey"); got != "AKID" {
			t.Fatalf("unexpected accessKey: %s", got)
		}
		_, _ = w.Write([]byte(`{"requestId":"req-pin","result":{"pin":"jd_master_demo"}}`))
	}))
	defer server.Close()

	driver := &Driver{Client: newTestClient(server.URL), AccessKey: "AKID"}
	pin, err := driver.ValidateCredential(context.Background())
	if err != nil {
		t.Fatalf("expected credential to validate, got %v", err)
	}
	if pin != "jd_master_demo" {
		t.Fatalf("unexpected pin: %q", pin)
	}
}

func TestDriverValidateCredentialTreats403AsValid(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/regions/cn-north-1/user:describeUserPin" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("accessKey"); got != "AKID" {
			t.Fatalf("unexpected accessKey: %s", got)
		}
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"requestId":"req-403","error":{"status":"HTTP_FORBIDDEN","code":403,"message":"this api is not allowed [gw]"}}`))
	}))
	defer server.Close()

	driver := &Driver{Client: newTestClient(server.URL), AccessKey: "AKID"}
	pin, err := driver.ValidateCredential(context.Background())
	if err != nil {
		t.Fatalf("expected validator to accept inconclusive 403 gateway response, got %v", err)
	}
	if pin != "" {
		t.Fatalf("expected empty pin on inconclusive probe, got %q", pin)
	}
}

func TestDriverValidateCredentialRejects401(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/regions/cn-north-1/user:describeUserPin" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("accessKey"); got != "AKID" {
			t.Fatalf("unexpected accessKey: %s", got)
		}
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"requestId":"req-401","error":{"status":"HTTP_UNAUTHORIZED","code":401,"message":"unauthorized"}}`))
	}))
	defer server.Close()

	driver := &Driver{Client: newTestClient(server.URL), AccessKey: "AKID"}
	pin, err := driver.ValidateCredential(context.Background())
	if err == nil {
		t.Fatal("expected validator to reject 401 auth failure")
	}
	if pin != "" {
		t.Fatalf("expected empty pin on auth failure, got %q", pin)
	}
}

func TestDriverValidateCredentialRejectsGateway403SecretKeyNull(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"requestId":"req-403-ak","error":{"status":"HTTP_FORBIDDEN","code":403,"message":"secret key is null [gw]"}}`))
	}))
	defer server.Close()

	driver := &Driver{Client: newTestClient(server.URL), AccessKey: "JDC_FAKE"}
	pin, err := driver.ValidateCredential(context.Background())
	if err == nil {
		t.Fatal("expected gateway 403 secret key is null to fail credential validation")
	}
	var apiErr *api.APIError
	if !errors.As(err, &apiErr) || !apiErr.IsAuthFailure() {
		t.Fatalf("expected auth failure, got %v", err)
	}
	if pin != "" {
		t.Fatalf("expected empty pin, got %q", pin)
	}
}

func newTestClient(baseURL string) *api.Client {
	return api.NewClient(
		auth.New("AKID", "SECRET", ""),
		api.WithBaseURL(baseURL),
		api.WithClock(func() time.Time { return time.Date(2026, 4, 19, 12, 0, 0, 0, time.UTC) }),
		api.WithNonceFunc(func() string { return "ebf8b26d-c3be-402f-9f10-f8b6573fd823" }),
		api.WithRetryPolicy(api.RetryPolicy{
			MaxAttempts: 1,
			Sleep:       func(context.Context, time.Duration) error { return nil },
		}),
	)
}

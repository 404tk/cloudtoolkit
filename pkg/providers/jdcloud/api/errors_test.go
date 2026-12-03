package api

import (
	"net/http"
	"testing"
)

func TestDecodeErrorFromBody(t *testing.T) {
	err := DecodeError(http.StatusForbidden, []byte(`{"requestId":"req-1","error":{"status":"HTTP_FORBIDDEN","code":40301,"message":"denied"}}`))
	apiErr, ok := err.(*APIError)
	if !ok {
		t.Fatalf("expected APIError, got %T", err)
	}
	if apiErr.RequestID != "req-1" || apiErr.Code != 40301 || apiErr.Status != "HTTP_FORBIDDEN" || apiErr.Message != "denied" {
		t.Fatalf("unexpected api error: %+v", apiErr)
	}
	if apiErr.IsAuthFailure() {
		t.Fatal("403 should not be treated as auth failure")
	}
}

func TestDecodeErrorLeaves404UsableForValidator(t *testing.T) {
	err := DecodeError(http.StatusNotFound, []byte(`{"requestId":"req-404","error":{"status":404,"code":404,"message":"not found"}}`))
	apiErr, ok := err.(*APIError)
	if !ok {
		t.Fatalf("expected APIError, got %T", err)
	}
	if apiErr.IsAuthFailure() {
		t.Fatal("404 should not be treated as auth failure")
	}
	if got := apiErr.Error(); got != "404 not found" {
		t.Fatalf("unexpected error string: %s", got)
	}
	if apiErr.Status != "404" {
		t.Fatalf("unexpected status: %q", apiErr.Status)
	}
}

func TestDecodeErrorTreats401AsAuthFailure(t *testing.T) {
	err := DecodeError(http.StatusUnauthorized, []byte(`{"requestId":"req-401","error":{"status":"HTTP_UNAUTHORIZED","code":401,"message":"unauthorized"}}`))
	apiErr, ok := err.(*APIError)
	if !ok {
		t.Fatalf("expected APIError, got %T", err)
	}
	if !apiErr.IsAuthFailure() {
		t.Fatal("401 should be treated as auth failure")
	}
}

func TestDecodeErrorTreatsGatewayAuth403AsAuthFailure(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		wantErr bool
	}{
		{
			name:    "invalid access key",
			body:    `{"requestId":"req-gw-1","error":{"status":"HTTP_FORBIDDEN","code":403,"message":"secret key is null [gw]"}}`,
			wantErr: true,
		},
		{
			name:    "signature mismatch",
			body:    `{"requestId":"req-gw-2","error":{"status":"HTTP_FORBIDDEN","code":403,"message":"sign result is not same [gw]"}}`,
			wantErr: true,
		},
		{
			name:    "permission denied on single api",
			body:    `{"requestId":"req-gw-3","error":{"status":"HTTP_FORBIDDEN","code":403,"message":"this api is not allowed [gw]"}}`,
			wantErr: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := DecodeError(http.StatusForbidden, []byte(tc.body))
			apiErr, ok := err.(*APIError)
			if !ok {
				t.Fatalf("expected *APIError, got %T", err)
			}
			if got := apiErr.IsAuthFailure(); got != tc.wantErr {
				t.Fatalf("IsAuthFailure(%v) = %v, want %v", err, got, tc.wantErr)
			}
		})
	}
}

func TestDecodeErrorNilOnSuccess(t *testing.T) {
	if err := DecodeError(http.StatusOK, []byte(`{"requestId":"req-ok","result":{"value":1}}`)); err != nil {
		t.Fatalf("expected nil error, got %v", err)
	}
}

func TestIsInvalidRegion(t *testing.T) {
	err := &APIError{
		HTTPStatus: http.StatusBadRequest,
		Code:       http.StatusBadRequest,
		Message:    "Invalid RegionId 'cn-east-2'",
	}
	if !IsInvalidRegion(err) {
		t.Fatal("expected invalid region error to be detected")
	}
	if IsInvalidRegion(&APIError{HTTPStatus: http.StatusBadRequest, Code: http.StatusBadRequest, Message: "other bad request"}) {
		t.Fatal("unexpected invalid region match")
	}
}

package api

import (
	"net/http"
	"testing"
)

func TestDecodeError(t *testing.T) {
	err := DecodeError(http.StatusForbidden, []byte(`{"error":{"code":403,"message":"Permission denied on resource project ctk.","status":"PERMISSION_DENIED","errors":[{"message":"Permission denied on resource project ctk.","domain":"global","reason":"forbidden"}]}}`))
	apiErr, ok := err.(*APIError)
	if !ok {
		t.Fatalf("expected APIError, got %T", err)
	}
	if apiErr.Code != 403 || apiErr.Status != "PERMISSION_DENIED" || apiErr.Reason != "forbidden" || apiErr.Domain != "global" {
		t.Fatalf("unexpected api error: %+v", apiErr)
	}
	if got := apiErr.Error(); got != "PERMISSION_DENIED Permission denied on resource project ctk." {
		t.Fatalf("unexpected error string: %s", got)
	}
	if !apiErr.IsAuthFailure() {
		t.Fatal("expected auth failure")
	}
}

func TestDecodeErrorFallback(t *testing.T) {
	err := DecodeError(http.StatusInternalServerError, []byte("<html>boom</html>"))
	if err == nil || err.Error() != "gcp api error: status=500 body=<html>boom</html>" {
		t.Fatalf("unexpected error: %v", err)
	}
}

package api

import (
	"net/http"
	"testing"
)

func TestIsAuthFailure(t *testing.T) {
	if !(&APIError{StatusCode: http.StatusForbidden, Code: "InvalidClientTokenId", Message: "The security token included in the request is invalid."}).IsAuthFailure() {
		t.Fatal("expected InvalidClientTokenId to match auth failure")
	}
	if !(&APIError{StatusCode: http.StatusForbidden, Code: "SignatureDoesNotMatch"}).IsAuthFailure() {
		t.Fatal("expected SignatureDoesNotMatch to match auth failure")
	}
	if (&APIError{StatusCode: http.StatusForbidden, Code: "AccessDenied"}).IsAuthFailure() {
		t.Fatal("AccessDenied should not be classified as auth failure")
	}
}

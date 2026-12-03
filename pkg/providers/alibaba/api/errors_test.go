package api

import (
	"net/http"
	"testing"
)

func TestIsAuthFailure(t *testing.T) {
	if !(&APIError{StatusCode: http.StatusNotFound, Code: "InvalidAccessKeyId.NotFound", Message: "Specified access key is not found."}).IsAuthFailure() {
		t.Fatal("expected InvalidAccessKeyId.NotFound to match auth failure")
	}
	if !(&APIError{StatusCode: http.StatusForbidden, Code: "SignatureDoesNotMatch"}).IsAuthFailure() {
		t.Fatal("expected SignatureDoesNotMatch to match auth failure")
	}
	if (&APIError{StatusCode: http.StatusForbidden, Code: "Forbidden.RAM"}).IsAuthFailure() {
		t.Fatal("Forbidden.RAM should not be classified as auth failure")
	}
}

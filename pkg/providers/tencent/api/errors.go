package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

type APIError struct {
	Code       string
	Message    string
	RequestID  string
	StatusCode int
}

func (e *APIError) Error() string {
	if e == nil {
		return ""
	}
	parts := make([]string, 0, 2)
	if code := strings.TrimSpace(e.Code); code != "" {
		parts = append(parts, code)
	}
	if message := strings.TrimSpace(e.Message); message != "" {
		parts = append(parts, message)
	}
	if len(parts) == 0 {
		if text := http.StatusText(e.StatusCode); text != "" {
			return text
		}
		return "tencent api error"
	}
	return strings.Join(parts, " ")
}

func (e *APIError) IsRemoteError() bool {
	return e != nil
}

// IsAuthFailure reports whether Tencent Cloud rejected the request credentials.
// Verified against live Tencent Cloud STS (`AuthFailure.SecretIdNotFound`) and
// Tencent API `AuthFailure` / `AuthFailure.*` error codes.
func (e *APIError) IsAuthFailure() bool {
	if e == nil {
		return false
	}
	code := strings.TrimSpace(e.Code)
	return code == "AuthFailure" || strings.HasPrefix(code, "AuthFailure.")
}

type HTTPStatusError struct {
	StatusCode int
	Status     string
	Body       string
}

func (e *HTTPStatusError) IsRemoteError() bool {
	return e != nil
}

func (e *HTTPStatusError) Error() string {
	if e.Body == "" {
		return fmt.Sprintf("unexpected http status: %s", e.Status)
	}
	return fmt.Sprintf("unexpected http status: %s: %s", e.Status, e.Body)
}

type responseEnvelope struct {
	Response struct {
		Error *struct {
			Code    string `json:"Code"`
			Message string `json:"Message"`
		} `json:"Error"`
		RequestID string `json:"RequestId"`
	} `json:"Response"`
}

func DecodeError(statusCode int, body []byte) error {
	var envelope responseEnvelope
	if err := json.Unmarshal(body, &envelope); err == nil && envelope.Response.Error != nil {
		code := strings.TrimSpace(envelope.Response.Error.Code)
		message := strings.TrimSpace(envelope.Response.Error.Message)
		requestID := strings.TrimSpace(envelope.Response.RequestID)
		return &APIError{
			Code:       code,
			Message:    message,
			RequestID:  requestID,
			StatusCode: statusCode,
		}
	}
	if statusCode >= http.StatusBadRequest {
		return &HTTPStatusError{
			StatusCode: statusCode,
			Status:     fmt.Sprintf("%d %s", statusCode, http.StatusText(statusCode)),
			Body:       bodySnippet(body),
		}
	}
	return nil
}

func bodySnippet(body []byte) string {
	trimmed := strings.TrimSpace(string(body))
	if len(trimmed) > 256 {
		return trimmed[:256] + "..."
	}
	return trimmed
}

func IsAccessDenied(err error) bool {
	if err == nil {
		return false
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	code := strings.ToLower(strings.TrimSpace(apiErr.Code))
	if strings.Contains(code, "unauthorizedoperation") || strings.Contains(code, "accessdenied") {
		return true
	}
	message := strings.ToLower(strings.TrimSpace(apiErr.Message))
	return strings.Contains(message, "not authorized") || strings.Contains(message, "access denied") || strings.Contains(message, "unauthorized")
}

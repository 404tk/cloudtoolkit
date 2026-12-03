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
	Recommend  string
	HostID     string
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
		return "alibaba api error"
	}
	return strings.Join(parts, " ")
}

func (e *APIError) IsRemoteError() bool {
	return e != nil
}

// IsAuthFailure reports whether Alibaba Cloud rejected the request credentials.
// Verified against live Alibaba STS (`InvalidAccessKeyId.NotFound`) and
// signature verification (`SignatureDoesNotMatch`).
func (e *APIError) IsAuthFailure() bool {
	if e == nil {
		return false
	}
	switch strings.TrimSpace(e.Code) {
	case "InvalidAccessKeyId.NotFound", "SignatureDoesNotMatch":
		return true
	default:
		return false
	}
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

type errorEnvelope struct {
	Code      string `json:"Code"`
	Message   string `json:"Message"`
	RequestID string `json:"RequestId"`
	Recommend string `json:"Recommend"`
	HostID    string `json:"HostId"`
	Success   *bool  `json:"Success"`
}

func DecodeError(statusCode int, body []byte) error {
	var envelope errorEnvelope
	if err := json.Unmarshal(body, &envelope); err == nil {
		switch {
		case statusCode >= http.StatusBadRequest && (envelope.Code != "" || envelope.Message != ""):
			return &APIError{
				Code:       envelope.Code,
				Message:    fallbackMessage(envelope.Message, body),
				RequestID:  envelope.RequestID,
				Recommend:  envelope.Recommend,
				HostID:     envelope.HostID,
				StatusCode: statusCode,
			}
		case envelope.Success != nil && !*envelope.Success:
			return &APIError{
				Code:       envelope.Code,
				Message:    fallbackMessage(envelope.Message, body),
				RequestID:  envelope.RequestID,
				Recommend:  envelope.Recommend,
				HostID:     envelope.HostID,
				StatusCode: statusCode,
			}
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

func fallbackMessage(message string, body []byte) string {
	if strings.TrimSpace(message) != "" {
		return message
	}
	return bodySnippet(body)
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
	if strings.Contains(code, "accessdenied") || strings.Contains(code, "forbidden") || strings.Contains(code, "nopermission") || strings.Contains(code, "unauthorized") {
		return true
	}
	message := strings.ToLower(strings.TrimSpace(apiErr.Message))
	return strings.Contains(message, "not authorized") || strings.Contains(message, "access denied") || strings.Contains(message, "forbidden") || strings.Contains(message, "no permission")
}

func IsNotSupportedEndpoint(err error) bool {
	if err == nil {
		return false
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	code := strings.ToLower(strings.TrimSpace(apiErr.Code))
	if strings.Contains(code, "notsupportedendpoint") {
		return true
	}
	message := strings.ToLower(strings.TrimSpace(apiErr.Message))
	return strings.Contains(message, "not supported endpoint") || strings.Contains(message, "endpoint cant operate this region")
}

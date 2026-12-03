package oss

import (
	"encoding/xml"
	"fmt"
	"net/http"
	"strings"
)

type APIError struct {
	StatusCode int
	Code       string
	Message    string
	RequestID  string
	HostID     string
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
		return http.StatusText(e.StatusCode)
	}
	return strings.Join(parts, " ")
}

func (e *APIError) IsRemoteError() bool {
	return e != nil
}

func decodeError(resp *http.Response, body []byte) error {
	if resp == nil {
		return fmt.Errorf("alibaba oss client: nil response")
	}
	if resp.StatusCode < http.StatusBadRequest {
		return nil
	}

	var serviceErr errorResponse
	if err := xml.Unmarshal(body, &serviceErr); err == nil &&
		(strings.TrimSpace(serviceErr.Code) != "" || strings.TrimSpace(serviceErr.Message) != "" || strings.TrimSpace(serviceErr.RequestID) != "") {
		return &APIError{
			StatusCode: resp.StatusCode,
			Code:       strings.TrimSpace(serviceErr.Code),
			Message:    strings.TrimSpace(serviceErr.Message),
			RequestID:  firstNonEmpty(strings.TrimSpace(serviceErr.RequestID), headerValueIgnoreCase(resp.Header, "x-oss-request-id")),
			HostID:     strings.TrimSpace(serviceErr.HostID),
		}
	}

	message := strings.TrimSpace(string(body))
	if message == "" {
		message = http.StatusText(resp.StatusCode)
	}
	return fmt.Errorf("status=%d %s", resp.StatusCode, message)
}

func headerValueIgnoreCase(headers http.Header, name string) string {
	for key, values := range headers {
		if !strings.EqualFold(key, name) || len(values) == 0 {
			continue
		}
		if value := strings.TrimSpace(values[0]); value != "" {
			return value
		}
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

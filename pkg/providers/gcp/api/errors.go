package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

type APIError struct {
	StatusCode int
	Code       int
	Status     string
	Message    string
	Reason     string
	Domain     string
}

func (e *APIError) Error() string {
	if e == nil {
		return ""
	}
	code := strings.TrimSpace(e.Status)
	if code == "" && e.Code != 0 {
		code = fmt.Sprintf("%d", e.Code)
	}
	message := strings.TrimSpace(e.Message)
	parts := make([]string, 0, 2)
	if code != "" {
		parts = append(parts, code)
	}
	if message != "" {
		parts = append(parts, message)
	}
	if len(parts) == 0 {
		return fmt.Sprintf("status=%d", e.StatusCode)
	}
	return strings.Join(parts, " ")
}

func DecodeError(statusCode int, body []byte) error {
	if statusCode < http.StatusBadRequest {
		return nil
	}

	var payload struct {
		Error struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
			Status  string `json:"status"`
			Errors  []struct {
				Message string `json:"message"`
				Domain  string `json:"domain"`
				Reason  string `json:"reason"`
			} `json:"errors"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &payload); err == nil {
		apiErr := &APIError{
			StatusCode: statusCode,
			Code:       payload.Error.Code,
			Status:     strings.TrimSpace(payload.Error.Status),
			Message:    strings.TrimSpace(payload.Error.Message),
		}
		if len(payload.Error.Errors) > 0 {
			first := payload.Error.Errors[0]
			apiErr.Reason = strings.TrimSpace(first.Reason)
			apiErr.Domain = strings.TrimSpace(first.Domain)
			if apiErr.Message == "" {
				apiErr.Message = strings.TrimSpace(first.Message)
			}
		}
		if apiErr.Code != 0 || apiErr.Status != "" || apiErr.Message != "" || apiErr.Reason != "" || apiErr.Domain != "" {
			return apiErr
		}
	}

	message := strings.TrimSpace(string(body))
	if message == "" {
		message = http.StatusText(statusCode)
	}
	return fmt.Errorf("gcp api error: status=%d body=%s", statusCode, message)
}

func (e *APIError) IsRemoteError() bool {
	return e != nil
}

func (e *APIError) IsAuthFailure() bool {
	if e == nil {
		return false
	}
	if e.StatusCode == http.StatusUnauthorized || e.StatusCode == http.StatusForbidden {
		return true
	}
	return strings.EqualFold(e.Status, "PERMISSION_DENIED") || strings.EqualFold(e.Status, "UNAUTHENTICATED")
}

package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

type APIError struct {
	StatusCode int
	Code       string
	Message    string
	RequestID  string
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

func DecodeError(statusCode int, body []byte) error {
	if statusCode < http.StatusBadRequest {
		return nil
	}

	var payload struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &payload); err == nil {
		code := strings.TrimSpace(payload.Error.Code)
		message := strings.TrimSpace(payload.Error.Message)
		if code != "" || message != "" {
			return &APIError{
				StatusCode: statusCode,
				Code:       code,
				Message:    message,
			}
		}
	}

	message := strings.TrimSpace(string(body))
	if message == "" {
		message = http.StatusText(statusCode)
	}
	return fmt.Errorf("azure api error: status=%d body=%s", statusCode, message)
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
	if strings.Contains(strings.ToUpper(e.Code), "AADSTS") {
		return true
	}
	return strings.Contains(strings.ToUpper(e.Message), "AADSTS")
}

func withRequestID(err error, requestID string) error {
	if err == nil {
		return nil
	}
	requestID = strings.TrimSpace(requestID)
	var apiErr *APIError
	if requestID != "" && errors.As(err, &apiErr) && strings.TrimSpace(apiErr.RequestID) == "" {
		apiErr.RequestID = requestID
	}
	return err
}

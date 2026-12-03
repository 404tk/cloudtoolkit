package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

type APIErrorBody struct {
	Status  string `json:"status"`
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type APIError struct {
	HTTPStatus int
	Code       int
	Status     string
	Message    string
	RequestID  string
	Service    string
	Action     string
}

func (e *APIError) Error() string {
	if e == nil {
		return ""
	}
	parts := make([]string, 0, 2)
	if e.Code != 0 {
		parts = append(parts, strconv.Itoa(e.Code))
	}
	if message := strings.TrimSpace(e.Message); message != "" {
		parts = append(parts, message)
	}
	if len(parts) == 0 {
		if e.HTTPStatus > 0 {
			parts = append(parts, fmt.Sprintf("status=%d", e.HTTPStatus))
		}
		if status := strings.TrimSpace(e.Status); status != "" {
			parts = append(parts, status)
		}
	}
	return strings.Join(parts, " ")
}

func (e *APIError) IsRemoteError() bool {
	return e != nil
}

// IsAuthFailure reports whether JDCloud rejected the request credentials.
// Verified against live JDCloud gateway: invalid/unknown AccessKey returns
// code=403 with message "secret key is null [gw]"; signature mismatch returns
// "sign result is not same" alongside standard HTTP 401 responses.
func (e *APIError) IsAuthFailure() bool {
	if e == nil {
		return false
	}
	if e.HTTPStatus == http.StatusUnauthorized || e.Code == http.StatusUnauthorized {
		return true
	}
	if e.HTTPStatus == http.StatusForbidden || e.Code == http.StatusForbidden {
		msg := strings.ToLower(strings.TrimSpace(e.Message))
		return strings.Contains(msg, "secret key is null") || strings.Contains(msg, "sign result is not same")
	}
	return false
}

func DecodeError(statusCode int, body []byte) error {
	type errorEnvelope struct {
		RequestID string        `json:"requestId"`
		Error     *APIErrorBody `json:"error,omitempty"`
	}

	var envelope errorEnvelope
	if len(body) != 0 {
		if err := json.Unmarshal(body, &envelope); err == nil && envelope.Error != nil {
			code := envelope.Error.Code
			status := strings.TrimSpace(envelope.Error.Status)
			message := strings.TrimSpace(envelope.Error.Message)
			requestID := strings.TrimSpace(envelope.RequestID)
			if code != 0 || status != "" || message != "" || requestID != "" {
				return &APIError{
					HTTPStatus: statusCode,
					Code:       code,
					Status:     status,
					Message:    message,
					RequestID:  requestID,
				}
			}
		}
	}

	if statusCode < http.StatusBadRequest {
		return nil
	}

	message := strings.TrimSpace(string(body))
	if message == "" {
		message = http.StatusText(statusCode)
	}
	return &APIError{
		HTTPStatus: statusCode,
		Message:    message,
	}
}

func IsInvalidRegion(err error) bool {
	if err == nil {
		return false
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	message := strings.ToLower(strings.TrimSpace(apiErr.Message))
	return apiErr.Code == http.StatusBadRequest &&
		strings.Contains(message, "invalid regionid")
}

func annotateError(err error, service, action string) error {
	if err == nil {
		return nil
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return err
	}
	copied := *apiErr
	copied.Service = strings.TrimSpace(service)
	copied.Action = strings.TrimSpace(action)
	return &copied
}

func (b *APIErrorBody) UnmarshalJSON(data []byte) error {
	type rawBody struct {
		Status  json.RawMessage `json:"status"`
		Code    int             `json:"code"`
		Message string          `json:"message"`
	}
	var raw rawBody
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	status, err := decodeStatus(raw.Status)
	if err != nil {
		return err
	}
	b.Status = status
	b.Code = raw.Code
	b.Message = raw.Message
	return nil
}

func decodeStatus(raw json.RawMessage) (string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return "", nil
	}

	var text string
	if err := json.Unmarshal(trimmed, &text); err == nil {
		return strings.TrimSpace(text), nil
	}

	var number int
	if err := json.Unmarshal(trimmed, &number); err == nil {
		return strconv.Itoa(number), nil
	}

	return "", fmt.Errorf("jdcloud api error: unsupported status field %s", string(trimmed))
}

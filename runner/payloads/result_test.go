package payloads

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/404tk/cloudtoolkit/pkg/schema"
)

type countingProducer struct {
	calls int
	value any
	err   error
}

func (p *countingProducer) Result(context.Context, map[string]string) (any, error) {
	p.calls++
	return p.value, p.err
}

func TestExecuteInvokesResultOnce(t *testing.T) {
	producer := &countingProducer{value: map[string]string{"status": "success"}}
	result := Execute(context.Background(), nil, producer)
	if producer.calls != 1 {
		t.Fatalf("Result called %d times, want 1", producer.calls)
	}
	if result.Status != ResultSuccess || result.Code != CodeOK || result.Err != nil {
		t.Fatalf("unexpected normalized result: %#v", result)
	}
}

func TestExecutePreservesStructuredFailure(t *testing.T) {
	payload := map[string]string{"status": "error"}
	producer := &countingProducer{err: NewResultError(payload, CodeExecutionFailed, errors.New("failed"))}
	result := Execute(context.Background(), nil, producer)
	if producer.calls != 1 {
		t.Fatalf("Result called %d times, want 1", producer.calls)
	}
	if result.Status != ResultFailure || result.Code != CodeExecutionFailed || result.Value == nil {
		t.Fatalf("unexpected normalized result: %#v", result)
	}
}

func TestExecuteMapsContextErrors(t *testing.T) {
	tests := []struct {
		err  error
		code ErrorCode
	}{
		{context.Canceled, CodeCanceled},
		{context.DeadlineExceeded, CodeDeadlineExceeded},
	}
	for _, test := range tests {
		producer := &countingProducer{err: NewResultError(nil, CodeExecutionFailed, test.err)}
		if got := Execute(context.Background(), nil, producer).Code; got != test.code {
			t.Errorf("Execute error code = %q, want %q", got, test.code)
		}
	}
}

func TestAllRegisteredPayloadsProduceStructuredResults(t *testing.T) {
	for _, entry := range Visible() {
		if _, ok := entry.Payload.(ResultProducer); !ok {
			t.Errorf("payload %q does not implement ResultProducer", entry.Name)
		}
	}
}

func TestShouldPrintDonePreservesRemoteCommandOutput(t *testing.T) {
	if ShouldPrintDone(InstanceCmdCheckResult{Output: "hello\n"}) {
		t.Fatal("remote command result must not append Done")
	}
	if !ShouldPrintDone(CloudListResult{Provider: "replay"}) {
		t.Fatal("regular structured result should append Done")
	}
	if ShouldPrintDone(nil) {
		t.Fatal("nil result must not append Done")
	}
}

type fakeAuthError struct{}

func (fakeAuthError) Error() string       { return "171 Signature VerifyAC Error" }
func (fakeAuthError) IsRemoteError() bool { return true }
func (fakeAuthError) IsAuthFailure() bool { return true }

type fakeRemoteError struct{}

func (fakeRemoteError) Error() string       { return "upstream 502" }
func (fakeRemoteError) IsRemoteError() bool { return true }

func TestClassifyInventoryError(t *testing.T) {
	t.Run("local missing option stays invalid_argument", func(t *testing.T) {
		err := classifyInventoryError(&schema.ErrNoSuchKey{Name: "accessKey"})
		res := Execute(context.Background(), nil, &countingProducer{err: err})
		if res.Code != CodeInvalidArgument {
			t.Fatalf("code = %q, want %q", res.Code, CodeInvalidArgument)
		}
	})

	t.Run("remote auth failure formats code and message without request id", func(t *testing.T) {
		err := classifyInventoryError(fakeAuthError{})
		res := Execute(context.Background(), nil, &countingProducer{err: err})
		if res.Code != CodeExecutionFailed {
			t.Fatalf("code = %q, want %q", res.Code, CodeExecutionFailed)
		}
		want := "authentication failed: 171 Signature VerifyAC Error"
		if res.Err == nil || res.Err.Error() != want {
			t.Fatalf("error = %v, want %q", res.Err, want)
		}
		if strings.Contains(res.Err.Error(), "request_id") {
			t.Fatalf("expected request_id to be omitted: %q", res.Err.Error())
		}
	})

	t.Run("remote api or network error becomes execution_failed", func(t *testing.T) {
		for _, raw := range []error{fakeRemoteError{}, &url.Error{Op: "Post", URL: "https://api.example.com", Err: errors.New("dial tcp timeout")}} {
			res := Execute(context.Background(), nil, &countingProducer{err: classifyInventoryError(raw)})
			if res.Code != CodeExecutionFailed {
				t.Fatalf("code for %T = %q, want %q", raw, res.Code, CodeExecutionFailed)
			}
		}
	})

	t.Run("context cancellation stays canceled", func(t *testing.T) {
		res := Execute(context.Background(), nil, &countingProducer{err: classifyInventoryError(context.Canceled)})
		if res.Code != CodeCanceled {
			t.Fatalf("code = %q, want %q", res.Code, CodeCanceled)
		}
	})
}

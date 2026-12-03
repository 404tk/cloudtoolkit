package payloads

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"

	"github.com/404tk/cloudtoolkit/pkg/inventory"
)

type authFailureClassifier interface {
	IsAuthFailure() bool
}

type remoteErrorClassifier interface {
	IsRemoteError() bool
}

func inventoryFromConfig(ctx context.Context, config map[string]string) (*inventory.Inventory, error) {
	i, err := inventory.NewContext(ctx, config)
	if err != nil {
		return nil, classifyInventoryError(err)
	}
	return i, nil
}

// classifyInventoryError keeps local configuration/input errors as plain errors
// (mapped to CodeInvalidArgument) while promoting remote API, OAuth, and
// network failures during provider initialization to CodeExecutionFailed.
func classifyInventoryError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	if isAuthFailureError(err) {
		return NewResultError(nil, CodeExecutionFailed, formatAuthFailure(err))
	}
	if isRemoteExecutionError(err) {
		return NewResultError(nil, CodeExecutionFailed, err)
	}
	return err
}

func formatAuthFailure(err error) error {
	if err == nil || !isAuthFailureError(err) {
		return err
	}
	return fmt.Errorf("authentication failed: %w", err)
}

func isAuthFailureError(err error) bool {
	var authErr authFailureClassifier
	return errors.As(err, &authErr) && authErr.IsAuthFailure()
}

func isRemoteExecutionError(err error) bool {
	var remoteErr remoteErrorClassifier
	if errors.As(err, &remoteErr) && remoteErr.IsRemoteError() {
		return true
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return true
	}
	var netErr net.Error
	return errors.As(err, &netErr)
}

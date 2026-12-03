package inventory

import (
	"context"
	"errors"
	"reflect"

	"github.com/404tk/cloudtoolkit/pkg/providers"
	"github.com/404tk/cloudtoolkit/pkg/schema"
	"github.com/404tk/cloudtoolkit/utils"
)

// Inventory is an inventory of providers
type Inventory struct {
	Providers schema.Provider
}

// New creates a new inventory of providers
func New(options schema.Options) (*Inventory, error) {
	return NewContext(context.Background(), options)
}

// NewContext creates a new inventory of providers with caller cancellation and deadline propagation.
func NewContext(ctx context.Context, options schema.Options) (*Inventory, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	inventory := &Inventory{}

	value, ok := options.GetMetadata(utils.Provider)
	if !ok {
		return inventory, nil
	}
	provider, err := nameToProvider(ctx, value, options)
	if err != nil {
		return inventory, err
	} else if IsNil(provider) {
		return inventory, errors.New("It maybe Huawei Cloud SDK panic.")
	}
	inventory.Providers = provider
	return inventory, nil
}

func IsNil(i schema.Provider) bool {
	vi := reflect.ValueOf(i)
	if vi.Kind() == reflect.Ptr {
		return vi.IsNil()
	}
	return false
}

// nameToProvider returns the provider for a name
func nameToProvider(ctx context.Context, name string, block schema.Options) (schema.Provider, error) {
	return providers.NewContext(ctx, name, block)
}

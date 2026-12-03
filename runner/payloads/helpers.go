package payloads

import (
	"context"

	"github.com/404tk/cloudtoolkit/pkg/inventory"
)

func inventoryFromConfig(ctx context.Context, config map[string]string) (*inventory.Inventory, error) {
	return inventory.NewContext(ctx, config)
}

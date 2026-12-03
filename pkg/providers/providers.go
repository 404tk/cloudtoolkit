package providers

import (
	"context"
	"fmt"
	"strings"

	"github.com/404tk/cloudtoolkit/pkg/providers/alibaba"
	alireplay "github.com/404tk/cloudtoolkit/pkg/providers/alibaba/replay"
	"github.com/404tk/cloudtoolkit/pkg/providers/aws"
	awsreplay "github.com/404tk/cloudtoolkit/pkg/providers/aws/replay"
	"github.com/404tk/cloudtoolkit/pkg/providers/azure"
	azreplay "github.com/404tk/cloudtoolkit/pkg/providers/azure/replay"
	"github.com/404tk/cloudtoolkit/pkg/providers/gcp"
	gcpreplay "github.com/404tk/cloudtoolkit/pkg/providers/gcp/replay"
	"github.com/404tk/cloudtoolkit/pkg/providers/huawei"
	hwreplay "github.com/404tk/cloudtoolkit/pkg/providers/huawei/replay"
	"github.com/404tk/cloudtoolkit/pkg/providers/jdcloud"
	jdreplay "github.com/404tk/cloudtoolkit/pkg/providers/jdcloud/replay"
	"github.com/404tk/cloudtoolkit/pkg/providers/replay"
	"github.com/404tk/cloudtoolkit/pkg/providers/tencent"
	txreplay "github.com/404tk/cloudtoolkit/pkg/providers/tencent/replay"
	"github.com/404tk/cloudtoolkit/pkg/providers/ucloud"
	ucreplay "github.com/404tk/cloudtoolkit/pkg/providers/ucloud/replay"
	"github.com/404tk/cloudtoolkit/pkg/providers/volcengine"
	volcreplay "github.com/404tk/cloudtoolkit/pkg/providers/volcengine/replay"
	"github.com/404tk/cloudtoolkit/pkg/schema"
)

type Info struct {
	Name string
	Desc string
}

type entry struct {
	info Info
	new  func(context.Context, schema.Options) (schema.Provider, error)
}

var catalog = []entry{
	{
		info: Info{Name: "alibaba", Desc: "Alibaba Cloud"},
		new: func(ctx context.Context, block schema.Options) (schema.Provider, error) {
			if replay.IsActiveForProvider("alibaba") {
				return alibaba.NewWithConfigContext(ctx, block, alireplay.ClientConfig())
			}
			return alibaba.NewContext(ctx, block)
		},
	},
	{
		info: Info{Name: "aws", Desc: "Amazon Web Service"},
		new: func(ctx context.Context, block schema.Options) (schema.Provider, error) {
			if replay.IsActiveForProvider("aws") {
				return aws.NewWithConfigContext(ctx, block, awsreplay.ClientConfig())
			}
			return aws.NewContext(ctx, block)
		},
	},
	{
		info: Info{Name: "tencent", Desc: "Tencent Cloud"},
		new: func(ctx context.Context, block schema.Options) (schema.Provider, error) {
			if replay.IsActiveForProvider("tencent") {
				return tencent.NewWithConfigContext(ctx, block, txreplay.ClientConfig())
			}
			return tencent.NewContext(ctx, block)
		},
	},
	{
		info: Info{Name: "huawei", Desc: "Huawei Cloud"},
		new: func(ctx context.Context, block schema.Options) (schema.Provider, error) {
			if replay.IsActiveForProvider("huawei") {
				return huawei.NewWithConfigContext(ctx, block, hwreplay.ClientConfig())
			}
			return huawei.NewContext(ctx, block)
		},
	},
	{
		info: Info{Name: "azure", Desc: "Microsoft Azure"},
		new: func(ctx context.Context, block schema.Options) (schema.Provider, error) {
			if replay.IsActiveForProvider("azure") {
				return azure.NewWithConfigContext(ctx, block, azreplay.ClientConfig())
			}
			return azure.NewContext(ctx, block)
		},
	},
	{
		info: Info{Name: "volcengine", Desc: "Volcengine"},
		new: func(ctx context.Context, block schema.Options) (schema.Provider, error) {
			if replay.IsActiveForProvider("volcengine") {
				return volcengine.NewWithConfigContext(ctx, block, volcreplay.ClientConfig())
			}
			return volcengine.NewContext(ctx, block)
		},
	},
	{
		info: Info{Name: "jdcloud", Desc: "JDCloud"},
		new: func(ctx context.Context, block schema.Options) (schema.Provider, error) {
			if replay.IsActiveForProvider("jdcloud") {
				return jdcloud.NewWithConfigContext(ctx, block, jdreplay.ClientConfig())
			}
			return jdcloud.NewContext(ctx, block)
		},
	},
	{
		info: Info{Name: "gcp", Desc: "Google Cloud Platform"},
		new: func(ctx context.Context, block schema.Options) (schema.Provider, error) {
			if replay.IsActiveForProvider("gcp") {
				return gcp.NewWithConfigContext(ctx, block, gcpreplay.ClientConfig())
			}
			return gcp.NewContext(ctx, block)
		},
	},
	{
		info: Info{Name: "ucloud", Desc: "UCloud"},
		new: func(ctx context.Context, block schema.Options) (schema.Provider, error) {
			if replay.IsActiveForProvider("ucloud") {
				return ucloud.NewWithConfigContext(ctx, block, ucreplay.ClientConfig())
			}
			return ucloud.NewContext(ctx, block)
		},
	},
}

var catalogByName = func() map[string]entry {
	items := make(map[string]entry, len(catalog))
	for _, item := range catalog {
		items[item.info.Name] = item
	}
	return items
}()

func Supported() []Info {
	items := make([]Info, 0, len(catalog))
	for _, item := range catalog {
		items = append(items, item.info)
	}
	return items
}

func Supports(name string) bool {
	name = strings.TrimSpace(name)
	_, ok := catalogByName[name]
	return ok
}

func New(name string, block schema.Options) (schema.Provider, error) {
	return NewContext(context.Background(), name, block)
}

func NewContext(ctx context.Context, name string, block schema.Options) (schema.Provider, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	name = strings.TrimSpace(name)
	item, ok := catalogByName[name]
	if !ok {
		return nil, fmt.Errorf("invalid provider name found: %s", name)
	}
	return item.new(ctx, block)
}

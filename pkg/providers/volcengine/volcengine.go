package volcengine

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/404tk/cloudtoolkit/pkg/providers/internal/credverify"
	_api "github.com/404tk/cloudtoolkit/pkg/providers/volcengine/api"
	"github.com/404tk/cloudtoolkit/pkg/providers/volcengine/audit"
	_auth "github.com/404tk/cloudtoolkit/pkg/providers/volcengine/auth"
	"github.com/404tk/cloudtoolkit/pkg/providers/volcengine/billing"
	_dns "github.com/404tk/cloudtoolkit/pkg/providers/volcengine/dns"
	"github.com/404tk/cloudtoolkit/pkg/providers/volcengine/ecs"
	"github.com/404tk/cloudtoolkit/pkg/providers/volcengine/iam"
	"github.com/404tk/cloudtoolkit/pkg/providers/volcengine/rds"
	"github.com/404tk/cloudtoolkit/pkg/providers/volcengine/sms"
	"github.com/404tk/cloudtoolkit/pkg/providers/volcengine/tls"
	"github.com/404tk/cloudtoolkit/pkg/providers/volcengine/tos"
	"github.com/404tk/cloudtoolkit/pkg/runtime/env"
	"github.com/404tk/cloudtoolkit/pkg/runtime/vmexecspec"
	"github.com/404tk/cloudtoolkit/pkg/schema"
	"github.com/404tk/cloudtoolkit/utils"
)

type Provider struct {
	credential       _auth.Credential
	region           string
	apiClient        *_api.Client
	tosClientOptions []tos.Option
}

// New creates a new provider client for volcengine API.
func New(options schema.Options) (*Provider, error) {
	return NewContext(context.Background(), options)
}

// NewContext creates a new provider client for volcengine API with cancellation propagation.
func NewContext(ctx context.Context, options schema.Options) (*Provider, error) {
	return NewWithConfigContext(ctx, options, ClientConfig{})
}

type ClientConfig struct {
	APIOptions          []_api.Option
	TOSOptions          []tos.Option
	SkipCredentialCache bool
}

// NewWithConfig creates a new provider client with injected transport options.
// This keeps payload behavior intact while allowing replay/test clients to flow
// through the real provider and driver stack.
func NewWithConfig(options schema.Options, cfg ClientConfig) (*Provider, error) {
	return NewWithConfigContext(context.Background(), options, cfg)
}

// NewWithConfigContext creates a new provider client with injected transport
// options and caller cancellation/deadline propagation.
func NewWithConfigContext(ctx context.Context, options schema.Options, cfg ClientConfig) (*Provider, error) {
	return newProvider(ctx, options, cfg)
}

func newProvider(ctx context.Context, options schema.Options, cfg ClientConfig) (*Provider, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	credential, err := _auth.FromOptions(options)
	if err != nil {
		return nil, err
	}
	region, _ := options.GetMetadata(utils.Region)
	region = strings.TrimSpace(region)
	if strings.EqualFold(region, "all") {
		region = "all"
	}
	apiClient := _api.NewClient(credential, cfg.APIOptions...)
	provider := &Provider{
		credential:       credential,
		region:           region,
		apiClient:        apiClient,
		tosClientOptions: append([]tos.Option(nil), cfg.TOSOptions...),
	}

	if err := credverify.ForCloudlist(ctx, options, provider, cfg.SkipCredentialCache, func(ctx context.Context) (credverify.Result, error) {
		name, err := (&iam.Driver{Client: apiClient, Region: region}).GetProject(ctx)
		if err != nil {
			return credverify.Result{}, err
		}
		return credverify.Result{
			Summary:     "Current project: " + name,
			SessionUser: name,
		}, nil
	}); err != nil {
		return nil, err
	}

	return provider, nil
}

// Name returns the name of the provider
func (p *Provider) Name() string {
	return "volcengine"
}

// Resources returns the provider for a resource deployment source.
func (p *Provider) Resources(ctx context.Context) (schema.Resources, error) {
	collector := schema.NewResourceCollector(p.Name()).
		Register("balance", func(ctx context.Context, _ *schema.Resources) {
			(&billing.Driver{Client: p.apiClient, Region: p.region}).QueryAccountBalance(ctx)
		}).
		Register("host", func(ctx context.Context, list *schema.Resources) {
			d := &ecs.Driver{Client: p.apiClient, Region: p.region}
			hosts, err := d.GetResource(ctx)
			schema.AppendAssets(list, hosts)
			list.AddError("host", err)
		}).
		Register("domain", func(ctx context.Context, list *schema.Resources) {
			d := &_dns.Driver{Client: p.apiClient}
			domains, err := d.GetDomains(ctx)
			schema.AppendAssets(list, domains)
			list.AddError("domain", err)
		}).
		Register("account", func(ctx context.Context, list *schema.Resources) {
			d := &iam.Driver{Client: p.apiClient, Region: p.region}
			users, err := d.ListUsers(ctx)
			schema.AppendAssets(list, users)
			list.AddError("account", err)
		}).
		Register("database", func(ctx context.Context, list *schema.Resources) {
			d := &rds.Driver{Client: p.apiClient, Region: p.region}
			mysqls, err := d.ListMySQL(ctx)
			schema.AppendAssets(list, mysqls)
			list.AddError("database/mysql", err)
			list.AddError("database/mysql", d.PartialError())
			postgres, err := d.ListPostgreSQL(ctx)
			schema.AppendAssets(list, postgres)
			list.AddError("database/postgresql", err)
			list.AddError("database/postgresql", d.PartialError())
			mssqls, err := d.ListSQLServer(ctx)
			schema.AppendAssets(list, mssqls)
			list.AddError("database/sqlserver", err)
			list.AddError("database/sqlserver", d.PartialError())
		}).
		Register("bucket", func(ctx context.Context, list *schema.Resources) {
			d := p.newTOSDriver(p.region)
			storages, err := d.GetBuckets(ctx)
			schema.AppendAssets(list, storages)
			list.AddError("bucket", err)
		}).
		Register("log", func(ctx context.Context, list *schema.Resources) {
			d := &tls.Driver{Client: p.apiClient, Region: p.region}
			logs, err := d.GetLogs(ctx)
			schema.AppendAssets(list, logs)
			list.AddError("log", err)
		}).
		Register("sms", func(ctx context.Context, list *schema.Resources) {
			d := &sms.Driver{Client: p.apiClient, Region: p.region}
			result, err := d.GetResource(ctx)
			list.Sms = result
			list.AddError("sms", err)
		})

	return collector.Collect(ctx, env.From(ctx).Cloudlist)
}

func (p *Provider) UserManagement(ctx context.Context, action, username, password string) (schema.IAMResult, error) {
	driver := &iam.Driver{
		Client:   p.apiClient,
		Region:   p.region,
		UserName: username,
		Password: password,
	}

	switch action {
	case "add":
		return driver.AddUser(ctx)
	case "del":
		return driver.DelUser(ctx)
	default:
		return schema.IAMResult{}, fmt.Errorf("invalid action: %s (expected: add, del)", action)
	}
}

// RoleBinding implements schema.RoleBindingManager for volcengine IAM.
// `principal` is the IAM user name; `role` is the policy name (e.g.
// `AdministratorAccess`); `scope` is the policy type (`System` or `Custom`,
// defaulting to `System`).
func (p *Provider) RoleBinding(ctx context.Context, action, principal, role, scope string) (schema.RoleBindingResult, error) {
	driver := &iam.Driver{Client: p.apiClient, Region: p.region}
	resolvedScope := scope
	if strings.TrimSpace(resolvedScope) == "" {
		resolvedScope = "System"
	}
	result := schema.RoleBindingResult{
		Action:    action,
		Principal: principal,
		Role:      role,
		Scope:     resolvedScope,
	}
	switch action {
	case "list":
		bindings, err := driver.ListRoleBindings(ctx, principal)
		if err != nil {
			return result, err
		}
		result.Bindings = bindings
		result.Message = fmt.Sprintf("%d policies attached to user %s", len(bindings), principal)
		return result, nil
	case "add":
		if err := driver.AttachPolicy(ctx, principal, role, resolvedScope); err != nil {
			return result, err
		}
		result.Message = fmt.Sprintf("attached policy %s (%s) to user %s", role, resolvedScope, principal)
		return result, nil
	case "del":
		if err := driver.DetachPolicy(ctx, principal, role, resolvedScope); err != nil {
			return result, err
		}
		result.Message = fmt.Sprintf("detached policy %s (%s) from user %s", role, resolvedScope, principal)
		return result, nil
	}
	return result, fmt.Errorf("volcengine: unsupported role-binding action %q", action)
}

// IAMCredential implements schema.IAMCredentialManager for volcengine IAM
// AccessKey lifecycle. `principal` is the IAM user name (required for create
// and delete; optional for list).
func (p *Provider) IAMCredential(ctx context.Context, action, principal, credentialID string) (schema.IAMCredentialResult, error) {
	driver := &iam.Driver{Client: p.apiClient, Region: p.region}
	result := schema.IAMCredentialResult{
		Action:       action,
		Principal:    principal,
		CredentialID: credentialID,
	}
	switch action {
	case "list":
		creds, err := driver.ListAccessKeys(ctx, principal)
		if err != nil {
			return result, err
		}
		result.Credentials = creds
		result.Message = fmt.Sprintf("%d access keys on %s", len(creds), principal)
		return result, nil
	case "create":
		cred, secret, err := driver.CreateAccessKey(ctx, principal)
		if err != nil {
			return result, err
		}
		result.CredentialID = cred.CredentialID
		result.CredentialData = secret
		result.Message = fmt.Sprintf("minted access key %s for %s", cred.CredentialID, principal)
		return result, nil
	case "delete":
		if err := driver.DeleteAccessKey(ctx, principal, credentialID); err != nil {
			return result, err
		}
		result.Message = fmt.Sprintf("revoked access key %s on %s", credentialID, principal)
		return result, nil
	}
	return result, fmt.Errorf("volcengine: unsupported iam-credential action %q", action)
}

// EventDump implements schema.EventReader for Volcengine CloudTrail. Action
// `dump` lists recent operation events; `whitelist` is unsupported because
// CloudTrail is read-only.
func (p *Provider) EventDump(ctx context.Context, action, args string) (schema.EventActionResult, error) {
	driver := &audit.Driver{Client: p.apiClient, Region: p.region, AccessKey: p.credential.AccessKey}
	switch action {
	case "dump":
		events, err := driver.DumpEvents(ctx, args)
		if err != nil {
			return schema.EventActionResult{}, err
		}
		return schema.EventActionResult{
			Action: "dump",
			Scope:  args,
			Events: events,
		}, nil
	case "whitelist":
		return driver.HandleEvents(ctx, args)
	default:
		return schema.EventActionResult{}, fmt.Errorf("invalid action: %s (expected: dump, whitelist)", action)
	}
}

func (p *Provider) BucketDump(ctx context.Context, action, bucketName string) ([]schema.BucketResult, error) {
	driver := p.newTOSDriver(p.region)
	infos, err := p.bucketInfos(ctx, driver, bucketName)
	if err != nil {
		return nil, fmt.Errorf("list buckets: %w", err)
	}

	switch action {
	case "list":
		return driver.ListObjects(ctx, infos)
	case "total":
		return driver.TotalObjects(ctx, infos)
	default:
		return nil, fmt.Errorf("invalid action: %s (expected: list, total)", action)
	}
}

// BucketACL implements schema.BucketACLManager for volcengine TOS. `level`
// accepts the canned TOS ACL values (private / public-read / public-read-write)
// or friendly aliases resolved by tos.NormalizeTOSACL.
func (p *Provider) BucketACL(ctx context.Context, action, container, level string) (schema.BucketACLResult, error) {
	driver := p.newTOSDriver(p.region)
	result := schema.BucketACLResult{
		Action:    action,
		Container: container,
		Level:     level,
	}
	switch action {
	case "audit":
		entries, err := driver.AuditBucketACL(ctx, container)
		if err != nil {
			return result, err
		}
		result.Containers = entries
		result.Message = fmt.Sprintf("%d buckets audited", len(entries))
		return result, nil
	case "expose":
		applied, err := driver.ExposeBucket(ctx, container, level)
		if err != nil {
			return result, err
		}
		result.Level = applied
		result.Message = fmt.Sprintf("bucket %s set to %s", container, applied)
		return result, nil
	case "unexpose":
		if err := driver.UnexposeBucket(ctx, container); err != nil {
			return result, err
		}
		result.Level = tos.TOSACLPrivate
		result.Message = fmt.Sprintf("bucket %s reverted to private", container)
		return result, nil
	}
	return result, fmt.Errorf("volcengine: unsupported bucket-acl action %q", action)
}

// DBManagement implements schema.DBManager for Volcengine RDS. The driver
// auto-detects the sub-service (mysql / postgres / mssql) from the instanceID
// prefix; username/password come from the `rds-account-check` config.
func (p *Provider) DBManagement(ctx context.Context, action, instanceID string) (schema.DatabaseActionResult, error) {
	driver := &rds.Driver{Client: p.apiClient, Region: p.region}
	switch action {
	case "useradd":
		return driver.CreateAccount(ctx, instanceID)
	case "userdel":
		return driver.DeleteAccount(ctx, instanceID)
	default:
		return schema.DatabaseActionResult{}, fmt.Errorf("invalid action: %s (expected: useradd, userdel)", action)
	}
}

func (p *Provider) ExecuteCloudVMCommand(ctx context.Context, instanceID, cmd string) (schema.CommandResult, error) {
	if osType, command, ok := vmexecspec.Parse(cmd); ok {
		if p.region == "" || p.region == "all" {
			return schema.CommandResult{}, fmt.Errorf("headless shell requires explicit region")
		}
		driver := &ecs.Driver{Client: p.apiClient, Region: p.region}
		output, err := driver.RunCommandContext(ctx, instanceID, osType, command)
		if err != nil {
			return schema.CommandResult{}, err
		}
		return schema.CommandResult{Output: output}, nil
	}

	host, ok := p.lookupHost(instanceID)
	if !ok {
		return schema.CommandResult{}, fmt.Errorf("unable to resolve instance metadata, run `cloudlist` first and retry")
	}

	command, err := base64.StdEncoding.DecodeString(cmd)
	if err != nil {
		return schema.CommandResult{}, err
	}

	driver := &ecs.Driver{Client: p.apiClient, Region: host.Region}
	output, err := driver.RunCommandContext(ctx, instanceID, host.OSType, string(command))
	if err != nil {
		return schema.CommandResult{}, err
	}
	return schema.CommandResult{Output: output}, nil
}

func (p *Provider) lookupHost(instanceID string) (schema.Host, bool) {
	for _, host := range ecs.GetCacheHostList() {
		if host.ID == instanceID || host.HostName == instanceID {
			return host, true
		}
	}
	return schema.Host{}, false
}

func (p *Provider) bucketInfos(ctx context.Context, driver *tos.Driver, bucketName string) (map[string]string, error) {
	infos := make(map[string]string)
	bucketName = strings.TrimSpace(bucketName)
	switch {
	case bucketName == "":
		return nil, fmt.Errorf("empty bucket name")
	case bucketName == "all":
		buckets, err := driver.GetBuckets(ctx)
		if err != nil {
			return nil, err
		}
		for _, bucket := range buckets {
			infos[bucket.BucketName] = bucket.Region
		}
		if len(infos) == 0 {
			return nil, fmt.Errorf("no buckets found")
		}
		return infos, nil
	case p.region != "" && p.region != "all":
		infos[bucketName] = p.region
		return infos, nil
	default:
		buckets, err := driver.GetBuckets(ctx)
		if err != nil {
			return nil, err
		}
		for _, bucket := range buckets {
			if bucket.BucketName == bucketName {
				infos[bucket.BucketName] = bucket.Region
				return infos, nil
			}
		}
		return nil, fmt.Errorf("bucket %s region not found; set region explicitly or use `list all` first", bucketName)
	}
}

func (p *Provider) newTOSDriver(region string) *tos.Driver {
	return tos.NewDriver(p.credential, region, p.tosClientOptions...)
}

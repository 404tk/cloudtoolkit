package tencent

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/404tk/cloudtoolkit/pkg/providers/internal/credverify"
	"github.com/404tk/cloudtoolkit/pkg/providers/tencent/api"
	"github.com/404tk/cloudtoolkit/pkg/providers/tencent/auth"
	"github.com/404tk/cloudtoolkit/pkg/providers/tencent/billing"
	"github.com/404tk/cloudtoolkit/pkg/providers/tencent/cdb"
	"github.com/404tk/cloudtoolkit/pkg/providers/tencent/cloudaudit"
	"github.com/404tk/cloudtoolkit/pkg/providers/tencent/cls"
	"github.com/404tk/cloudtoolkit/pkg/providers/tencent/cos"
	"github.com/404tk/cloudtoolkit/pkg/providers/tencent/cvm"
	"github.com/404tk/cloudtoolkit/pkg/providers/tencent/dns"
	"github.com/404tk/cloudtoolkit/pkg/providers/tencent/iam"
	"github.com/404tk/cloudtoolkit/pkg/providers/tencent/lighthouse"
	"github.com/404tk/cloudtoolkit/pkg/providers/tencent/sms"
	"github.com/404tk/cloudtoolkit/pkg/providers/tencent/tat"
	"github.com/404tk/cloudtoolkit/pkg/runtime/env"
	"github.com/404tk/cloudtoolkit/pkg/runtime/vmexecspec"
	"github.com/404tk/cloudtoolkit/pkg/schema"
	"github.com/404tk/cloudtoolkit/utils"
)

// Provider is a data provider for tencent API
type Provider struct {
	apiCredential auth.Credential
	apiClient     *api.Client
	clientOptions []api.Option
	cosClientOpts []cos.Option
	region        string
}

// New creates a new provider client for tencent API
func New(options schema.Options) (*Provider, error) {
	return NewContext(context.Background(), options)
}

// NewContext creates a new provider client for tencent API with cancellation propagation.
func NewContext(ctx context.Context, options schema.Options) (*Provider, error) {
	return NewWithConfigContext(ctx, options, ClientConfig{})
}

// ClientConfig injects transport options while preserving provider behavior.
type ClientConfig struct {
	APIOptions          []api.Option
	COSOptions          []cos.Option
	SkipCredentialCache bool
}

// NewWithConfig creates a provider with injected client configuration.
func NewWithConfig(options schema.Options, cfg ClientConfig) (*Provider, error) {
	return NewWithConfigContext(context.Background(), options, cfg)
}

// NewWithConfigContext creates a provider with injected client configuration
// and caller cancellation/deadline propagation.
func NewWithConfigContext(ctx context.Context, options schema.Options, cfg ClientConfig) (*Provider, error) {
	return newProviderWithConfig(ctx, options, cfg)
}

func newProvider(options schema.Options, clientOptions ...api.Option) (*Provider, error) {
	return newProviderWithConfig(context.Background(), options, ClientConfig{APIOptions: clientOptions})
}

func newProviderWithConfig(ctx context.Context, options schema.Options, cfg ClientConfig) (*Provider, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	credential, err := auth.FromOptions(options)
	if err != nil {
		return nil, err
	}
	region, _ := options.GetMetadata(utils.Region)
	region = strings.TrimSpace(region)
	if strings.EqualFold(region, "all") {
		region = "all"
	}
	opts := append([]api.Option(nil), cfg.APIOptions...)
	apiClient := api.NewClient(credential, opts...)
	provider := &Provider{
		apiCredential: credential,
		apiClient:     apiClient,
		clientOptions: opts,
		cosClientOpts: append([]cos.Option(nil), cfg.COSOptions...),
		region:        region,
	}

	if err := credverify.ForCloudlist(ctx, options, provider, cfg.SkipCredentialCache, func(ctx context.Context) (credverify.Result, error) {
		var response api.GetCallerIdentityResponse
		err := apiClient.DoJSON(
			ctx,
			"sts",
			"2018-08-13",
			"GetCallerIdentity",
			"ap-guangzhou",
			api.GetCallerIdentityRequest{},
			&response,
		)
		if err != nil {
			return credverify.Result{}, err
		}
		return credverify.Result{
			Summary:     "Current account ARN: " + response.Response.Arn,
			SessionUser: response.Response.Type,
		}, nil
	}); err != nil {
		return nil, err
	}

	return provider, nil
}

// Name returns the name of the provider
func (p *Provider) Name() string {
	return "tencent"
}

// Resources returns the provider for a resource deployment source.
func (p *Provider) Resources(ctx context.Context) (schema.Resources, error) {
	collector := schema.NewResourceCollector(p.Name()).
		Register("balance", func(ctx context.Context, _ *schema.Resources) {
			d := &billing.Driver{Cred: p.apiCredential, Region: p.region}
			d.SetClientOptions(p.clientOptions...)
			d.QueryAccountBalance(ctx)
		}).
		Register("host", func(ctx context.Context, list *schema.Resources) {
			cvmprovider := &cvm.Driver{Credential: p.apiCredential, Region: p.region}
			cvmprovider.SetClientOptions(p.clientOptions...)
			cvms, err := cvmprovider.GetResource(ctx)
			schema.AppendAssets(list, cvms)
			list.AddError("host/cvm", err)
			list.AddError("host/cvm", cvmprovider.PartialError())

			light := &lighthouse.Driver{Credential: p.apiCredential, Region: p.region}
			light.SetClientOptions(p.clientOptions...)
			lights, err := light.GetResource(ctx)
			schema.AppendAssets(list, lights)
			list.AddError("host/lighthouse", err)
			list.AddError("host/lighthouse", light.PartialError())

			allHosts := append(cvms, lights...)
			tat.SetCacheHostList(allHosts)
		}).
		Register("domain", func(ctx context.Context, list *schema.Resources) {
			dnsprovider := &dns.Driver{Credential: p.apiCredential, Region: p.region}
			dnsprovider.SetClientOptions(p.clientOptions...)
			domains, err := dnsprovider.GetDomains(ctx)
			schema.AppendAssets(list, domains)
			list.AddError("domain", err)
		}).
		Register("account", func(ctx context.Context, list *schema.Resources) {
			camprovider := &iam.Driver{Credential: p.apiCredential}
			camprovider.SetClientOptions(p.clientOptions...)
			users, err := camprovider.ListUsers(ctx)
			schema.AppendAssets(list, users)
			list.AddError("account", err)
		}).
		Register("database", func(ctx context.Context, list *schema.Resources) {
			cdbprovider := &cdb.Driver{Credential: p.apiCredential, Region: p.region}
			cdbprovider.SetClientOptions(p.clientOptions...)
			mysqls, err := cdbprovider.ListMySQL(ctx)
			schema.AppendAssets(list, mysqls)
			list.AddError("database/mysql", err)
			list.AddError("database/mysql", cdbprovider.PartialError())
			mariadbs, err := cdbprovider.ListMariaDB(ctx)
			schema.AppendAssets(list, mariadbs)
			list.AddError("database/mariadb", err)
			list.AddError("database/mariadb", cdbprovider.PartialError())
			postgres, err := cdbprovider.ListPostgreSQL(ctx)
			schema.AppendAssets(list, postgres)
			list.AddError("database/postgresql", err)
			list.AddError("database/postgresql", cdbprovider.PartialError())
			mssqls, err := cdbprovider.ListSQLServer(ctx)
			schema.AppendAssets(list, mssqls)
			list.AddError("database/sqlserver", err)
			list.AddError("database/sqlserver", cdbprovider.PartialError())
		}).
		Register("bucket", func(ctx context.Context, list *schema.Resources) {
			cosprovider := p.newCOSDriver()
			storages, err := cosprovider.GetBuckets(ctx)
			schema.AppendAssets(list, storages)
			list.AddError("bucket", err)
		}).
		Register("log", func(ctx context.Context, list *schema.Resources) {
			clsDriver := &cls.Driver{Credential: p.apiCredential, Region: p.region}
			clsDriver.SetClientOptions(p.clientOptions...)
			logs, err := clsDriver.GetLogs(ctx)
			schema.AppendAssets(list, logs)
			list.AddError("log", err)
		}).
		Register("sms", func(ctx context.Context, list *schema.Resources) {
			smsDriver := &sms.Driver{Credential: p.apiCredential, Region: p.region}
			smsDriver.SetClientOptions(p.clientOptions...)
			result, err := smsDriver.GetResource(ctx)
			list.Sms = result
			list.AddError("sms", err)
		})

	return collector.Collect(ctx, env.From(ctx).Cloudlist)
}

func (p *Provider) UserManagement(ctx context.Context, action, username, password string) (schema.IAMResult, error) {
	c := &iam.Driver{Credential: p.apiCredential}
	c.SetClientOptions(p.clientOptions...)
	switch action {
	case "add":
		c.UserName = username
		c.Password = password
		return c.AddUser(ctx)
	case "del":
		c.UserName = username
		return c.DelUser(ctx)
	case "shadow":
		c.RoleName = username
		c.Uin = password
		return c.AddRole(ctx)
	case "delrole":
		c.RoleName = username
		return c.DelRole(ctx)
	default:
		return schema.IAMResult{}, fmt.Errorf("invalid action: %s (expected: add, del, shadow, delrole)", action)
	}
}

// RoleBinding implements schema.RoleBindingManager for tencent CAM. `principal`
// is a CAM sub-user name; `role` is a numeric policyID (or the friendly name
// "AdministratorAccess" → 1). `scope` is reserved (CAM user attachments are
// account-wide).
func (p *Provider) RoleBinding(ctx context.Context, action, principal, role, scope string) (schema.RoleBindingResult, error) {
	c := &iam.Driver{Credential: p.apiCredential}
	c.SetClientOptions(p.clientOptions...)
	result := schema.RoleBindingResult{
		Action:    action,
		Principal: principal,
		Role:      role,
		Scope:     scope,
	}
	switch action {
	case "list":
		bindings, err := c.ListRoleBindings(ctx, principal)
		if err != nil {
			return result, err
		}
		result.Bindings = bindings
		result.Message = fmt.Sprintf("%d policies attached to user %s", len(bindings), principal)
		return result, nil
	case "add", "del":
		policyID, err := iam.ResolvePolicyID(role)
		if err != nil {
			return result, err
		}
		result.AssignmentID = fmt.Sprintf("%d", policyID)
		if action == "add" {
			if err := c.AttachPolicy(ctx, principal, policyID); err != nil {
				return result, err
			}
			result.Message = fmt.Sprintf("attached policyID %d to user %s", policyID, principal)
			return result, nil
		}
		if err := c.DetachPolicy(ctx, principal, policyID); err != nil {
			return result, err
		}
		result.Message = fmt.Sprintf("detached policyID %d from user %s", policyID, principal)
		return result, nil
	}
	return result, fmt.Errorf("tencent: unsupported role-binding action %q", action)
}

func (p *Provider) BucketDump(ctx context.Context, action, bucketName string) ([]schema.BucketResult, error) {
	cosprovider := p.newCOSDriver()
	switch action {
	case "list":
		infos, err := p.bucketInfos(ctx, cosprovider, bucketName)
		if err != nil {
			return nil, fmt.Errorf("list buckets: %w", err)
		}
		return cosprovider.ListObjects(ctx, infos)
	case "total":
		infos, err := p.bucketInfos(ctx, cosprovider, bucketName)
		if err != nil {
			return nil, fmt.Errorf("list buckets: %w", err)
		}
		return cosprovider.TotalObjects(ctx, infos)
	default:
		return nil, fmt.Errorf("invalid action: %s (expected: list, total)", action)
	}
}

// IAMCredential implements schema.IAMCredentialManager for tencent CAM
// AccessKey lifecycle. `principal` is the CAM user name (required for create
// and delete; optional for list). `credentialID` is the AccessKeyId.
func (p *Provider) IAMCredential(ctx context.Context, action, principal, credentialID string) (schema.IAMCredentialResult, error) {
	driver := &iam.Driver{Credential: p.apiCredential}
	driver.SetClientOptions(p.clientOptions...)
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
	return result, fmt.Errorf("tencent: unsupported iam-credential action %q", action)
}

// DBManagement implements schema.DBManager for Tencent CDB. `useradd` provisions
// an account from the `rds-account-check` config; `userdel` removes it.
func (p *Provider) DBManagement(ctx context.Context, action, instanceID string) (schema.DatabaseActionResult, error) {
	cdbprovider := &cdb.Driver{Credential: p.apiCredential, Region: p.region}
	cdbprovider.SetClientOptions(p.clientOptions...)
	switch action {
	case "useradd":
		return cdbprovider.CreateAccount(ctx, instanceID)
	case "userdel":
		return cdbprovider.DeleteAccount(ctx, instanceID)
	default:
		return schema.DatabaseActionResult{}, fmt.Errorf("invalid action: %s (expected: useradd, userdel)", action)
	}
}

// BucketACL implements schema.BucketACLManager for tencent COS. `level`
// accepts canned COS ACL values (private / public-read / public-read-write
// / authenticated-read) or friendly aliases resolved by cos.NormalizeCOSACL.
func (p *Provider) BucketACL(ctx context.Context, action, container, level string) (schema.BucketACLResult, error) {
	driver := p.newCOSDriver()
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
		result.Level = cos.COSACLPrivate
		result.Message = fmt.Sprintf("bucket %s reverted to private", container)
		return result, nil
	}
	return result, fmt.Errorf("tencent: unsupported bucket-acl action %q", action)
}

// EventDump implements schema.EventReader for tencent CloudAudit. The
// `dump` action lists recent operation log entries via `LookUpEvents`.
// Tencent CloudAudit is read-only, so the `whitelist` action returns a
// clear unsupported-action error rather than silently no-op.
func (p *Provider) EventDump(ctx context.Context, action, args string) (schema.EventActionResult, error) {
	d := &cloudaudit.Driver{Credential: p.apiCredential}
	d.SetClientOptions(p.clientOptions...)
	switch action {
	case "dump":
		events, err := d.DumpEvents(ctx, args)
		if err != nil {
			return schema.EventActionResult{}, err
		}
		return schema.EventActionResult{
			Action: "dump",
			Scope:  args,
			Events: events,
		}, nil
	case "whitelist":
		return d.HandleEvents(ctx, args)
	default:
		return schema.EventActionResult{}, fmt.Errorf("invalid action: %s (expected: dump, whitelist)", action)
	}
}

func (p *Provider) ExecuteCloudVMCommand(ctx context.Context, instanceID, cmd string) (schema.CommandResult, error) {
	if osType, command, ok := vmexecspec.Parse(cmd); ok {
		if p.region == "" || p.region == "all" {
			return schema.CommandResult{}, fmt.Errorf("headless shell requires explicit region")
		}
		d := tat.Driver{Credential: p.apiCredential, Region: p.region}
		d.SetClientOptions(p.clientOptions...)
		output, err := d.RunCommandContext(ctx, instanceID, osType, command)
		if err != nil {
			return schema.CommandResult{}, err
		}
		return schema.CommandResult{Output: output}, nil
	}

	host, ok := p.lookupHost(instanceID)
	if !ok {
		return schema.CommandResult{}, fmt.Errorf("unable to resolve instance metadata, retry: shell <instance-id>")
	}
	d := tat.Driver{Credential: p.apiCredential, Region: host.Region}
	d.SetClientOptions(p.clientOptions...)
	command, err := base64.StdEncoding.DecodeString(cmd)
	if err != nil {
		return schema.CommandResult{}, err
	}
	output, err := d.RunCommandContext(ctx, instanceID, host.OSType, string(command))
	if err != nil {
		return schema.CommandResult{}, err
	}
	return schema.CommandResult{Output: output}, nil
}

func (p *Provider) lookupHost(instanceID string) (schema.Host, bool) {
	for _, host := range tat.GetCacheHostList() {
		if host.ID == instanceID || host.HostName == instanceID {
			return host, true
		}
	}
	return schema.Host{}, false
}

func (p *Provider) bucketInfos(ctx context.Context, driver *cos.Driver, bucketName string) (map[string]string, error) {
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

func (p *Provider) newCOSDriver() *cos.Driver {
	return cos.NewDriver(p.apiCredential, p.cosClientOpts...)
}

// Package provider is the OpenTofu/Terraform provider for Zulip.
package provider

import (
	"context"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/directionless/terraform-provider-zulip/internal/zulip"
)

var (
	_ provider.Provider                       = (*zulipProvider)(nil)
	_ provider.ProviderWithEphemeralResources = (*zulipProvider)(nil)
)

// New returns a function that makes the provider, as providerserver wants.
func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &zulipProvider{version: version}
	}
}

type zulipProvider struct {
	version string
}

type providerModel struct {
	URL        types.String `tfsdk:"url"`
	Email      types.String `tfsdk:"email"`
	APIKey     types.String `tfsdk:"api_key"`
	CACertFile types.String `tfsdk:"ca_cert_file"`
}

func (p *zulipProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "zulip"
	resp.Version = p.version
}

func (p *zulipProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manage Zulip bots, channels and channel subscriptions. Authenticate as a " +
			"human user who may create bots and channels; an administrator isn't needed unless " +
			"your organization restricts those. The bots and channels belong to this user.",
		Attributes: map[string]schema.Attribute{
			"url": schema.StringAttribute{
				Description: "The Zulip server's URL, such as https://chat.example.com. " +
					"Defaults to the ZULIP_URL environment variable.",
				Optional: true,
			},
			"email": schema.StringAttribute{
				Description: "The email of the user to authenticate as. Defaults to ZULIP_EMAIL.",
				Optional:    true,
			},
			"api_key": schema.StringAttribute{
				Description: "That user's API key. Defaults to ZULIP_API_KEY.",
				Optional:    true,
				Sensitive:   true,
			},
			"ca_cert_file": schema.StringAttribute{
				Description: "A PEM file of CA certificates to trust besides the system's, for " +
					"servers with a private CA. Defaults to ZULIP_CA_CERT_FILE.",
				Optional: true,
			},
		},
	}
}

func valueOrEnv(v types.String, env string) string {
	if !v.IsNull() && !v.IsUnknown() {
		return v.ValueString()
	}
	return os.Getenv(env)
}

func (p *zulipProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var cfg providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}

	for name, v := range map[string]types.String{"url": cfg.URL, "email": cfg.Email, "api_key": cfg.APIKey} {
		if v.IsUnknown() {
			resp.Diagnostics.AddAttributeError(path.Root(name), "Unknown provider configuration",
				"The provider's "+name+" isn't known until apply. Set it from a value known at plan time.")
		}
	}
	if resp.Diagnostics.HasError() {
		return
	}

	client, err := zulip.NewClient(zulip.Config{
		URL:        valueOrEnv(cfg.URL, "ZULIP_URL"),
		Email:      valueOrEnv(cfg.Email, "ZULIP_EMAIL"),
		APIKey:     valueOrEnv(cfg.APIKey, "ZULIP_API_KEY"),
		CACertFile: valueOrEnv(cfg.CACertFile, "ZULIP_CA_CERT_FILE"),
	})
	if err != nil {
		resp.Diagnostics.AddError("Configuring the Zulip client", err.Error())
		return
	}
	client.UserAgent = "terraform-provider-zulip/" + p.version

	resp.ResourceData = client
	resp.EphemeralResourceData = client
	resp.DataSourceData = client
}

func (p *zulipProvider) Resources(_ context.Context) []func() resource.Resource {
	return []func() resource.Resource{
		newBotResource,
		newChannelResource,
		newChannelSubscriptionResource,
	}
}

func (p *zulipProvider) EphemeralResources(_ context.Context) []func() ephemeral.EphemeralResource {
	return []func() ephemeral.EphemeralResource{
		newBotAPIKeyEphemeral,
	}
}

func (p *zulipProvider) DataSources(_ context.Context) []func() datasource.DataSource {
	return nil
}

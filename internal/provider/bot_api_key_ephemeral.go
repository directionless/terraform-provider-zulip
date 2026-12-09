package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/directionless/terraform-provider-zulip/internal/zulip"
)

var (
	_ ephemeral.EphemeralResource              = (*botAPIKeyEphemeral)(nil)
	_ ephemeral.EphemeralResourceWithConfigure = (*botAPIKeyEphemeral)(nil)
)

func newBotAPIKeyEphemeral() ephemeral.EphemeralResource { return &botAPIKeyEphemeral{} }

type botAPIKeyEphemeral struct {
	client *zulip.Client
}

type botAPIKeyModel struct {
	BotID  types.Int64  `tfsdk:"bot_id"`
	Email  types.String `tfsdk:"email"`
	APIKey types.String `tfsdk:"api_key"`
}

func (e *botAPIKeyEphemeral) Metadata(_ context.Context, req ephemeral.MetadataRequest, resp *ephemeral.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_bot_api_key"
}

func (e *botAPIKeyEphemeral) Schema(_ context.Context, _ ephemeral.SchemaRequest, resp *ephemeral.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Reads a bot's current API key at apply time, without storing it in plan " +
			"or state. Pass it to write-only attributes, such as aws_ssm_parameter's value_wo. " +
			"The bot's owner and organization administrators can read its key (on Zulip " +
			"before 12.0, only the owner).",
		Attributes: map[string]schema.Attribute{
			"bot_id": schema.Int64Attribute{
				Description: "The bot's user ID: zulip_bot's id.",
				Required:    true,
			},
			"email": schema.StringAttribute{
				Description: "The bot's email, which goes with the key.",
				Computed:    true,
			},
			"api_key": schema.StringAttribute{
				Description: "The bot's API key.",
				Computed:    true,
				Sensitive:   true,
			},
		},
	}
}

func (e *botAPIKeyEphemeral) Configure(_ context.Context, req ephemeral.ConfigureRequest, resp *ephemeral.ConfigureResponse) {
	e.client = clientFrom(req.ProviderData, &resp.Diagnostics)
}

func (e *botAPIKeyEphemeral) Open(ctx context.Context, req ephemeral.OpenRequest, resp *ephemeral.OpenResponse) {
	var data botAPIKeyModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	key, err := e.client.GetBotAPIKey(ctx, data.BotID.ValueInt64())
	if err != nil {
		resp.Diagnostics.AddError("Reading Zulip bot API key", err.Error())
		return
	}
	user, err := e.client.GetUser(ctx, data.BotID.ValueInt64())
	if err != nil {
		resp.Diagnostics.AddError("Reading Zulip bot", err.Error())
		return
	}
	data.APIKey = types.StringValue(key)
	data.Email = types.StringValue(user.Email)
	resp.Diagnostics.Append(resp.Result.Set(ctx, &data)...)
}

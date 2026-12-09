package provider

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringdefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/directionless/terraform-provider-zulip/internal/zulip"
)

var (
	_ resource.Resource                = (*botResource)(nil)
	_ resource.ResourceWithConfigure   = (*botResource)(nil)
	_ resource.ResourceWithImportState = (*botResource)(nil)
)

// botTypes maps the schema's bot_type values to Zulip's numbers.
var botTypes = map[string]int{
	"generic":          zulip.BotTypeGeneric,
	"incoming_webhook": zulip.BotTypeIncomingWebhook,
}

func botTypeName(n int) string {
	for name, v := range botTypes {
		if v == n {
			return name
		}
	}
	return strconv.Itoa(n)
}

func newBotResource() resource.Resource { return &botResource{} }

type botResource struct {
	client *zulip.Client
}

type botModel struct {
	ID        types.Int64  `tfsdk:"id"`
	FullName  types.String `tfsdk:"full_name"`
	ShortName types.String `tfsdk:"short_name"`
	BotType   types.String `tfsdk:"bot_type"`
	Email     types.String `tfsdk:"email"`
}

func (r *botResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_bot"
}

func (r *botResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "A Zulip bot, owned by the provider's user. The bot's API key is not kept " +
			"in state: read it with the zulip_bot_api_key ephemeral resource.\n\n" +
			"Zulip never deletes users, so destroying this resource deactivates the bot. " +
			"Its email (and so its short_name) stays taken.",
		Attributes: map[string]schema.Attribute{
			"id": schema.Int64Attribute{
				Description:   "The bot's user ID.",
				Computed:      true,
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
			"full_name": schema.StringAttribute{
				Description: "The bot's display name.",
				Required:    true,
			},
			"short_name": schema.StringAttribute{
				Description: "The bot's username. Its email becomes <short_name>-bot@<domain>. " +
					"Changing it creates a new bot.",
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"bot_type": schema.StringAttribute{
				Description: "generic (the default) or incoming_webhook, which may only send " +
					"messages. Changing it creates a new bot.",
				Optional:      true,
				Computed:      true,
				Default:       stringdefault.StaticString("generic"),
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators:    []validator.String{oneOf(sortedKeys(botTypes)...)},
			},
			"email": schema.StringAttribute{
				Description:   "The bot's email, which it authenticates with.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *botResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFrom(req.ProviderData, &resp.Diagnostics)
}

func (r *botResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan botModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	created, err := r.client.CreateBot(ctx, zulip.CreateBotRequest{
		FullName:  plan.FullName.ValueString(),
		ShortName: plan.ShortName.ValueString(),
		BotType:   botTypes[plan.BotType.ValueString()],
	})
	if err != nil {
		detail := err.Error()
		if strings.Contains(strings.ToLower(detail), "already in use") {
			detail += "\n\nZulip keeps deactivated bots, so a bot destroyed earlier may still hold " +
				"this short_name. Reactivate it in Zulip and import it, or pick another short_name."
		}
		resp.Diagnostics.AddError("Creating Zulip bot", detail)
		return
	}

	plan.ID = types.Int64Value(created.UserID)
	// Save the ID first, so a failure below doesn't lose track of the bot.
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), plan.ID)...)

	user, err := r.client.GetUser(ctx, created.UserID)
	if err != nil {
		resp.Diagnostics.AddError("Reading new Zulip bot", err.Error())
		return
	}
	plan.Email = types.StringValue(user.Email)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *botResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state botModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	user, err := r.client.GetUser(ctx, state.ID.ValueInt64())
	if zulip.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Reading Zulip bot", err.Error())
		return
	}
	if !user.IsBot {
		resp.Diagnostics.AddError("Reading Zulip bot",
			fmt.Sprintf("user %d (%s) is not a bot", user.UserID, user.Email))
		return
	}
	if !user.IsActive {
		// Deactivated outside of OpenTofu: plan to create it again.
		resp.State.RemoveResource(ctx)
		return
	}

	state.FullName = types.StringValue(user.FullName)
	state.Email = types.StringValue(user.Email)
	if user.BotType != nil {
		state.BotType = types.StringValue(botTypeName(*user.BotType))
	}
	if state.ShortName.IsNull() {
		// After an import: Zulip doesn't return the short name, but the
		// email is <short_name>-bot@<domain>.
		local, _, _ := strings.Cut(user.Email, "@")
		state.ShortName = types.StringValue(strings.TrimSuffix(local, "-bot"))
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *botResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state botModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// full_name is the only attribute that changes in place.
	if !plan.FullName.Equal(state.FullName) {
		if err := r.client.UpdateBotFullName(ctx, state.ID.ValueInt64(), plan.FullName.ValueString()); err != nil {
			resp.Diagnostics.AddError("Updating Zulip bot", err.Error())
			return
		}
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *botResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state botModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	err := r.client.DeactivateBot(ctx, state.ID.ValueInt64())
	if err != nil && !zulip.IsNotFound(err) {
		resp.Diagnostics.AddError("Deactivating Zulip bot", err.Error())
	}
}

func (r *botResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	id, err := strconv.ParseInt(req.ID, 10, 64)
	if err != nil {
		resp.Diagnostics.AddError("Importing Zulip bot",
			fmt.Sprintf("the import ID is the bot's numeric user ID, not %q", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
}

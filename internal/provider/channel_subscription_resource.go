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
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/directionless/terraform-provider-zulip/internal/zulip"
)

var (
	_ resource.Resource                = (*channelSubscriptionResource)(nil)
	_ resource.ResourceWithConfigure   = (*channelSubscriptionResource)(nil)
	_ resource.ResourceWithImportState = (*channelSubscriptionResource)(nil)
)

func newChannelSubscriptionResource() resource.Resource { return &channelSubscriptionResource{} }

type channelSubscriptionResource struct {
	client *zulip.Client
}

type channelSubscriptionModel struct {
	ID        types.String `tfsdk:"id"`
	UserID    types.Int64  `tfsdk:"user_id"`
	Channel   types.String `tfsdk:"channel"`
	ChannelID types.Int64  `tfsdk:"channel_id"`
}

func subscriptionID(userID, channelID int64) string {
	return fmt.Sprintf("%d:%d", userID, channelID)
}

func (r *channelSubscriptionResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_channel_subscription"
}

func (r *channelSubscriptionResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Subscribes a user, such as a bot, to an existing channel (stream). " +
			"The channel must already exist: unlike Zulip's API, this never creates one. " +
			"Use zulip_channel for that.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description:   "<user_id>:<channel_id>, which is also the import ID.",
				Computed:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"user_id": schema.Int64Attribute{
				Description:   "The user to subscribe, such as zulip_bot's id.",
				Required:      true,
				PlanModifiers: []planmodifier.Int64{int64planmodifier.RequiresReplace()},
			},
			"channel": schema.StringAttribute{
				Description:   "The channel's name.",
				Required:      true,
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"channel_id": schema.Int64Attribute{
				Description:   "The channel's ID.",
				Computed:      true,
				PlanModifiers: []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *channelSubscriptionResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	r.client = clientFrom(req.ProviderData, &resp.Diagnostics)
}

func (r *channelSubscriptionResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan channelSubscriptionModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	name := plan.Channel.ValueString()
	channelID, err := r.client.GetChannelID(ctx, name)
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("channel"), "Looking up Zulip channel",
			fmt.Sprintf("channel %q: %s", name, err))
		return
	}
	if err := r.client.Subscribe(ctx, name, plan.UserID.ValueInt64()); err != nil {
		resp.Diagnostics.AddError("Subscribing to Zulip channel", err.Error())
		return
	}

	plan.ChannelID = types.Int64Value(channelID)
	plan.ID = types.StringValue(subscriptionID(plan.UserID.ValueInt64(), channelID))
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *channelSubscriptionResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state channelSubscriptionModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	subscribed, err := r.client.IsSubscribed(ctx, state.UserID.ValueInt64(), state.ChannelID.ValueInt64())
	if zulip.IsNotFound(err) || (err == nil && !subscribed) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Reading Zulip subscription", err.Error())
		return
	}

	if state.Channel.IsNull() {
		// After an import, which only has the IDs. Otherwise the name is
		// left as configured, so renaming the channel in Zulip doesn't
		// replace the subscription.
		ch, err := r.client.GetChannel(ctx, state.ChannelID.ValueInt64())
		if err != nil {
			resp.Diagnostics.AddError("Reading Zulip channel", err.Error())
			return
		}
		state.Channel = types.StringValue(ch.Name)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update is never called: every attribute forces a replacement.
func (r *channelSubscriptionResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.Append(req.Plan.Get(ctx, &channelSubscriptionModel{})...)
	resp.Diagnostics.AddError("Updating Zulip subscription", "subscriptions can't be updated in place; this is a bug in the provider")
}

func (r *channelSubscriptionResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state channelSubscriptionModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	// Unsubscribing goes by name, and the channel may have been renamed.
	ch, err := r.client.GetChannel(ctx, state.ChannelID.ValueInt64())
	if zulip.IsNotFound(err) {
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Reading Zulip channel", err.Error())
		return
	}
	if err := r.client.Unsubscribe(ctx, ch.Name, state.UserID.ValueInt64()); err != nil && !zulip.IsNotFound(err) {
		resp.Diagnostics.AddError("Unsubscribing from Zulip channel", err.Error())
	}
}

func (r *channelSubscriptionResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	userPart, channelPart, ok := strings.Cut(req.ID, ":")
	userID, uerr := strconv.ParseInt(userPart, 10, 64)
	channelID, cerr := strconv.ParseInt(channelPart, 10, 64)
	if !ok || uerr != nil || cerr != nil {
		resp.Diagnostics.AddError("Importing Zulip subscription",
			fmt.Sprintf("the import ID is <user_id>:<channel_id>, both numbers, not %q", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("user_id"), userID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("channel_id"), channelID)...)
}

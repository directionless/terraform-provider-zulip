resource "zulip_channel_subscription" "ops_alerts" {
  user_id = zulip_bot.ops.id
  channel = zulip_channel.alerts.name # or the name of an existing channel
}

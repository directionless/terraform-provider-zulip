resource "zulip_channel_subscription" "ops_alerts" {
  user_id = zulip_bot.ops.id
  channel = "alerts" # must already exist
}

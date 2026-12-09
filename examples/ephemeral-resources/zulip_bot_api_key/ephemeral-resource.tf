# Read at apply time and never stored. Pass it only to write-only arguments.
ephemeral "zulip_bot_api_key" "ops" {
  bot_id = zulip_bot.ops.id
}

resource "aws_ssm_parameter" "ops_zulip" {
  name             = "/agents/ops/ro/zulip-api-key"
  type             = "SecureString"
  value_wo         = ephemeral.zulip_bot_api_key.ops.api_key
  value_wo_version = 1 # bump to write the key again
}

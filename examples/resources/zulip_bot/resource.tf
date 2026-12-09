# The state holds the bot's id and email, never its API key.
resource "zulip_bot" "ops" {
  full_name  = "ops"
  short_name = "ops" # its email is ops-bot@<your domain>
}

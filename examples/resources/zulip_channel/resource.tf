# Public, and created with no subscribers. Destroying it archives it.
resource "zulip_channel" "alerts" {
  name        = "alerts"
  description = "What needs attention"
}

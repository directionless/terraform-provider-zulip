# Authenticate as an organization administrator. Each setting falls back to
# an environment variable: ZULIP_URL, ZULIP_EMAIL, ZULIP_API_KEY and
# ZULIP_CA_CERT_FILE.
provider "zulip" {
  url   = "https://chat.example.com"
  email = "terraform@example.com"
  # api_key from ZULIP_API_KEY
}

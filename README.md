# terraform-provider-zulip

> [!NOTE]
> This project, code and documentation alike, was generated with an LLM.
> It has been tested only as far as the status note below says.
> Caveat emptor: check it yourself before you rely on it.

An OpenTofu (and Terraform) provider for [Zulip](https://zulip.com): create
bots and channels, subscribe the bots, and hand their API keys to other systems
without the keys ever landing in state.

```hcl
resource "zulip_bot" "ops" {          # state holds id, email: no key
  full_name  = "ops"
  short_name = "ops"
}

resource "zulip_channel" "alerts" {
  name = "alerts"
}

resource "zulip_channel_subscription" "ops_alerts" {
  user_id = zulip_bot.ops.id
  channel = zulip_channel.alerts.name
}

ephemeral "zulip_bot_api_key" "ops" { # read at apply time, never stored
  bot_id = zulip_bot.ops.id
}

resource "aws_ssm_parameter" "ops_zulip" {
  name             = "/agents/ops/ro/zulip-api-key"
  type             = "SecureString"
  value_wo         = ephemeral.zulip_bot_api_key.ops.api_key
  value_wo_version = 1                # bump to rotate
}
```

Ephemeral resources and write-only arguments need OpenTofu 1.11+ (or
Terraform 1.11+).

## Status

Early: v0.x, and the schema may still change.

- **Tested:** the acceptance tests in `internal/provider` pass with OpenTofu
  1.13 against a throwaway Zulip 13.4 server (`make testacc`). They cover
  creating, renaming, importing and replacing bots, reading their API keys
  and logging in with them, and subscribing and unsubscribing, including
  changes made in Zulip behind OpenTofu's back. The same goes for creating,
  renaming, describing, importing and archiving channels. The tests pass as
  an administrator and as a regular member.
- **Not tested:** the Terraform CLI, Zulip servers older than 13.4 (the
  pre-12.0 path for reading API keys has never run), Zulip Cloud, and any
  real production use.

## What it manages

| | |
|---|---|
| `zulip_bot` | A bot owned by the provider's user. Rename it in place; a new `short_name` or `bot_type` makes a new bot. |
| `zulip_channel` | A public channel, with its name and description. Needs Zulip 11.0+. |
| `zulip_channel_subscription` | One user (usually a bot) subscribed to one existing channel. |
| `zulip_bot_api_key` (ephemeral) | A bot's current API key and email, read at apply time. |

The provider authenticates as a human user (Zulip doesn't let bots create
bots) who may create bots and channels. By default that's any member; it
doesn't have to be an administrator. Its credentials come from the `provider`
block or `ZULIP_URL`, `ZULIP_EMAIL`, `ZULIP_API_KEY` and
`ZULIP_CA_CERT_FILE` (for a server with a private CA). See `examples/`.

Zulip behaviors to know about:

- **Destroying a bot deactivates it.** Zulip never deletes users, so the
  bot's email stays taken, and creating a bot with the same `short_name`
  fails. Reactivate the old one in Zulip and `tofu import` it instead.
- **Who can read a bot's API key.** On Zulip 12.0+, the bot's owner (the
  provider's user, which created it) and organization administrators. On
  older servers only the owner can, so run with the same credentials every
  time.
- **Destroying a channel archives it.** Its messages are kept and its name
  stays taken. Creating a channel with a taken name fails rather than adopting
  the existing one: `tofu import` it instead.
- **Subscriptions never create channels.** Zulip's API creates a channel
  when you subscribe to a name that doesn't exist; this provider errors
  instead.

## Developing

```bash
make hooks     # once per clone
make test      # unit tests
make testacc   # acceptance tests against a real Zulip server
```

`make testacc` runs `scripts/zulip-test-server up`, which starts Zulip and
its PostgreSQL, RabbitMQ, Redis and memcached in containers with Docker or
Apple's `container` CLI, creates a realm and an admin, and writes the
provider's settings to `.testserver/env`. The tests then run with OpenTofu
(`TF_ACC_TERRAFORM_PATH`). The first start takes a few minutes; the server
stays up between runs until `make testserver-down`.

To try a local build with `tofu`, `make install` and point a `dev_overrides`
block in `~/.tofurc` at `$(go env GOPATH)/bin`:

```hcl
provider_installation {
  dev_overrides {
    "registry.opentofu.org/directionless/zulip" = "/path/to/go/bin"
  }
  direct {}
}
```

## Releasing

`make release-patch` (or `-minor`, `-major`) tags `main` and pushes the tag;
`.github/workflows/release.yml` then runs the checks, builds the registry
layout with `make dist`, pushes the same zips to GHCR as an OCI provider
artifact (`make oci`), and publishes the GitHub release that the OpenTofu
registry reads.

The workflow signs `SHA256SUMS` with a GPG key used only for this provider,
and fails without it: OpenTofu can't install an unsigned release from the
registry (v0.0.4 and earlier are unsigned, so they don't install from there).
The private key is the `GPG_PRIVATE_KEY` secret in the repository's `release`
environment, which only `v*` tags can use. The public key is registered with
the OpenTofu registry for this provider.

### Installing from GHCR

Each release is also at `ghcr.io/directionless/terraform-provider-zulip`,
tagged with its version without the `v`. To have `tofu` install it from
there, add an `oci_mirror` block to `~/.tofurc`:

```hcl
provider_installation {
  oci_mirror {
    repository_template = "ghcr.io/directionless/terraform-provider-zulip"
    include             = ["registry.opentofu.org/directionless/zulip"]
  }
  direct {
    exclude = ["registry.opentofu.org/directionless/zulip"]
  }
}
```

and use `source = "directionless/zulip"` as usual.

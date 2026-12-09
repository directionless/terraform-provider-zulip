package provider

import (
	"errors"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfversion"
)

func TestAccBotAPIKey(t *testing.T) {
	name := randName()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_10_0),
		},
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
resource "zulip_bot" "test" {
  short_name = %q
  full_name  = "Key Test"
}

ephemeral "zulip_bot_api_key" "test" {
  bot_id = zulip_bot.test.id
}

provider "echo" {
  data = ephemeral.zulip_bot_api_key.test
}

resource "echo" "key" {}
`, name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrPair("echo.key", "data.email", "zulip_bot.test", "email"),
					resource.TestMatchResourceAttr("echo.key", "data.api_key", regexp.MustCompile(`^\w{16,}$`)),
					testAccCheckKeyWorks(t),
				),
			},
		},
	})
}

// testAccCheckKeyWorks authenticates as the bot with the key the ephemeral
// resource returned.
func testAccCheckKeyWorks(t *testing.T) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		attrs := s.RootModule().Resources["echo.key"].Primary.Attributes
		bot := testClient(t).WithCredentials(attrs["data.email"], attrs["data.api_key"])
		me, err := bot.GetOwnUser(t.Context())
		if err != nil {
			return fmt.Errorf("authenticating as the bot: %w", err)
		}
		if !me.IsBot || me.Email != attrs["data.email"] {
			return errors.New("the key authenticated as the wrong user: " + me.Email)
		}
		return nil
	}
}

func TestAccBotAPIKeyNotOwned(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		TerraformVersionChecks: []tfversion.TerraformVersionCheck{
			tfversion.SkipBelow(tfversion.Version1_10_0),
		},
		Steps: []resource.TestStep{
			{
				Config: `
ephemeral "zulip_bot_api_key" "test" {
  bot_id = 999999
}

provider "echo" {
  data = ephemeral.zulip_bot_api_key.test
}

resource "echo" "key" {}
`,
				ExpectError: regexp.MustCompile(`(?i)no such bot`),
			},
		},
	})
}

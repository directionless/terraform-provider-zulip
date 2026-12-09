package provider

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"
)

func testAccBotConfig(shortName, fullName string) string {
	return fmt.Sprintf(`
resource "zulip_bot" "test" {
  short_name = %q
  full_name  = %q
}
`, shortName, fullName)
}

func TestAccBot(t *testing.T) {
	name := randName()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBotsDeactivated(t),
		Steps: []resource.TestStep{
			{
				Config: testAccBotConfig(name, "First Name"),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("zulip_bot.test", tfjsonpath.New("full_name"), knownvalue.StringExact("First Name")),
					statecheck.ExpectKnownValue("zulip_bot.test", tfjsonpath.New("bot_type"), knownvalue.StringExact("generic")),
					statecheck.ExpectKnownValue("zulip_bot.test", tfjsonpath.New("email"),
						knownvalue.StringRegexp(regexp.MustCompile("^"+name+"-bot@"))),
				},
			},
			{
				// Renaming updates in place.
				Config: testAccBotConfig(name, "Second Name"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("zulip_bot.test", plancheck.ResourceActionUpdate),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue("zulip_bot.test", tfjsonpath.New("full_name"), knownvalue.StringExact("Second Name")),
				},
			},
			{
				ResourceName:      "zulip_bot.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				// A new short_name is a new bot.
				Config: testAccBotConfig(name+"x", "Second Name"),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("zulip_bot.test", plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
			},
		},
	})
}

func TestAccBotDeactivatedOutside(t *testing.T) {
	name := randName()
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccBotConfig(name, "Gone Soon"),
				Check: func(s *terraform.State) error {
					// Deactivate it behind OpenTofu's back.
					id, err := strconv.ParseInt(s.RootModule().Resources["zulip_bot.test"].Primary.ID, 10, 64)
					if err != nil {
						return err
					}
					return testClient(t).DeactivateBot(t.Context(), id)
				},
				// The refresh sees it's gone and plans to create it.
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func TestAccBotBadType(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
resource "zulip_bot" "test" {
  short_name = "nope"
  full_name  = "Nope"
  bot_type   = "outgoing_webhook"
}
`,
				ExpectError: regexp.MustCompile(`must be one of: generic, incoming_webhook`),
			},
		},
	})
}

// testAccCheckBotsDeactivated checks every zulip_bot in the destroyed state
// was deactivated.
func testAccCheckBotsDeactivated(t *testing.T) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		var errs []error
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "zulip_bot" {
				continue
			}
			id, err := strconv.ParseInt(rs.Primary.ID, 10, 64)
			if err != nil {
				return err
			}
			user, err := testClient(t).GetUser(t.Context(), id)
			if err != nil {
				return err
			}
			if user.IsActive {
				errs = append(errs, fmt.Errorf("bot %d (%s) is still active", id, user.Email))
			}
		}
		return errors.Join(errs...)
	}
}

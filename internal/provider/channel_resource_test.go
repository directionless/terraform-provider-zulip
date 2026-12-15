package provider

import (
	"fmt"
	"regexp"
	"strconv"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func testAccChannelConfig(name, description string) string {
	return fmt.Sprintf(`
resource "zulip_channel" "test" {
  name        = %q
  description = %q
}
`, name, description)
}

func TestAccChannel(t *testing.T) {
	name := randName()
	updatesInPlace := resource.ConfigPlanChecks{
		PreApply: []plancheck.PlanCheck{
			plancheck.ExpectResourceAction("zulip_channel.test", plancheck.ResourceActionUpdate),
		},
	}
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckChannelsArchived(t),
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf("resource \"zulip_channel\" \"test\" {\n  name = %q\n}\n", name),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("zulip_channel.test", "name", name),
					resource.TestCheckResourceAttr("zulip_channel.test", "description", ""),
				),
			},
			{
				Config:           testAccChannelConfig(name, "What we *did* today"),
				ConfigPlanChecks: updatesInPlace,
				Check:            resource.TestCheckResourceAttr("zulip_channel.test", "description", "What we *did* today"),
			},
			{
				Config:           testAccChannelConfig(name+" two", "What we *did* today"),
				ConfigPlanChecks: updatesInPlace,
				Check:            resource.TestCheckResourceAttr("zulip_channel.test", "name", name+" two"),
			},
			{
				ResourceName:      "zulip_channel.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
		},
	})
}

// A bot subscribed to a channel made in the same config.
func TestAccChannelWithSubscription(t *testing.T) {
	config := testAccChannelConfig(randName(), "") + testAccBotConfig(randName(), "Subscriber") + `
resource "zulip_channel_subscription" "test" {
  user_id = zulip_bot.test.id
  channel = zulip_channel.test.name
}
`
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckChannelsArchived(t),
		Steps: []resource.TestStep{
			{Config: config, Check: testAccCheckSubscribed(t, true)},
		},
	})
}

func TestAccChannelArchivedOutside(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: testAccChannelConfig(randName(), ""),
				Check: func(s *terraform.State) error {
					id, err := strconv.ParseInt(s.RootModule().Resources["zulip_channel.test"].Primary.ID, 10, 64)
					if err != nil {
						return err
					}
					return testClient(t).ArchiveChannel(t.Context(), id)
				},
				// The refresh sees it's gone and plans to create it.
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

// A name that's taken is an error: the resource doesn't adopt the channel.
func TestAccChannelNameTaken(t *testing.T) {
	name := randName()
	resource.Test(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t)
			if _, err := testClient(t).CreateChannel(t.Context(), name, ""); err != nil {
				t.Fatal(err)
			}
		},
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      testAccChannelConfig(name, ""),
				ExpectError: regexp.MustCompile(`Creating Zulip channel`),
			},
		},
	})
}

func TestAccChannelBadDescription(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      testAccChannelConfig(randName(), "two\nlines"),
				ExpectError: regexp.MustCompile(`must be a single line`),
			},
		},
	})
}

// testAccCheckChannelsArchived checks every zulip_channel in the destroyed
// state was archived.
func testAccCheckChannelsArchived(t *testing.T) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		for _, rs := range s.RootModule().Resources {
			if rs.Type != "zulip_channel" {
				continue
			}
			id, err := strconv.ParseInt(rs.Primary.ID, 10, 64)
			if err != nil {
				return err
			}
			ch, err := testClient(t).GetChannel(t.Context(), id)
			if err != nil {
				return err
			}
			if !ch.IsArchived {
				return fmt.Errorf("channel %d (%s) isn't archived", id, ch.Name)
			}
		}
		return nil
	}
}

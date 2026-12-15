package provider

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// testAccMakeChannel creates a channel for a test, owned by the provider's user.
func testAccMakeChannel(t *testing.T) string {
	t.Helper()
	name := randName()
	if _, err := testClient(t).CreateChannel(t.Context(), name, ""); err != nil {
		t.Fatalf("creating channel %s: %v", name, err)
	}
	return name
}

func testAccSubscriptionConfig(bot, channel string) string {
	return fmt.Sprintf(`
resource "zulip_bot" "test" {
  short_name = %q
  full_name  = "Subscriber"
}

resource "zulip_channel_subscription" "test" {
  user_id = zulip_bot.test.id
  channel = %q
}
`, bot, channel)
}

func TestAccChannelSubscription(t *testing.T) {
	// resource.Test skips without TF_ACC, but the channel is made first.
	if os.Getenv(resource.EnvTfAcc) == "" {
		t.Skip("acceptance test: set TF_ACC=1, or run `make testacc`")
	}
	testAccPreCheck(t)
	channel := testAccMakeChannel(t)
	bot := randName()
	var botID int64 // saved by the first step

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		CheckDestroy:             testAccCheckBotsDeactivated(t),
		Steps: []resource.TestStep{
			{
				Config: testAccSubscriptionConfig(bot, channel),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("zulip_channel_subscription.test", "channel", channel),
					resource.TestCheckResourceAttrSet("zulip_channel_subscription.test", "channel_id"),
					testAccCheckSubscribed(t, true),
					func(s *terraform.State) error {
						var err error
						botID, err = strconv.ParseInt(s.RootModule().Resources["zulip_bot.test"].Primary.ID, 10, 64)
						return err
					},
				),
			},
			{
				ResourceName:      "zulip_channel_subscription.test",
				ImportState:       true,
				ImportStateVerify: true,
			},
			{
				// Unsubscribed behind OpenTofu's back: the refresh notices.
				PreConfig: func() {
					if err := testClient(t).Unsubscribe(t.Context(), channel, botID); err != nil {
						t.Fatal(err)
					}
				},
				Config:             testAccSubscriptionConfig(bot, channel),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				// And applying subscribes it again.
				Config: testAccSubscriptionConfig(bot, channel),
				Check:  testAccCheckSubscribed(t, true),
			},
			{
				// Removing the subscription, but not the bot, unsubscribes
				// it. (After a full destroy the bot is deactivated, and
				// Zulip won't answer questions about its subscriptions.)
				Config: testAccBotConfig(bot, "Subscriber"),
				Check: func(*terraform.State) error {
					channelID, err := testClient(t).GetChannelID(t.Context(), channel)
					if err != nil {
						return err
					}
					subscribed, err := testClient(t).IsSubscribed(t.Context(), botID, channelID)
					if err != nil {
						return err
					}
					if subscribed {
						return fmt.Errorf("bot %d is still subscribed to %s", botID, channel)
					}
					return nil
				},
			},
		},
	})
}

func TestAccChannelSubscriptionMissingChannel(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { testAccPreCheck(t) },
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:      testAccSubscriptionConfig(randName(), "no-such-channel-"+randName()),
				ExpectError: regexp.MustCompile(`Looking up Zulip channel`),
			},
		},
	})
}

func testAccCheckSubscribed(t *testing.T, want bool) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs := s.RootModule().Resources["zulip_channel_subscription.test"]
		userID, _ := strconv.ParseInt(rs.Primary.Attributes["user_id"], 10, 64)
		channelID, _ := strconv.ParseInt(rs.Primary.Attributes["channel_id"], 10, 64)
		got, err := testClient(t).IsSubscribed(t.Context(), userID, channelID)
		if err != nil {
			return err
		}
		if got != want {
			return fmt.Errorf("user %d subscribed to channel %d: got %v, want %v", userID, channelID, got, want)
		}
		return nil
	}
}

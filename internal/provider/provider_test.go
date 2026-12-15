package provider

import (
	"os"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/echoprovider"
	"github.com/hashicorp/terraform-plugin-testing/helper/acctest"

	"github.com/directionless/terraform-provider-zulip/internal/zulip"
)

// The acceptance tests (TF_ACC=1) need a Zulip server: `make testacc` starts
// one with scripts/zulip-test-server and runs them against it with OpenTofu.

var testAccProtoV6ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"zulip": providerserver.NewProtocol6WithError(New("test")()),
	// Echoes a value into state, so tests can check ephemeral values.
	"echo": echoprovider.NewProviderServer(),
}

func testAccPreCheck(t *testing.T) {
	t.Helper()
	for _, env := range []string{"ZULIP_URL", "ZULIP_EMAIL", "ZULIP_API_KEY"} {
		if os.Getenv(env) == "" {
			t.Fatalf("%s must be set for acceptance tests; `make testacc` sets it", env)
		}
	}
}

// testClient is a client as the provider's user, for checks.
func testClient(t *testing.T) *zulip.Client {
	t.Helper()
	c, err := zulip.NewClient(zulip.Config{
		URL:        os.Getenv("ZULIP_URL"),
		Email:      os.Getenv("ZULIP_EMAIL"),
		APIKey:     os.Getenv("ZULIP_API_KEY"),
		CACertFile: os.Getenv("ZULIP_CA_CERT_FILE"),
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// randName is a short, unique, lowercase name for bots and channels.
func randName() string {
	return "tf" + strings.ToLower(acctest.RandString(8))
}

func TestProviderSchemaValid(t *testing.T) {
	p := New("test")()
	server := providerserver.NewProtocol6(p)()
	schemaResp, err := server.GetProviderSchema(t.Context(), &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range schemaResp.Diagnostics {
		t.Errorf("%s: %s", d.Summary, d.Detail)
	}
	for _, name := range []string{"zulip_bot", "zulip_channel", "zulip_channel_subscription"} {
		if _, ok := schemaResp.ResourceSchemas[name]; !ok {
			t.Errorf("missing resource %s", name)
		}
	}
	if _, ok := schemaResp.EphemeralResourceSchemas["zulip_bot_api_key"]; !ok {
		t.Error("missing ephemeral resource zulip_bot_api_key")
	}
}

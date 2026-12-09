// Command terraform-provider-zulip is an OpenTofu/Terraform provider for
// managing Zulip bots and their channel subscriptions.
package main

import (
	"context"
	"flag"
	"log"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"

	"github.com/directionless/terraform-provider-zulip/internal/provider"
)

// version is set by the build: -ldflags "-X main.version=...".
var version = "dev"

func main() {
	var debug bool
	flag.BoolVar(&debug, "debug", false, "run with support for debuggers like delve")
	flag.Parse()

	err := providerserver.Serve(context.Background(), provider.New(version), providerserver.ServeOpts{
		Address: "registry.opentofu.org/directionless/zulip",
		Debug:   debug,
	})
	if err != nil {
		log.Fatal(err)
	}
}

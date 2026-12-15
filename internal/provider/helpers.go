package provider

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"

	"github.com/directionless/terraform-provider-zulip/internal/zulip"
)

// clientFrom gets the client Configure stored. ProviderData is nil before
// the provider is configured (during validation, for example), and the
// framework calls Configure again once it is.
func clientFrom(data any, diags *diag.Diagnostics) *zulip.Client {
	if data == nil {
		return nil
	}
	c, ok := data.(*zulip.Client)
	if !ok {
		diags.AddError("Unexpected provider data",
			fmt.Sprintf("expected *zulip.Client, got %T; this is a bug in the provider", data))
		return nil
	}
	return c
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// singleLine checks a string attribute is one Zulip stores unchanged: it trims
// channel names and turns newlines in descriptions into spaces, which would
// otherwise show up as a change on every plan.
type singleLine struct{}

func (v singleLine) Description(_ context.Context) string {
	return "must be a single line, without spaces at either end"
}

func (v singleLine) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }

func (v singleLine) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	s := req.ConfigValue.ValueString()
	if strings.TrimSpace(s) != s || strings.ContainsAny(s, "\r\n") {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid value", fmt.Sprintf("%q %s", s, v.Description(ctx)))
	}
}

// oneOf checks a string attribute is one of values.
func oneOf(values ...string) validator.String { return oneOfValidator(values) }

type oneOfValidator []string

func (v oneOfValidator) Description(_ context.Context) string {
	return "must be one of: " + strings.Join(v, ", ")
}

func (v oneOfValidator) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }

func (v oneOfValidator) ValidateString(ctx context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if !slices.Contains(v, req.ConfigValue.ValueString()) {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid value",
			fmt.Sprintf("%q %s", req.ConfigValue.ValueString(), v.Description(ctx)))
	}
}

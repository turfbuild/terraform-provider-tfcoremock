// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package resource

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/hashicorp/terraform-provider-tfcoremock/internal/schema/simple"
)

// managedFixture is a simple resource's state holding only the given id, and
// a null identity under the resource's identity schema: what Read and
// ImportState are handed for an object with nothing else set.
func managedFixture(t *testing.T, r Resource, id string) (tfsdk.State, tfsdk.ResourceIdentity) {
	t.Helper()
	ctx := context.Background()
	var sch resource.SchemaResponse
	r.Schema(ctx, resource.SchemaRequest{}, &sch)
	if sch.Diagnostics.HasError() {
		t.Fatal(sch.Diagnostics)
	}
	var ident resource.IdentitySchemaResponse
	r.IdentitySchema(ctx, resource.IdentitySchemaRequest{}, &ident)

	typ := sch.Schema.Type().TerraformType(ctx).(tftypes.Object)
	raw := tftypes.NewValue(typ, nil)
	if id != "" {
		attrs := map[string]tftypes.Value{}
		for name, at := range typ.AttributeTypes {
			attrs[name] = tftypes.NewValue(at, nil)
		}
		attrs["id"] = tftypes.NewValue(tftypes.String, id)
		raw = tftypes.NewValue(typ, attrs)
	}
	return tfsdk.State{Schema: sch.Schema, Raw: raw},
		tfsdk.ResourceIdentity{Schema: ident.IdentitySchema, Raw: tftypes.NewValue(ident.IdentitySchema.Type().TerraformType(ctx), nil)}
}

// TestResourceReadDefers proves defer_on_refresh reaches Read: the answer is a
// PROVIDER_CONFIG_UNKNOWN deferral with no state beside it when the client
// allows deferrals, and "Invalid resource deferral" when it does not. An id
// the list does not name is not asked about here: its read needs a store.
func TestResourceReadDefers(t *testing.T) {
	ctx := context.Background()
	r := Resource{Name: "tfcoremock_simple_resource", InternalSchema: simple.Schema, DeferOnRefresh: []string{"later"}}
	state, identity := managedFixture(t, r, "later")

	for _, allowed := range []bool{true, false} {
		req := resource.ReadRequest{State: state, Identity: &identity}
		req.ClientCapabilities.DeferralAllowed = allowed
		respIdentity := identity
		resp := resource.ReadResponse{State: state, Identity: &respIdentity}
		r.Read(ctx, req, &resp)

		if !allowed {
			if !resp.Diagnostics.HasError() || resp.Diagnostics.Errors()[0].Summary() != "Invalid resource deferral" {
				t.Errorf("deferral not allowed: diagnostics %v; want Invalid resource deferral", resp.Diagnostics)
			}
			if resp.Deferred != nil {
				t.Errorf("deferral not allowed: deferred %v; want none", resp.Deferred)
			}
			continue
		}
		if resp.Diagnostics.HasError() {
			t.Fatalf("deferral allowed: %v", resp.Diagnostics)
		}
		if resp.Deferred == nil || resp.Deferred.Reason != resource.DeferredReasonProviderConfigUnknown {
			t.Errorf("deferral allowed: deferred %v; want PROVIDER_CONFIG_UNKNOWN", resp.Deferred)
		}
		if !resp.State.Raw.IsNull() {
			t.Errorf("deferral allowed: state %v; want none beside the deferral", resp.State.Raw)
		}
		if resp.Identity.Raw.IsFullyNull() {
			t.Errorf("deferral allowed: the identity is null; the framework refuses a read that answers none")
		}
	}
}

// TestResourceImportDefers proves defer_on_import reaches ImportState: the
// answer is a PROVIDER_CONFIG_UNKNOWN deferral beside the stub state the
// passthrough wrote when the client allows deferrals, and "Invalid resource
// deferral" when it does not. An id the list does not name imports as before.
func TestResourceImportDefers(t *testing.T) {
	ctx := context.Background()
	r := Resource{Name: "tfcoremock_simple_resource", InternalSchema: simple.Schema, DeferOnImport: []string{"later"}}
	empty, identity := managedFixture(t, r, "")

	importing := func(id string, allowed bool) resource.ImportStateResponse {
		req := resource.ImportStateRequest{ID: id}
		req.ClientCapabilities.DeferralAllowed = allowed
		respIdentity := identity
		resp := resource.ImportStateResponse{State: empty, Identity: &respIdentity}
		r.ImportState(ctx, req, &resp)
		return resp
	}

	refused := importing("later", false)
	if !refused.Diagnostics.HasError() || refused.Diagnostics.Errors()[0].Summary() != "Invalid resource deferral" {
		t.Errorf("deferral not allowed: diagnostics %v; want Invalid resource deferral", refused.Diagnostics)
	}
	if refused.Deferred != nil {
		t.Errorf("deferral not allowed: deferred %v; want none", refused.Deferred)
	}

	deferred := importing("later", true)
	if deferred.Diagnostics.HasError() {
		t.Fatalf("deferral allowed: %v", deferred.Diagnostics)
	}
	if deferred.Deferred == nil || deferred.Deferred.Reason != resource.DeferredReasonProviderConfigUnknown {
		t.Errorf("deferral allowed: deferred %v; want PROVIDER_CONFIG_UNKNOWN", deferred.Deferred)
	}
	if deferred.State.Raw.IsNull() || !deferred.State.Raw.IsFullyKnown() {
		t.Errorf("deferral allowed: state %v; want the import's stub state", deferred.State.Raw)
	}

	plain := importing("now", true)
	if plain.Diagnostics.HasError() {
		t.Fatalf("an id the list does not name: %v", plain.Diagnostics)
	}
	if plain.Deferred != nil {
		t.Errorf("an id the list does not name: deferred %v; want none", plain.Deferred)
	}
}

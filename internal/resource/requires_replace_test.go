// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package resource

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"

	"github.com/hashicorp/terraform-provider-tfcoremock/internal/schema"
)

// requires_replace_unfiltered names id and every replace attribute, in name
// order, and nothing write-only: core keeps a write-only path whatever the
// values say, so naming one on every plan would replace on every plan.
func TestResource_unfilteredReplacePaths(t *testing.T) {
	r := Resource{InternalSchema: schema.Schema{Attributes: map[string]schema.Attribute{
		"zone":      {Type: schema.String, Optional: true, Replace: true},
		"name":      {Type: schema.String, Required: true},
		"image":     {Type: schema.String, Optional: true, Replace: true},
		"secret_wo": {Type: schema.String, Optional: true, Replace: true, WriteOnly: true},
	}}}

	got := r.unfilteredReplacePaths()
	want := []path.Path{path.Root("id"), path.Root("image"), path.Root("zone")}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if !got[i].Equal(want[i]) {
			t.Errorf("path %d: got %s, want %s", i, got[i], want[i])
		}
	}
}

// A schema with nothing marked replace still names id, which every resource
// here replaces on (the stock modifier ToTerraformResourceSchema attaches).
func TestResource_unfilteredReplacePaths_idOnly(t *testing.T) {
	r := Resource{InternalSchema: schema.Schema{Attributes: map[string]schema.Attribute{
		"name": {Type: schema.String, Required: true},
	}}}

	got := r.unfilteredReplacePaths()
	if len(got) != 1 || !got[0].Equal(path.Root("id")) {
		t.Fatalf("got %v, want [id]", got)
	}
}

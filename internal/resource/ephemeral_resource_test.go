// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package resource

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/ephemeral"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// fakePrivate stands in for the framework's private-state type, which lives in
// an internal package and so cannot be constructed from here.
type fakePrivate struct {
	values map[string][]byte
	diags  diag.Diagnostics
}

func (f fakePrivate) GetKey(_ context.Context, key string) ([]byte, diag.Diagnostics) {
	return f.values[key], f.diags
}

func TestEphemeralRecordAccumulatesInOrder(t *testing.T) {
	dir := t.TempDir()
	res := EphemeralResource{Name: "tfcoremock_ephemeral_secret", AuditDirectory: dir}

	// Two opens of the same id, as a client that opens once per walk produces.
	for _, event := range []string{"open", "renew", "close", "open", "close"} {
		if err := res.record("token", event); err != nil {
			t.Fatalf("record(%q): %v", event, err)
		}
	}

	raw, err := os.ReadFile(filepath.Join(dir, "token.json"))
	if err != nil {
		t.Fatalf("reading the record: %v", err)
	}
	var audit EphemeralAudit
	if err := json.Unmarshal(raw, &audit); err != nil {
		t.Fatalf("unmarshalling the record: %v", err)
	}

	if audit.Id != "token" {
		t.Errorf("id = %q, want %q", audit.Id, "token")
	}
	want := []string{"open", "renew", "close", "open", "close"}
	if len(audit.Events) != len(want) {
		t.Fatalf("got %d events, want %d: %+v", len(audit.Events), len(want), audit.Events)
	}
	for i, event := range want {
		if audit.Events[i].Event != event {
			t.Errorf("event %d = %q, want %q", i, audit.Events[i].Event, event)
		}
		if audit.Events[i].Sequence != i+1 {
			t.Errorf("event %d has sequence %d, want %d", i, audit.Events[i].Sequence, i+1)
		}
	}
}

// The two produced attributes differ in one bit, and it is the bit a client is
// held to: sensitive_value is sensitive by schema and value is not, so a
// configuration that reads one or the other shows whether the client marked
// what it opened.
func TestEphemeralSchemaMarksOnlySensitiveValueSensitive(t *testing.T) {
	var resp ephemeral.SchemaResponse
	EphemeralResource{Name: "tfcoremock_ephemeral_secret"}.Schema(context.Background(), ephemeral.SchemaRequest{}, &resp)

	for name, wantSensitive := range map[string]bool{"value": false, "sensitive_value": true} {
		attr, ok := resp.Schema.Attributes[name]
		if !ok {
			t.Fatalf("the schema has no %q attribute", name)
		}
		if !attr.IsComputed() {
			t.Errorf("%s is not computed; the provider produces it", name)
		}
		if attr.IsSensitive() != wantSensitive {
			t.Errorf("%s sensitive = %v, want %v", name, attr.IsSensitive(), wantSensitive)
		}
	}
}

// TestEphemeralOpenDefers proves defer_on_open reaches Open: the answer is a
// PROVIDER_CONFIG_UNKNOWN deferral with nothing opened, so nothing recorded,
// when the client allows deferrals, and "Invalid ephemeral resource deferral"
// when it does not.
func TestEphemeralOpenDefers(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	res := EphemeralResource{Name: "tfcoremock_ephemeral_secret", AuditDirectory: dir, DeferOnOpen: []string{"later"}}
	var sch ephemeral.SchemaResponse
	res.Schema(ctx, ephemeral.SchemaRequest{}, &sch)
	typ := sch.Schema.Type().TerraformType(ctx).(tftypes.Object)
	attrs := map[string]tftypes.Value{}
	for name, at := range typ.AttributeTypes {
		attrs[name] = tftypes.NewValue(at, nil)
	}
	attrs["id"] = tftypes.NewValue(tftypes.String, "later")
	config := tfsdk.Config{Schema: sch.Schema, Raw: tftypes.NewValue(typ, attrs)}

	for _, allowed := range []bool{true, false} {
		req := ephemeral.OpenRequest{Config: config}
		req.ClientCapabilities.DeferralAllowed = allowed
		var resp ephemeral.OpenResponse
		res.Open(ctx, req, &resp)

		if !allowed {
			if !resp.Diagnostics.HasError() || resp.Diagnostics.Errors()[0].Summary() != "Invalid ephemeral resource deferral" {
				t.Errorf("deferral not allowed: diagnostics %v; want Invalid ephemeral resource deferral", resp.Diagnostics)
			}
			if resp.Deferred != nil {
				t.Errorf("deferral not allowed: deferred %v; want none", resp.Deferred)
			}
			continue
		}
		if resp.Diagnostics.HasError() {
			t.Fatalf("deferral allowed: %v", resp.Diagnostics)
		}
		if resp.Deferred == nil || resp.Deferred.Reason != ephemeral.DeferredReasonProviderConfigUnknown {
			t.Errorf("deferral allowed: deferred %v; want PROVIDER_CONFIG_UNKNOWN", resp.Deferred)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "later.json")); !os.IsNotExist(err) {
		t.Errorf("a deferred open left a lifecycle record (stat: %v); nothing was opened", err)
	}
}

func TestEphemeralRecordIsDisabledWithoutADirectory(t *testing.T) {
	// use_only_state leaves no resource directory. Recording has to become a
	// no-op rather than an error, or every open under that mode would fail.
	res := EphemeralResource{Name: "tfcoremock_ephemeral_secret"}
	if err := res.record("token", "open"); err != nil {
		t.Fatalf("record with no audit directory: %v", err)
	}
}

func TestEphemeralIdentifyRejectsAPrivateStateThatDidNotComeBack(t *testing.T) {
	res := EphemeralResource{Name: "tfcoremock_ephemeral_secret"}
	good, err := json.Marshal(ephemeralPrivate{Id: "token"})
	if err != nil {
		t.Fatalf("marshalling: %v", err)
	}

	tests := map[string]struct {
		private ephemeralPrivateReader
		wantID  string
		wantOK  bool
	}{
		"round-tripped": {
			private: fakePrivate{values: map[string][]byte{ephemeralPrivateKey: good}},
			wantID:  "token",
			wantOK:  true,
		},
		// The defect this exists to catch: a client that drops the blob
		// entirely still gets a well-formed renew and close on the wire, so
		// without the assertion it is indistinguishable from a correct one.
		"nothing sent back": {
			private: nil,
		},
		"sent back without the entry": {
			private: fakePrivate{values: map[string][]byte{}},
		},
		"entry is not what was stored": {
			private: fakePrivate{values: map[string][]byte{ephemeralPrivateKey: []byte("{")}},
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			var diags diag.Diagnostics
			id, ok := res.identify(context.Background(), test.private, &diags)
			if ok != test.wantOK {
				t.Fatalf("ok = %v, want %v (diags: %v)", ok, test.wantOK, diags)
			}
			if id != test.wantID {
				t.Errorf("id = %q, want %q", id, test.wantID)
			}
			if !test.wantOK && !diags.HasError() {
				t.Error("no error diagnostic was raised")
			}
		})
	}
}

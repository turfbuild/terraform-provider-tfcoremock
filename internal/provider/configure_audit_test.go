// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Each configure that receives an identity_token leaves one record of its
// own, naming the process, so a reader can count configures and tell which
// process each one reached.
func TestRecordConfigure(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "configure")
	for _, token := range []string{"first", "second"} {
		if err := recordConfigure(dir, token); err != nil {
			t.Fatal(err)
		}
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("%d records; want one per configure", len(entries))
	}
	// The names sort by the clock they carry, so the directory reads in the
	// order the configures happened.
	var tokens []string
	for _, entry := range entries {
		b, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		var rec configureRecord
		if err := json.Unmarshal(b, &rec); err != nil {
			t.Fatal(err)
		}
		if rec.Pid != os.Getpid() {
			t.Errorf("record %s names process %d; want this one (%d)", entry.Name(), rec.Pid, os.Getpid())
		}
		tokens = append(tokens, rec.IdentityToken)
	}
	if tokens[0] != "first" || tokens[1] != "second" {
		t.Errorf("records read %v; want the configures in order", tokens)
	}

	info, err := os.Stat(filepath.Join(dir, entries[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("a record is mode %v; it holds a credential, so want 0600", info.Mode().Perm())
	}
}

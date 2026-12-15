/*
Copyright 2026 Red Hat Inc.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package namespaces

import (
	"slices"
	"testing"
)

func TestValidName(t *testing.T) {
	tests := []struct {
		name  string
		valid bool
	}{
		{"openstack", true},
		{"openshift-machine-api", true},
		{"a", true},
		{"a-b-9", true},
		{"", false},
		{"Openstack", false},
		{"-openstack", false},
		{"openstack-", false},
		{"open_stack", false},
		{"openstack.io", false},
		{"open stack", false},
		{repeat("x", 64), false},
	}
	for _, tt := range tests {
		if got := ValidName(tt.name); got != tt.valid {
			t.Errorf("ValidName(%q) = %v, want %v", tt.name, got, tt.valid)
		}
	}
}

func repeat(s string, n int) string {
	out := make([]byte, 0, len(s)*n)
	for range n {
		out = append(out, s...)
	}
	return string(out)
}

func TestParseList(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		names   []string
		dropped []string
	}{
		{name: "empty", raw: "", names: nil, dropped: nil},
		{name: "whitespace only", raw: "  ", names: nil, dropped: nil},
		{
			name:  "single",
			raw:   "openstack",
			names: []string{"openstack"},
		},
		{
			name:  "multiple with whitespace and empties",
			raw:   " b ,a, ,c ",
			names: []string{"a", "b", "c"},
		},
		{
			name:  "duplicates deduplicated",
			raw:   "b,a,b",
			names: []string{"a", "b"},
		},
		{
			name:    "invalid entries dropped",
			raw:     "openstack,NotValid,-nope,openstack.io",
			names:   []string{"openstack"},
			dropped: []string{"NotValid", "-nope", "openstack.io"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			names, dropped := parseList(tt.raw)
			if !slices.Equal(names, tt.names) {
				t.Errorf("parseList(%q) names = %v, want %v", tt.raw, names, tt.names)
			}
			if !slices.Equal(dropped, tt.dropped) {
				t.Errorf("parseList(%q) dropped = %v, want %v", tt.raw, dropped, tt.dropped)
			}
		})
	}
}

func TestAllowedNamespacesDefault(t *testing.T) {
	t.Setenv(AllowedEnvVar, "")
	list := AllowedNamespaces()
	if !list.Fallback {
		t.Error("expected fallback to be applied for an unset env var")
	}
	if !list.Contains(AllowedDefault) || len(list.Names) != 1 {
		t.Errorf("expected only the default %q, got %v", AllowedDefault, list.Names)
	}
}

func TestAllowedNamespacesInvalidOnlyFallsBack(t *testing.T) {
	t.Setenv(AllowedEnvVar, "Not Valid,-nope")
	list := AllowedNamespaces()
	if !list.Fallback {
		t.Error("expected fallback when the env var holds no valid entry")
	}
	if !list.Contains(AllowedDefault) {
		t.Errorf("expected the default %q, got %v", AllowedDefault, list.Names)
	}
	if len(list.Dropped) != 2 {
		t.Errorf("expected 2 dropped entries, got %v", list.Dropped)
	}
}

func TestAllowedNamespacesParsed(t *testing.T) {
	t.Setenv(AllowedEnvVar, " ns-b ,ns-a,ns-b ")
	list := AllowedNamespaces()
	if list.Fallback {
		t.Error("did not expect fallback")
	}
	if !slices.Equal(list.Names, []string{"ns-a", "ns-b"}) {
		t.Errorf("got names %v", list.Names)
	}
	if list.Contains("ns-c") {
		t.Error("ns-c must not be in the list")
	}
}

func TestBmhNamespacesDefault(t *testing.T) {
	t.Setenv(BmhEnvVar, "")
	list := BmhNamespaces()
	if !list.Fallback {
		t.Error("expected fallback to be applied for an unset env var")
	}
	if !list.Contains(BmhDefault) || len(list.Names) != 1 {
		t.Errorf("expected only the default %q, got %v", BmhDefault, list.Names)
	}
}

func TestBmhNamespacesParsed(t *testing.T) {
	t.Setenv(BmhEnvVar, "openshift-machine-api,custom-bmh-ns")
	list := BmhNamespaces()
	if !list.Contains("openshift-machine-api") || !list.Contains("custom-bmh-ns") {
		t.Errorf("got names %v", list.Names)
	}
}

func TestBmhAllowed(t *testing.T) {
	t.Setenv(AllowedEnvVar, "openstack,allowed-cr-ns")
	t.Setenv(BmhEnvVar, "custom-bmh-ns")
	if !BmhAllowed("custom-bmh-ns") {
		t.Error("a namespace in OPENSTACK_BMH_NAMESPACES should be allowed")
	}
	if !BmhAllowed("allowed-cr-ns") {
		t.Error("a namespace in OPENSTACK_ALLOWED_NAMESPACES should be allowed")
	}
	if BmhAllowed("openshift-machine-api") {
		t.Error("a namespace in neither list should not be allowed")
	}
	if BmhAllowed("") {
		t.Error("the empty namespace should not be allowed")
	}
}

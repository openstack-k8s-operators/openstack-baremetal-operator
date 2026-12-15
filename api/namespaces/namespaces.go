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

// Package namespaces parses the admin-controlled namespace allowlists that
// bound the blast radius of this operator (CVE-2026-133354 / RHSB-2026-022:
// OLMv0 aggregates the operator CRDs into the built-in namespace edit role,
// so a tenant with namespace-scoped edit can create custom resources the
// operator then acts on with elevated privileges).
//
// Two lists exist:
//
//   - OPENSTACK_ALLOWED_NAMESPACES restricts the namespaces whose custom
//     resources the manager caches and reconciles. The variable name is
//     deliberately shared across the openstack-k8s-operators family:
//     openstack-operator can set it uniformly on every service operator
//     deployment (and later carry it as a field on the OpenStack CR). The
//     value space is a plain comma-separated namespace list: there is no
//     sentinel that restores watching every namespace, because watching
//     every namespace is the configuration the CVE describes.
//
//   - OPENSTACK_BMH_NAMESPACES restricts the namespaces metal3
//     BareMetalHosts may be selected from via spec.bmhNamespace. This
//     operator, unlike the rest of the family, legitimately reaches into a
//     namespace that hosts the bare-metal fleet (by default
//     openshift-machine-api) which is not a namespace custom resources are
//     reconciled in, so it needs its own boundary. A namespace listed in
//     OPENSTACK_ALLOWED_NAMESPACES is also a valid BMH namespace: deployments
//     like install_yamls keep BMHs in the control-plane namespace alongside
//     the custom resources, and requiring the admin to list such a namespace
//     twice would break them. Both the validating webhook and the controller
//     reject spec.bmhNamespace values outside the union of the two lists.
//
// Unset or invalid values fall back to the documented defaults so a
// malformed value can only narrow the scope. The effective list, the
// fallback and any discarded entries are logged at startup by cmd/main.go.
package namespaces

import (
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
)

const (
	// AllowedEnvVar restricts the namespaces whose custom resources this
	// operator watches and reconciles. Shared across the
	// openstack-k8s-operators family. // #nosec G101
	AllowedEnvVar = "OPENSTACK_ALLOWED_NAMESPACES"
	// AllowedDefault is used when AllowedEnvVar is unset or holds no valid
	// namespace name. It matches the control-plane namespace enforced by the
	// official CVE-2026-133354 mitigation policies. Deployments using a
	// different (e.g. versioned) control-plane namespace must set the env
	// var.
	AllowedDefault = "openstack"
	// BmhEnvVar restricts the namespaces metal3 BareMetalHosts may be
	// selected from via spec.bmhNamespace. // #nosec G101
	BmhEnvVar = "OPENSTACK_BMH_NAMESPACES"
	// BmhDefault matches the spec.bmhNamespace CRD default
	// (openshift-machine-api), the namespace Metal3 on OpenShift uses.
	BmhDefault = "openshift-machine-api"

	// namespaceNameMaxLength is the maximum length of a Kubernetes
	// namespace name.
	namespaceNameMaxLength = 63
)

// namespaceNamePattern is the RFC 1123 label grammar Kubernetes namespace
// names must follow.
var namespaceNamePattern = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

// ValidName reports whether name is a syntactically valid Kubernetes
// namespace name.
func ValidName(name string) bool {
	return name != "" &&
		len(name) <= namespaceNameMaxLength &&
		namespaceNamePattern.MatchString(name)
}

// List is the parsed content of one allowlist environment variable.
type List struct {
	// Names holds the valid, sorted, deduplicated namespace names.
	Names []string
	// Dropped holds the entries that were discarded because they are not
	// valid namespace names, so the caller can surface them.
	Dropped []string
	// Fallback is true when no valid entry was present and the documented
	// default was applied instead.
	Fallback bool
}

// Contains reports whether name is one of the namespaces in the list.
func (l List) Contains(name string) bool {
	return slices.Contains(l.Names, name)
}

// parseList splits a comma-separated namespace list into the valid entries
// (sorted and deduplicated) and the entries dropped for being invalid
// namespace names. Empty entries are ignored.
func parseList(raw string) (names []string, dropped []string) {
	for _, namespace := range strings.Split(raw, ",") {
		if namespace = strings.TrimSpace(namespace); !ValidName(namespace) {
			if namespace != "" {
				dropped = append(dropped, namespace)
			}
			continue
		}
		if !slices.Contains(names, namespace) {
			names = append(names, namespace)
		}
	}
	sort.Strings(names)
	return names, dropped
}

// load reads envVar and applies fallback when it holds no valid namespace
// name: a malformed value can only narrow the scope, never widen it.
func load(envVar, fallback string) List {
	names, dropped := parseList(os.Getenv(envVar))
	if len(names) == 0 {
		return List{Names: []string{fallback}, Dropped: dropped, Fallback: true}
	}
	return List{Names: names, Dropped: dropped}
}

// AllowedNamespaces returns the effective list of namespaces whose custom
// resources are reconciled. The environment is read on every call so that
// the admission and reconcile paths always agree with the deployment
// configuration; the value is fixed for the lifetime of a deployment.
func AllowedNamespaces() List {
	return load(AllowedEnvVar, AllowedDefault)
}

// BmhNamespaces returns the effective list of namespaces metal3
// BareMetalHosts may be selected from via spec.bmhNamespace, i.e. the
// entries of OPENSTACK_BMH_NAMESPACES. The environment is read on every
// call so that the admission and reconcile paths always agree with the
// deployment configuration.
func BmhNamespaces() List {
	return load(BmhEnvVar, BmhDefault)
}

// BmhAllowed reports whether ns is a namespace BareMetalHosts may be
// selected from (spec.bmhNamespace). A namespace is a valid BMH namespace
// when it is listed in OPENSTACK_BMH_NAMESPACES or in
// OPENSTACK_ALLOWED_NAMESPACES: the latter keeps deployments like
// install_yamls working, where BMHs live in the control-plane namespace
// alongside the custom resources, without the admin having to list the
// namespace twice.
func BmhAllowed(ns string) bool {
	return BmhNamespaces().Contains(ns) || AllowedNamespaces().Contains(ns)
}

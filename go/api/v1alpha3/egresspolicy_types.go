// Copyright 2026 The kagent Authors
// SPDX-License-Identifier: Apache-2.0

package v1alpha3

import (
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

const EgressPolicyKind = "EgressPolicy"

// EgressPolicySpec grants additional HTTP(S) and TLS passthrough access to
// workloads in its namespace.
type EgressPolicySpec struct {
	// Destinations are additional origins the workload may reach.
	// +required
	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=64
	// +listType=map
	// +listMapKey=origin
	Destinations []EgressDestination `json:"destinations"`
}

// EgressDestination grants access to one HTTP(S) origin, including all its
// paths, or to one TLS passthrough destination.
// +kubebuilder:validation:XValidation:rule="!(has(self.authentication) || has(self.overrides)) || !(self.origin.contains('*') || self.origin.startsWith('tls://'))",message="authentication requires an exact HTTP(S) origin"
// +kubebuilder:validation:XValidation:rule="!self.origin.startsWith('tls://') || self.origin.matches(':[0-9]+$')",message="a tls:// origin requires a port"
type EgressDestination struct {
	// Origin is a scheme, DNS hostname, and port, optional for HTTP(S). A
	// wildcard replaces exactly one leftmost DNS label, for example
	// https://*.example.com. A tls:// origin, for example
	// tls://db.example.com:5432, allows TLS that the gateway forwards without
	// decryption, matched on the SNI server name and port; it cannot carry
	// authentication.
	// +required
	// +kubebuilder:validation:MaxLength=270
	// +kubebuilder:validation:Pattern=`^(https?|tls)://(\*\.([a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?\.)+|([a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?\.)*)[a-z]([-a-z0-9]{0,61}[a-z0-9])?(:([1-9][0-9]{0,3}|[1-5][0-9]{4}|6[0-4][0-9]{3}|65[0-4][0-9]{2}|655[0-2][0-9]|6553[0-5]))?$`
	Origin string `json:"origin"`
	// Authentication replaces a placeholder header at the gateway on every
	// request to the origin that no override matches. Requests must
	// send the header; its credential value is never supplied to the runtime.
	// +optional
	Authentication *EgressAuthentication `json:"authentication,omitempty"`
	// Overrides replace Authentication on the requests an override matches:
	// for each header the most specific match wins, otherwise Authentication
	// applies. A host that takes one credential on one path and another
	// elsewhere, a GitLab whose API sits under the git host for example, lists
	// the API's path here.
	// +optional
	// +kubebuilder:validation:MaxItems=16
	// +kubebuilder:validation:XValidation:rule="self.all(o, self.exists_one(p, p.match.path.prefix == o.match.path.prefix))",message="overrides cannot match the same path prefix twice"
	Overrides []EgressOverride `json:"overrides,omitempty"`
}

// EgressOverride replaces a destination's authentication on the requests that
// match.
type EgressOverride struct {
	// Match selects the requests this override applies to.
	// +required
	Match EgressRequestMatch `json:"match"`
	// Authentication replaces a placeholder header on the matching requests.
	// +required
	Authentication EgressAuthentication `json:"authentication"`
}

// EgressRequestMatch selects requests to a destination.
type EgressRequestMatch struct {
	// Path matches the request path.
	// +required
	Path EgressPathMatch `json:"path"`
}

// EgressPathMatch matches a request path.
type EgressPathMatch struct {
	// Prefix is a literal prefix of the request path. Matching is
	// case-sensitive, ignores the query and stops at a segment boundary, and a
	// trailing slash is significant: "/api/" matches "/api/v4" but not "/api".
	// The prefix uses URI unreserved characters and slashes, without dot or
	// empty segments.
	// +required
	// +kubebuilder:validation:MaxLength=1024
	// +kubebuilder:validation:Pattern=`^/([A-Za-z0-9._~-]+/)*[A-Za-z0-9._~-]*$`
	// +kubebuilder:validation:XValidation:rule="!self.matches('(^|/)[.][.]?(/|$)')",message="prefix cannot contain . or .. segments"
	Prefix string `json:"prefix"`
}

// EgressAuthentication replaces a request header with a prefix and credential.
// +kubebuilder:validation:ExactlyOneOf=secretKeyRef;actorJwt;credentialProvider
type EgressAuthentication struct {
	// Header is the request header carrying the credential, for example
	// Authorization or X-API-Key.
	// +required
	// +kubebuilder:validation:MaxLength=256
	// +kubebuilder:validation:Pattern=`^[!#$%&'*+.^_|~0-9A-Za-z-]+$`
	// +kubebuilder:validation:XValidation:rule="!(self.lowerAscii() in ['host', 'connection', 'content-length', 'transfer-encoding', 'te', 'trailer', 'upgrade', 'keep-alive', 'proxy-authorization', 'proxy-authenticate', 'cookie'])",message="this header cannot carry an egress credential"
	Header string `json:"header"`
	// Prefix is prepended verbatim to the credential value, for example "Bearer ".
	// Include any separating space. Omitted or empty means no prefix.
	// +optional
	// +kubebuilder:validation:MaxLength=256
	// +kubebuilder:validation:Pattern=`^[^\x00-\x08\x0a-\x1f\x7f]*$`
	Prefix *string `json:"prefix,omitempty"`
	// SecretKeyRef selects a required key in the EgressPolicy's namespace.
	// +optional
	// +kubebuilder:validation:XValidation:rule="has(self.name) && self.name != '' && self.key != ''",message="secretKeyRef requires a name and key"
	// +kubebuilder:validation:XValidation:rule="!has(self.optional) || !self.optional",message="egress credentials cannot be optional"
	SecretKeyRef *corev1.SecretKeySelector `json:"secretKeyRef,omitempty"`
	// ActorJWT authenticates as the executing Actor. The gateway mints and injects the token.
	// +optional
	ActorJWT *ActorJWT `json:"actorJwt,omitempty"`
	// CredentialProvider selects a credential served by an external credential
	// provider registered with the egress gateway. Kagent does not check that the
	// provider or the credential exists.
	// +optional
	CredentialProvider *EgressCredentialProvider `json:"credentialProvider,omitempty"`
}

// EgressCredentialProvider names one credential of an external credential provider.
// The gateway asks the provider for <name>/<resource namespace>/<path>, where the
// namespace is that of the resource naming the provider, and
// passes the executing Actor's identity, which the provider must authorize.
type EgressCredentialProvider struct {
	// Name is the provider's name as registered with the egress gateway, a
	// lowercase DNS name. k8s.io and kagent.dev names are reserved.
	// +required
	// +kubebuilder:validation:MaxLength=253
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?(\.[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?)*$`
	// +kubebuilder:validation:XValidation:rule="self != 'k8s.io' && self != 'kagent.dev' && !self.endsWith('.kagent.dev')",message="this credential provider name is reserved"
	Name string `json:"name"`
	// Path identifies the credential within the provider, as one or more
	// segments separated by "/". The provider defines its meaning. The
	// namespace of the resource naming the provider always precedes it and
	// cannot be overridden.
	// +required
	// +kubebuilder:validation:MaxLength=512
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9][A-Za-z0-9._-]*(/[A-Za-z0-9][A-Za-z0-9._-]*)*$`
	Path string `json:"path"`
}

// +genclient
// +kubebuilder:object:root=true
// +kubebuilder:resource:path=egresspolicies,singular=egresspolicy,scope=Namespaced,categories=kagent
// +kubebuilder:metadata:annotations="helm.sh/resource-policy=keep"

// EgressPolicy is a reusable grant of additional network access. Workloads in its
// namespace select it explicitly; changes update their existing runtime Actors.
type EgressPolicy struct {
	metav1.TypeMeta `json:",inline"`
	// +optional
	metav1.ObjectMeta `json:"metadata,omitempty"`
	// +required
	Spec EgressPolicySpec `json:"spec"`
}

// +kubebuilder:object:root=true

// EgressPolicyList contains EgressPolicy resources.
type EgressPolicyList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []EgressPolicy `json:"items"`
}

func init() {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(GroupVersion, &EgressPolicy{}, &EgressPolicyList{})
		return nil
	})
}

// Reasons for the independent EgressPoliciesApplied condition on Agents and
// SandboxTemplates. Grant resolution and admission never block runtime readiness.
const (
	EgressPoliciesReasonApplied             = "Applied"
	EgressPoliciesReasonNotFound            = "EgressPolicyNotFound"
	EgressPoliciesReasonInvalidEgressPolicy = "InvalidEgressPolicy"
	EgressPoliciesReasonConflict            = "EgressGrantConflict"
)

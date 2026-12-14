package translator

import (
	"k8s.io/utils/ptr"

	"github.com/kagent-dev/kagent/go/api/v1alpha3"
)

// GoogleAccessTokenAuthority is the Substrate credential provider that reads a
// Google service account key Secret and returns a short-lived cloud-platform
// access token minted from it (giantswarm/substrate-credential-providers), so
// the key never reaches the gateway's request or the runtime.
const GoogleAccessTokenAuthority = "google-access-token.k8s.io"

// VertexAIConfig is the project and location of a Vertex AI ModelConfig, for
// either provider that reaches Vertex AI; nil for every other provider or an
// incomplete spec.
func VertexAIConfig(spec *v1alpha3.ModelConfigSpec) *v1alpha3.BaseVertexAIConfig {
	switch spec.Provider {
	case v1alpha3.ModelProviderGeminiVertexAI:
		if spec.GeminiVertexAI != nil {
			return &spec.GeminiVertexAI.BaseVertexAIConfig
		}
	case v1alpha3.ModelProviderAnthropicVertexAI:
		if spec.AnthropicVertexAI != nil {
			return &spec.AnthropicVertexAI.BaseVertexAIConfig
		}
	}
	return nil
}

// VertexAIGatewayCredential reports whether the egress gateway authenticates
// the ModelConfig's Vertex AI calls with an access token minted from its
// service account key: a Vertex AI ModelConfig whose apiKeySecret names a key.
func VertexAIGatewayCredential(spec *v1alpha3.ModelConfigSpec) bool {
	return VertexAIConfig(spec) != nil && spec.APIKeySecret != "" && spec.ActorJWT == nil && !ptr.Deref(spec.TokenPassthrough, false)
}

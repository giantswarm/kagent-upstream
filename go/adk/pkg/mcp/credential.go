package mcp

import (
	"slices"
	"strings"

	"github.com/kagent-dev/kagent/go/adk/pkg/constants"
	configv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/config/v1"
)

// RequiresCallerCredential reports whether an agent or subagent uses the
// caller's authority for MCP requests or model API key passthrough.
func RequiresCallerCredential(agent *configv1.ADKAgentConfig, propagateToken bool) bool {
	if agent.GetModel().GetApiKeyPassthrough() {
		return true
	}
	for _, server := range agent.GetHttpTools() {
		if server.GetTokenPassthrough() || takesCallerCredential(server.GetParams().GetHeaders(), server.GetAllowedHeaders(), propagateToken) {
			return true
		}
	}
	for _, server := range agent.GetSseTools() {
		if server.GetTokenPassthrough() || takesCallerCredential(server.GetParams().GetHeaders(), server.GetAllowedHeaders(), propagateToken) {
			return true
		}
	}
	for _, subagent := range agent.GetSubAgents() {
		if RequiresCallerCredential(subagent, propagateToken) {
			return true
		}
	}
	return false
}

func takesCallerCredential(headers map[string]string, allowed []string, propagateToken bool) bool {
	for name := range headers {
		if strings.EqualFold(name, constants.AuthorizationHeader) {
			return false
		}
	}
	return propagateToken || slices.ContainsFunc(allowed, func(name string) bool {
		return strings.EqualFold(name, constants.AuthorizationHeader)
	})
}

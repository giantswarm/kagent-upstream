package config

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"

	"github.com/a2aproject/a2a-go/v2/a2a"

	apia2a "github.com/kagent-dev/kagent/go/api/a2a"
	configv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/config/v1"
)

// LoadAgentConfig loads agent configuration from config.json file
func LoadAgentConfig(configPath string) (*configv1.ADKConfig, error) {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file %s: %w", configPath, err)
	}

	var config configv1.ADKConfig
	if err := Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %w", err)
	}

	applyModelAgentHeaders(config.Agent, ModelAgentHeaders(&config))
	return &config, nil
}

// ModelAgentHeaders names the compiled root template for model and embedding requests.
func ModelAgentHeaders(config *configv1.ADKConfig) map[string]string {
	headers := map[string]string{}
	if name := config.GetAgent().GetName(); name != "" {
		headers[apia2a.ModelAgentHeader] = name
	}
	if namespace := config.GetRuntime().GetNamespace(); namespace != "" {
		headers[apia2a.ModelAgentNamespaceHeader] = namespace
	}
	return headers
}

func applyModelAgentHeaders(agent *configv1.ADKAgentConfig, headers map[string]string) {
	for _, model := range []*configv1.ADKModelConfig{agent.GetModel(), agent.GetContextConfig().GetCompaction().GetSummarizerModel()} {
		if model == nil {
			continue
		}
		if model.Headers == nil {
			model.Headers = maps.Clone(headers)
			continue
		}
		maps.DeleteFunc(model.Headers, func(key, _ string) bool {
			return strings.EqualFold(key, apia2a.ModelAgentHeader) || strings.EqualFold(key, apia2a.ModelAgentNamespaceHeader)
		})
		maps.Copy(model.Headers, headers)
	}
	for _, child := range agent.GetSubAgents() {
		applyModelAgentHeaders(child, headers)
	}
}

// LoadAgentCard loads agent card from agent-card.json file
func LoadAgentCard(cardPath string) (*a2a.AgentCard, error) {
	data, err := os.ReadFile(cardPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read agent card file %s: %w", cardPath, err)
	}

	var card a2a.AgentCard
	if err := json.Unmarshal(data, &card); err != nil {
		return nil, fmt.Errorf("failed to parse agent card file: %w", err)
	}

	return &card, nil
}

// LoadAgentConfigs loads both config and agent card from the config directory
func LoadAgentConfigs(configDir string) (*configv1.ADKConfig, *a2a.AgentCard, error) {
	configPath := filepath.Join(configDir, "config.json")
	cardPath := filepath.Join(configDir, "agent-card.json")

	config, err := LoadAgentConfig(configPath)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to load agent config: %w", err)
	}

	if err := ValidateAgentConfigUsage(config.Agent); err != nil {
		return nil, nil, fmt.Errorf("invalid agent config: %w", err)
	}

	card, err := LoadAgentCard(cardPath)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to load agent card: %w", err)
	}

	return config, card, nil
}

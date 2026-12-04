package claude

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kagent-dev/kagent/go/api/v1alpha3"
	"github.com/kagent-dev/kagent/go/core/internal/egress"
	"github.com/kagent-dev/kagent/go/core/internal/substrate"
	"github.com/kagent-dev/kagent/go/core/internal/translator"
	claudeconfig "github.com/kagent-dev/kagent/go/harness/claude/config"
	"github.com/kagent-dev/kagent/go/pkg/tracing"
	"github.com/stretchr/testify/require"
	"istio.io/istio/pkg/kube/krt"
	"istio.io/istio/pkg/kube/krt/krttest"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const credentialValue = "credential-must-not-be-serialized" // #nosec G101 -- Marker used to detect accidental credential serialization.

const (
	testAnthropicModel         = "claude-sonnet-4-5"
	testModelSecretName        = "model-auth"
	testAPIKeyField            = "api-key"
	testControllerOrigin       = "http://kagent-controller.kagent:8083"
	testAnthropicOrigin        = "https://api.anthropic.com:443"
	testAPIKeyHeader           = "x-api-key"
	testAPIKeyURI              = "ate-secret://k8s.io/default/test/model-auth/api-key" // #nosec G101 -- Secret reference URI fixture, not a credential.
	testHTTPGatewayURL         = "http://host.docker.internal:8090/anthropic"
	testOAuthTokenField        = "oauth-token" // #nosec G101 -- Test fixture field name, not a credential.
	testAuthorizationHeader    = "authorization"
	testBearerPrefix           = "Bearer "
	testHTTPSGatewayURL        = "https://gateway.example.com/anthropic"
	testAnthropicExtendedModel = "claude-sonnet-4-6"
	testBedrockModel           = "us.anthropic.claude-sonnet-4-5-20250929-v1:0"
	testAWSRegion              = "us-west-2"
	testGoogleCredentialsField = "credentials.json"
	testGoogleProject          = "project"
	testSystemPrompt           = "help carefully"
	testCollectorOrigin        = "http://collector:4317"
	testTracesEndpointEnv      = "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"
	testTracesExporterEnv      = "OTEL_TRACES_EXPORTER"
	testOTLPExporter           = "otlp"
	testMetricsExporterEnv     = "OTEL_METRICS_EXPORTER"
	testDisabledExporter       = "none"
	testLogsExporterEnv        = "OTEL_LOGS_EXPORTER"
	testRunnableAgentName      = "runnable-agent"
	testResourceAttributesEnv  = "OTEL_RESOURCE_ATTRIBUTES"
	testNamespace              = "test"
	testClaudeModel            = "claude"
	testArtifactName           = "review"
	testMCPTokenField          = "mcp-token" // #nosec G101 -- Test fixture field name, not a credential.
	testMCPURL                 = "https://mcp.example.com/mcp"
	testEchoToolName           = "echo"
	testMCPServerKind          = "RemoteMCPServer"
	testFirstToolName          = "one"
	testSecondToolName         = "two"
	testRootModelName          = "claude-root"
	testChildModelName         = "child-model"
	testSpecialistPrompt       = "specialize"
	testSpecialistName         = "specialist"
	testSpecialistDescription  = "Handles specialist requests"
	testChildAgentName         = "child"
	testAssistantName          = "assistant"
	testURLWithCredentials     = "https://user:password@example.com" // #nosec G101 -- Invalid URL fixture for rejecting embedded credentials.
)

func TestCompileProviderCredentials(t *testing.T) {
	tests := []struct {
		name            string
		model           v1alpha3.ModelConfigSpec
		secretData      map[string][]byte
		wantEnv         map[string]string
		wantEgress      []string
		wantCredentials []egress.Credential
		wantErr         string
	}{
		{
			name: "Anthropic",
			model: v1alpha3.ModelConfigSpec{Provider: v1alpha3.ModelProviderAnthropic, Model: testAnthropicModel,
				APIKeySecret: testModelSecretName, APIKeySecretKey: testAPIKeyField},
			secretData:      map[string][]byte{testAPIKeyField: []byte(credentialValue)},
			wantEnv:         map[string]string{claudeconfig.AnthropicAPIKeyEnvName: translator.CredentialPlaceholder},
			wantEgress:      []string{testControllerOrigin, testAnthropicOrigin},
			wantCredentials: []egress.Credential{{Hostname: "api.anthropic.com", Header: testAPIKeyHeader, URI: testAPIKeyURI}},
		},
		{
			name: "Anthropic gateway",
			model: v1alpha3.ModelConfigSpec{Provider: v1alpha3.ModelProviderAnthropic, Model: testAnthropicModel,
				APIKeySecret: testModelSecretName, APIKeySecretKey: testAPIKeyField,
				// cacheTTL is defaulted to "5m" by the CRD whenever the anthropic block is set.
				Anthropic: &v1alpha3.AnthropicConfig{BaseURL: testHTTPGatewayURL, CacheTTL: "5m"}},
			secretData: map[string][]byte{testAPIKeyField: []byte(credentialValue)},
			wantEnv: map[string]string{claudeconfig.AnthropicAPIKeyEnvName: translator.CredentialPlaceholder,
				claudeconfig.AnthropicBaseURLEnvName: testHTTPGatewayURL},
			wantEgress:      []string{"http://host.docker.internal:8090", testControllerOrigin},
			wantCredentials: []egress.Credential{{Hostname: "host.docker.internal", Header: testAPIKeyHeader, URI: testAPIKeyURI}},
		},
		{
			name: "Anthropic OAuth token",
			model: v1alpha3.ModelConfigSpec{Provider: v1alpha3.ModelProviderAnthropic, Model: testAnthropicModel,
				APIKeySecret: testModelSecretName, APIKeySecretKey: testOAuthTokenField,
				Anthropic: &v1alpha3.AnthropicConfig{CredentialType: v1alpha3.AnthropicCredentialTypeOAuthToken, CacheTTL: "5m"}},
			secretData:      map[string][]byte{testOAuthTokenField: []byte(credentialValue)},
			wantEnv:         map[string]string{claudeconfig.ClaudeOAuthTokenEnvName: translator.CredentialPlaceholder},
			wantEgress:      []string{testControllerOrigin, testAnthropicOrigin},
			wantCredentials: []egress.Credential{{Hostname: "api.anthropic.com", Header: testAuthorizationHeader, Prefix: testBearerPrefix, URI: "ate-secret://k8s.io/default/test/model-auth/oauth-token"}},
		},
		{
			name: "Anthropic OAuth token gateway",
			model: v1alpha3.ModelConfigSpec{Provider: v1alpha3.ModelProviderAnthropic, Model: testAnthropicModel,
				APIKeySecret: testModelSecretName, APIKeySecretKey: testOAuthTokenField,
				Anthropic: &v1alpha3.AnthropicConfig{CredentialType: v1alpha3.AnthropicCredentialTypeOAuthToken, BaseURL: testHTTPSGatewayURL, CacheTTL: "5m"}},
			secretData: map[string][]byte{testOAuthTokenField: []byte(credentialValue)},
			wantEnv: map[string]string{claudeconfig.ClaudeOAuthTokenEnvName: translator.CredentialPlaceholder,
				claudeconfig.AnthropicBaseURLEnvName: testHTTPSGatewayURL},
			wantEgress:      []string{testControllerOrigin, "https://gateway.example.com:443"},
			wantCredentials: []egress.Credential{{Hostname: "gateway.example.com", Header: testAuthorizationHeader, Prefix: testBearerPrefix, URI: "ate-secret://k8s.io/default/test/model-auth/oauth-token"}},
		},
		{
			// An installation's default ModelConfig sets maxTokens for the Go ADK
			// runtime; the same ModelConfig caps Claude Code's output per request.
			name: "Anthropic gateway with the shared maxTokens and prompt caching options",
			model: v1alpha3.ModelConfigSpec{Provider: v1alpha3.ModelProviderAnthropic, Model: testAnthropicExtendedModel,
				APIKeySecret: testModelSecretName, APIKeySecretKey: testAPIKeyField,
				Anthropic: &v1alpha3.AnthropicConfig{BaseURL: testHTTPGatewayURL, MaxTokens: 32000, PromptCaching: true, CacheTTL: "5m"}},
			secretData: map[string][]byte{testAPIKeyField: []byte(credentialValue)},
			wantEnv: map[string]string{claudeconfig.AnthropicAPIKeyEnvName: translator.CredentialPlaceholder,
				claudeconfig.AnthropicBaseURLEnvName: testHTTPGatewayURL, claudeconfig.MaxOutputTokensEnvName: "32000"},
			wantEgress:      []string{"http://host.docker.internal:8090", testControllerOrigin},
			wantCredentials: []egress.Credential{{Hostname: "host.docker.internal", Header: testAPIKeyHeader, URI: testAPIKeyURI}},
		},
		{
			name: "Bedrock IAM",
			model: v1alpha3.ModelConfigSpec{Provider: v1alpha3.ModelProviderBedrock, Model: testBedrockModel,
				APIKeySecret: testModelSecretName, Bedrock: &v1alpha3.BedrockConfig{Region: "us-east-1", CacheTTL: "5m"}},
			secretData: map[string][]byte{claudeconfig.AWSAccessKeyEnvName: []byte("access"), claudeconfig.AWSSecretKeyEnvName: []byte(credentialValue), claudeconfig.AWSSessionTokenEnvName: []byte("session")},
			wantErr:    "cannot use gateway header injection",
		},
		{
			name: "Bedrock API key",
			model: v1alpha3.ModelConfigSpec{Provider: v1alpha3.ModelProviderBedrock, Model: testBedrockModel,
				APIKeySecret: testModelSecretName, Bedrock: &v1alpha3.BedrockConfig{Region: testAWSRegion}},
			secretData:      map[string][]byte{claudeconfig.AWSBedrockTokenEnvName: []byte(credentialValue)},
			wantEnv:         map[string]string{claudeconfig.UseBedrockEnvName: "1", claudeconfig.AWSRegionEnvName: testAWSRegion, claudeconfig.AWSBedrockTokenEnvName: translator.CredentialPlaceholder},
			wantEgress:      []string{testControllerOrigin, "https://bedrock-runtime.us-west-2.amazonaws.com:443"},
			wantCredentials: []egress.Credential{{Hostname: "bedrock-runtime.us-west-2.amazonaws.com", Header: testAuthorizationHeader, Prefix: testBearerPrefix, URI: "ate-secret://k8s.io/default/test/model-auth/AWS_BEARER_TOKEN_BEDROCK"}},
		},
		{
			name: "Bedrock API key with the shared prompt caching options",
			model: v1alpha3.ModelConfigSpec{Provider: v1alpha3.ModelProviderBedrock, Model: testBedrockModel,
				APIKeySecret: testModelSecretName, Bedrock: &v1alpha3.BedrockConfig{Region: testAWSRegion, PromptCaching: true, CacheTTL: "5m"}},
			secretData:      map[string][]byte{claudeconfig.AWSBedrockTokenEnvName: []byte(credentialValue)},
			wantEnv:         map[string]string{claudeconfig.UseBedrockEnvName: "1", claudeconfig.AWSRegionEnvName: testAWSRegion, claudeconfig.AWSBedrockTokenEnvName: translator.CredentialPlaceholder},
			wantEgress:      []string{testControllerOrigin, "https://bedrock-runtime.us-west-2.amazonaws.com:443"},
			wantCredentials: []egress.Credential{{Hostname: "bedrock-runtime.us-west-2.amazonaws.com", Header: testAuthorizationHeader, Prefix: testBearerPrefix, URI: "ate-secret://k8s.io/default/test/model-auth/AWS_BEARER_TOKEN_BEDROCK"}},
		},
		{
			// The key stays in the Secret: Substrate mints the access token when the
			// gateway fetches the credential and Claude Code skips its own Google
			// authentication; the placeholder bearer is the header the gateway
			// replaces, since it adds none.
			name: "Anthropic Vertex AI",
			model: v1alpha3.ModelConfigSpec{Provider: v1alpha3.ModelProviderAnthropicVertexAI, Model: "claude-sonnet-4-5@20250929",
				APIKeySecret: testModelSecretName, APIKeySecretKey: testGoogleCredentialsField,
				AnthropicVertexAI: &v1alpha3.AnthropicVertexAIConfig{BaseVertexAIConfig: v1alpha3.BaseVertexAIConfig{ProjectID: testGoogleProject, Location: "us-east5"}}},
			secretData: map[string][]byte{testGoogleCredentialsField: []byte(`{"type":"service_account","project_id":"project","token_uri":"https://oauth2.googleapis.com/token","private_key":"` + credentialValue + `"}`)},
			wantEnv: map[string]string{claudeconfig.UseVertexEnvName: "1", claudeconfig.SkipVertexAuthEnvName: "1",
				claudeconfig.VertexProjectEnvName: testGoogleProject, claudeconfig.VertexRegionEnvName: "us-east5",
				claudeconfig.AnthropicCustomHeadersEnvName: "Authorization: Bearer kagent-credential-injected\nx-kagent-agent: assistant\nx-kagent-agent-namespace: test"},
			wantEgress:      []string{testControllerOrigin, "https://us-east5-aiplatform.googleapis.com:443"},
			wantCredentials: []egress.Credential{{Hostname: "us-east5-aiplatform.googleapis.com", Header: testAuthorizationHeader, Prefix: testBearerPrefix, URI: "ate-secret://google-access-token.k8s.io/default/test/model-auth/credentials.json"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input, reader := testInput(t, tt.model, tt.secretData)
			revision, err := NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("expected unsupported credential error, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var config claudeconfig.Config
			if err := json.Unmarshal(revision.ConfigJSON, &config); err != nil {
				t.Fatal(err)
			}
			if config.Model != tt.model.Model || config.AppendSystemPrompt != testSystemPrompt || config.ExpectedClaudeVersion != claudeconfig.PinnedClaudeVersion {
				t.Fatalf("compiled config = %#v", config)
			}
			gotEnvironment := map[string]string{}
			for _, variable := range revision.Environment {
				if variable.ValueFrom != nil {
					t.Fatalf("unresolved environment variable = %#v", variable)
				}
				gotEnvironment[variable.Name] = variable.Value
			}
			for name, value := range tt.wantEnv {
				if gotEnvironment[name] != value {
					t.Errorf("environment[%s] = %q, want %q", name, gotEnvironment[name], value)
				}
			}
			if gotEnvironment[claudeconfig.SandboxEnvName] != "1" {
				t.Errorf("environment[%s] = %q, want %q", claudeconfig.SandboxEnvName, gotEnvironment[claudeconfig.SandboxEnvName], "1")
			}
			// Claude Code prefers an API key over its OAuth token, so exactly
			// one of the two is set.
			_, hasAPIKey := gotEnvironment[claudeconfig.AnthropicAPIKeyEnvName]
			_, hasOAuthToken := gotEnvironment[claudeconfig.ClaudeOAuthTokenEnvName]
			if tt.model.Provider == v1alpha3.ModelProviderAnthropic && hasAPIKey == hasOAuthToken {
				t.Errorf("environment sets ANTHROPIC_API_KEY=%v and CLAUDE_CODE_OAUTH_TOKEN=%v, want exactly one", hasAPIKey, hasOAuthToken)
			}
			// The template's identity on every model call, in Claude's "Name: Value" lines.
			if _, ok := tt.wantEnv[claudeconfig.AnthropicCustomHeadersEnvName]; !ok {
				if want := "x-kagent-agent: assistant\nx-kagent-agent-namespace: test"; gotEnvironment[claudeconfig.AnthropicCustomHeadersEnvName] != want {
					t.Errorf("environment[%s] = %q, want %q", claudeconfig.AnthropicCustomHeadersEnvName, gotEnvironment[claudeconfig.AnthropicCustomHeadersEnvName], want)
				}
			}
			if !reflect.DeepEqual(revision.EgressDestinations, tt.wantEgress) {
				t.Errorf("egress = %v", revision.EgressDestinations)
			}
			if !reflect.DeepEqual(revision.Credentials, tt.wantCredentials) {
				t.Errorf("credentials = %+v, want %+v", revision.Credentials, tt.wantCredentials)
			}
			if _, exists := gotEnvironment[claudeconfig.GoogleApplicationCredentialsEnvName]; exists {
				t.Error("environment points Claude Code at a local Google credential file")
			}
			if bytes.Contains(revision.ConfigJSON, []byte(credentialValue)) || bytes.Contains(revision.Provenance, []byte(credentialValue)) {
				t.Fatal("compiled config or provenance contains credential material")
			}
			if bytes.Contains(revision.Provenance, []byte(`"kind":"Secret"`)) {
				t.Fatalf("provenance contains gateway-managed Secret: %s", revision.Provenance)
			}

			again, err := NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input)
			if err != nil || !reflect.DeepEqual(revision, again) {
				t.Fatalf("compilation is not deterministic: %v", err)
			}
		})
	}
}

func TestCompileRejectsAnthropicOAuthTokenOverHTTP(t *testing.T) {
	for _, baseURL := range []string{
		"http://gateway.example.com/anthropic",
		"http://localhost:8090/anthropic",
		"http://127.0.0.1:8090/anthropic",
	} {
		t.Run(baseURL, func(t *testing.T) {
			model := v1alpha3.ModelConfigSpec{
				Provider: v1alpha3.ModelProviderAnthropic, Model: testAnthropicModel,
				APIKeySecret: testModelSecretName, APIKeySecretKey: testOAuthTokenField,
				Anthropic: &v1alpha3.AnthropicConfig{
					CredentialType: v1alpha3.AnthropicCredentialTypeOAuthToken, BaseURL: baseURL,
				},
			}
			input, reader := testInput(t, model, map[string][]byte{testOAuthTokenField: []byte(credentialValue)})
			revision, err := NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input)
			var validation *translator.ValidationError
			require.ErrorAs(t, err, &validation)
			require.ErrorContains(t, err, "OAuth tokens require an HTTPS Anthropic baseUrl")
			require.Nil(t, revision)
		})
	}
}

func TestCompileTracing(t *testing.T) {
	t.Setenv("OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT", "NO_CONTENT")
	t.Setenv(testTracesExporterEnv, testOTLPExporter)
	t.Setenv(testTracesEndpointEnv, testCollectorOrigin)
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_PROTOCOL", "grpc")
	model := v1alpha3.ModelConfigSpec{
		Provider: v1alpha3.ModelProviderAnthropic, Model: testAnthropicModel,
		APIKeySecret: testModelSecretName, APIKeySecretKey: testAPIKeyField,
	}
	input, reader := testInput(t, model, map[string][]byte{testAPIKeyField: []byte("secret")})
	revision, err := NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(revision.Capabilities, []string{"CHOWN", "SETGID", "SETUID"}) {
		t.Fatalf("a Claude revision asks for what running Claude Code unprivileged needs, got %v", revision.Capabilities)
	}
	if !reflect.DeepEqual(revision.EgressDestinations, []string{testCollectorOrigin, testControllerOrigin, testAnthropicOrigin}) {
		t.Fatalf("egress = %v", revision.EgressDestinations)
	}
	environment := map[string]string{}
	for _, variable := range revision.Environment {
		environment[variable.Name] = variable.Value
	}
	for name, value := range map[string]string{
		testTracesEndpointEnv:         testCollectorOrigin,
		"OTEL_EXPORTER_OTLP_PROTOCOL": "grpc", testTracesExporterEnv: testOTLPExporter,
		testMetricsExporterEnv: testDisabledExporter, testLogsExporterEnv: testDisabledExporter,
		"OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT": "false",
		"OTEL_SERVICE_NAME":       testRunnableAgentName,
		testResourceAttributesEnv: "gen_ai.main_agent.id=test/runnable-agent,gen_ai.main_agent.name=runnable-agent,gen_ai.provider.name=anthropic,gen_ai.request.model=claude-sonnet-4-5,service.namespace=test",
		"KAGENT_NAME":             testRunnableAgentName,
		"KAGENT_NAMESPACE":        testNamespace,
	} {
		if environment[name] != value {
			t.Errorf("environment[%s] = %q, want %q", name, environment[name], value)
		}
	}
	if _, redundant := environment["OTEL_EXPORTER_OTLP_TRACES_PROTOCOL"]; redundant {
		t.Error("trace protocol rendered although it matches the shared protocol")
	}
	t.Setenv("OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT", "SPAN_ONLY")
	revision, err = NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	environment = map[string]string{}
	for _, variable := range revision.Environment {
		environment[variable.Name] = variable.Value
	}
	if config, err := claudeconfig.Parse(revision.ConfigJSON); err != nil || !config.RuntimeTelemetry.CaptureContent {
		t.Errorf("compiled capture = %v, %v; the adapter derives Claude's content flags from it", config.RuntimeTelemetry.CaptureContent, err)
	}
	if got := environment["OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT"]; got != tracing.CaptureContentSpanOnly {
		t.Errorf("capture environment = %q, want %q", got, tracing.CaptureContentSpanOnly)
	}
}

func TestCompileLogging(t *testing.T) {
	t.Setenv("OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT", "NO_CONTENT")
	t.Setenv("KAGENT_OTEL_CAPTURE_RAW_API_BODIES", "false")
	t.Setenv(testLogsExporterEnv, testOTLPExporter)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://logs:4318")
	t.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", "http/protobuf")
	model := v1alpha3.ModelConfigSpec{
		Provider: v1alpha3.ModelProviderAnthropic, Model: testAnthropicModel,
		APIKeySecret: testModelSecretName, APIKeySecretKey: testAPIKeyField,
	}
	input, reader := testInput(t, model, map[string][]byte{testAPIKeyField: []byte("secret")})
	revision, err := NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(revision.EgressDestinations, []string{testControllerOrigin, "http://logs:4318", testAnthropicOrigin}) {
		t.Fatalf("egress = %v", revision.EgressDestinations)
	}
	environment := map[string]string{}
	for _, variable := range revision.Environment {
		environment[variable.Name] = variable.Value
	}
	for name, value := range map[string]string{
		"OTEL_EXPORTER_OTLP_ENDPOINT": "http://logs:4318",
		"OTEL_EXPORTER_OTLP_PROTOCOL": "http/protobuf", testTracesExporterEnv: testDisabledExporter,
		testLogsExporterEnv: testOTLPExporter, testMetricsExporterEnv: testDisabledExporter,
	} {
		if environment[name] != value {
			t.Errorf("environment[%s] = %q, want %q", name, environment[name], value)
		}
	}
	for _, name := range []string{"OTEL_LOG_USER_PROMPTS", "OTEL_LOG_TOOL_DETAILS", "OTEL_LOG_ASSISTANT_RESPONSES", "OTEL_LOG_TOOL_CONTENT", "OTEL_LOG_RAW_API_BODIES"} {
		if _, exists := environment[name]; exists {
			t.Fatalf("logging-only revision enables sensitive telemetry %s by default", name)
		}
	}

	t.Setenv("OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT", "SPAN_ONLY")
	t.Setenv("KAGENT_OTEL_CAPTURE_RAW_API_BODIES", "true")
	revision, err = NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	environment = map[string]string{}
	for _, variable := range revision.Environment {
		environment[variable.Name] = variable.Value
	}
	if environment["OTEL_LOG_RAW_API_BODIES"] != "1" {
		t.Errorf("raw API body environment = %q, want 1", environment["OTEL_LOG_RAW_API_BODIES"])
	}
}

func TestCompileAcceptsTheSharedPromptCachingModelConfig(t *testing.T) {
	// The platform's default ModelConfig carries the Go ADK runtime's prompt
	// caching options; Claude Code caches on its own, so the same ModelConfig
	// serves both runtimes.
	model := v1alpha3.ModelConfigSpec{
		Provider: v1alpha3.ModelProviderAnthropic, Model: testAnthropicExtendedModel,
		APIKeySecret: testModelSecretName, APIKeySecretKey: testAPIKeyField,
		Anthropic: &v1alpha3.AnthropicConfig{PromptCaching: true, CacheTTL: "5m"},
	}
	input, reader := testInput(t, model, map[string][]byte{testAPIKeyField: []byte("secret")})
	if _, err := NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input); err != nil {
		t.Fatalf("Compile() error = %v; promptCaching with the default cacheTTL is accepted", err)
	}
}

func TestCompileRejectsAHarnessSettingClaudesOutputCap(t *testing.T) {
	model := v1alpha3.ModelConfigSpec{
		Provider: v1alpha3.ModelProviderAnthropic, Model: testAnthropicExtendedModel,
		APIKeySecret: testModelSecretName, APIKeySecretKey: testAPIKeyField,
	}
	input, reader := testInput(t, model, map[string][]byte{testAPIKeyField: []byte("secret")})
	input.Harness.Spec.Env = []v1alpha3.RuntimeEnvVar{{Name: claudeconfig.MaxOutputTokensEnvName, Value: "64000"}}
	_, err := NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input)
	var validation *translator.ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("Compile() error = %v, want validation error: the ModelConfig owns the output cap", err)
	}
}

func TestCompileRejectsUnsupportedConfiguration(t *testing.T) {
	tests := []struct {
		name  string
		model v1alpha3.ModelConfigSpec
	}{
		{name: "provider", model: v1alpha3.ModelConfigSpec{Provider: v1alpha3.ModelProviderOpenAI, Model: "gpt"}},
		{name: "passthrough", model: v1alpha3.ModelConfigSpec{Provider: v1alpha3.ModelProviderAnthropic, Model: testClaudeModel, APIKeyPassthrough: true}},
		{name: "headers", model: v1alpha3.ModelConfigSpec{Provider: v1alpha3.ModelProviderAnthropic, Model: testClaudeModel, DefaultHeaders: map[string]string{"x": "y"}}},
		{name: "Anthropic options", model: v1alpha3.ModelConfigSpec{Provider: v1alpha3.ModelProviderAnthropic, Model: testClaudeModel, Anthropic: &v1alpha3.AnthropicConfig{Temperature: "0.5"}}},
		{name: "Anthropic cache TTL", model: v1alpha3.ModelConfigSpec{Provider: v1alpha3.ModelProviderAnthropic, Model: testClaudeModel, APIKeySecret: testModelSecretName, APIKeySecretKey: testAPIKeyField, Anthropic: &v1alpha3.AnthropicConfig{CacheTTL: "1h"}}},
		{name: "Anthropic relative base URL", model: v1alpha3.ModelConfigSpec{Provider: v1alpha3.ModelProviderAnthropic, Model: testClaudeModel, APIKeySecret: testModelSecretName, APIKeySecretKey: testAPIKeyField, Anthropic: &v1alpha3.AnthropicConfig{BaseURL: "/v1"}}},
		{name: "Anthropic base URL credentials", model: v1alpha3.ModelConfigSpec{Provider: v1alpha3.ModelProviderAnthropic, Model: testClaudeModel, APIKeySecret: testModelSecretName, APIKeySecretKey: testAPIKeyField, Anthropic: &v1alpha3.AnthropicConfig{BaseURL: testURLWithCredentials}}},
		{name: "Bedrock options", model: v1alpha3.ModelConfigSpec{Provider: v1alpha3.ModelProviderBedrock, Model: testClaudeModel, APIKeySecret: testModelSecretName, Bedrock: &v1alpha3.BedrockConfig{Region: "us-east-1", PromptCaching: true, CacheTTL: "1h"}}},
		{name: "Vertex options", model: v1alpha3.ModelConfigSpec{Provider: v1alpha3.ModelProviderAnthropicVertexAI, Model: testClaudeModel, APIKeySecret: testModelSecretName, APIKeySecretKey: testGoogleCredentialsField, AnthropicVertexAI: &v1alpha3.AnthropicVertexAIConfig{BaseVertexAIConfig: v1alpha3.BaseVertexAIConfig{ProjectID: testGoogleProject, Location: "global", Temperature: "0.5"}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input, reader := testInput(t, tt.model, map[string][]byte{testAPIKeyField: []byte("secret"), claudeconfig.AWSAccessKeyEnvName: []byte("access"), claudeconfig.AWSSecretKeyEnvName: []byte("secret"), testGoogleCredentialsField: []byte(`{"type":"service_account"}`)})
			_, err := NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input)
			var validation *translator.ValidationError
			if !errors.As(err, &validation) {
				t.Fatalf("Compile() error = %v, want validation error", err)
			}
		})
	}
}

func TestCompileRejectsProviderOwnedHarnessEnvironment(t *testing.T) {
	model := v1alpha3.ModelConfigSpec{
		Provider: v1alpha3.ModelProviderAnthropic, Model: testAnthropicModel,
		APIKeySecret: testModelSecretName, APIKeySecretKey: testAPIKeyField,
	}
	input, reader := testInput(t, model, map[string][]byte{testAPIKeyField: []byte("secret")})
	for _, name := range []string{claudeconfig.AnthropicBaseURLEnvName, claudeconfig.AnthropicCustomHeadersEnvName, claudeconfig.AnthropicAuthTokenEnvName, claudeconfig.ClaudeOAuthTokenEnvName, claudeconfig.SkipVertexAuthEnvName, claudeconfig.GoogleApplicationCredentialsEnvName} {
		value := "http://mock.example.com"
		input.Harness.Spec.Env = []v1alpha3.RuntimeEnvVar{{Name: name, Value: value}}
		_, err := NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input)
		var validation *translator.ValidationError
		if !errors.As(err, &validation) {
			t.Fatalf("Compile() with Harness env %s: error = %v, want validation error", name, err)
		}
	}
}

func TestCompileRejectsManagedOTELEnvironment(t *testing.T) {
	model := v1alpha3.ModelConfigSpec{
		Provider: v1alpha3.ModelProviderAnthropic, Model: testAnthropicModel,
		APIKeySecret: testModelSecretName, APIKeySecretKey: testAPIKeyField,
	}
	input, reader := testInput(t, model, map[string][]byte{testAPIKeyField: []byte("secret")})
	value := "http://other-collector:4317"
	input.Harness.Spec.Env = []v1alpha3.RuntimeEnvVar{{Name: testTracesEndpointEnv, Value: value}}

	_, err := NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input)
	var validation *translator.ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("Compile() error = %v, want managed OTEL environment conflict", err)
	}
}

func TestCompileAllowsUnmanagedOTELEnvironment(t *testing.T) {
	model := v1alpha3.ModelConfigSpec{
		Provider: v1alpha3.ModelProviderAnthropic, Model: testAnthropicModel,
		APIKeySecret: testModelSecretName, APIKeySecretKey: testAPIKeyField,
	}
	input, reader := testInput(t, model, map[string][]byte{testAPIKeyField: []byte("secret")})
	value := "department=engineering"
	input.Harness.Spec.Env = []v1alpha3.RuntimeEnvVar{{Name: testResourceAttributesEnv, Value: value}}

	revision, err := NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	var attributes []string
	for _, variable := range revision.Environment {
		if variable.Name == testResourceAttributesEnv {
			attributes = append(attributes, variable.Value)
		}
	}
	if len(attributes) != 1 || !strings.HasPrefix(attributes[0], value+",") || !strings.Contains(attributes[0], "gen_ai.main_agent.name=runnable-agent") {
		t.Fatalf("harness resource attributes = %q, want one value keeping them beside the identity", attributes)
	}
}

func TestCompileRootSkillsAndPluginSelections(t *testing.T) {
	model := v1alpha3.ModelConfigSpec{
		Provider: v1alpha3.ModelProviderAnthropic, Model: testAnthropicModel,
		APIKeySecret: testModelSecretName, APIKeySecretKey: testAPIKeyField,
	}
	input, reader := testInput(t, model, map[string][]byte{testAPIKeyField: []byte("secret")})
	input.Root.Template.Spec.Skills = []v1alpha3.AgentTemplateSkill{{
		Name: testArtifactName, Source: v1alpha3.ArtifactSource{Git: &v1alpha3.GitArtifact{
			URL: "https://git.example.com/skills.git", Commit: strings.Repeat("a", 40),
		}},
	}}
	input.Root.Template.Spec.Plugins = []v1alpha3.PluginBundle{{
		Source: v1alpha3.ArtifactSource{OCI: "registry.example.com/team/plugin@sha256:" + strings.Repeat("b", 64)},
		Skills: []string{"deploy"},
	}}

	revision, err := NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	var configuration claudeconfig.Config
	if err := json.Unmarshal(revision.ConfigJSON, &configuration); err != nil {
		t.Fatal(err)
	}
	if configuration.SkillResources == nil || len(configuration.SkillResources.Skills) != 1 || configuration.SkillResources.Skills[0].Name != testArtifactName ||
		len(configuration.SkillResources.Plugins) != 1 || !reflect.DeepEqual(configuration.SkillResources.Plugins[0].Skills, []string{"deploy"}) {
		t.Fatalf("compiled skills = %#v", configuration.SkillResources)
	}
	wantEgress := []string{testControllerOrigin, testAnthropicOrigin, "https://git.example.com:443", "https://registry.example.com:443"}
	if !reflect.DeepEqual(revision.EgressDestinations, wantEgress) {
		t.Fatalf("egress = %v, want %v", revision.EgressDestinations, wantEgress)
	}

	input.Root.Template.Spec.Plugins[0].Skills = []string{testArtifactName}
	if _, err := NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input); err == nil || !strings.Contains(err.Error(), "duplicate skill name") {
		t.Fatalf("duplicate skill Compile() error = %v", err)
	}
}

func TestCompileDirectWholeServerMCP(t *testing.T) {
	model := v1alpha3.ModelConfigSpec{
		Provider: v1alpha3.ModelProviderAnthropic, Model: testAnthropicModel,
		APIKeySecret: testModelSecretName, APIKeySecretKey: testAPIKeyField,
	}
	input, reader := testInput(t, model, map[string][]byte{
		testAPIKeyField: []byte("model-secret"), testMCPTokenField: []byte(credentialValue),
	})
	server := &v1alpha3.RemoteMCPServer{
		ObjectMeta: metav1.ObjectMeta{Name: "math-server", Namespace: testNamespace, UID: "mcp-uid", Generation: 3},
		Spec: v1alpha3.RemoteMCPServerSpec{
			Protocol:       v1alpha3.RemoteMCPServerProtocolStreamableHttp,
			URL:            testMCPURL,
			SseReadTimeout: &metav1.Duration{Duration: 5 * time.Minute},
			HeadersFrom: []v1alpha3.ValueRef{
				{Name: "X-Tenant", Value: testNamespace},
				{Name: "Authorization", ValueFrom: &v1alpha3.ValueSource{Type: v1alpha3.SecretValueSource, Name: testModelSecretName, Key: testMCPTokenField}},
			},
		},
		Status: v1alpha3.RemoteMCPServerStatus{ObservedGeneration: 3, DiscoveredTools: []*v1alpha3.MCPTool{
			{Name: testEchoToolName}, {Name: "add_numbers"}, {Name: "get_time"},
		}},
	}
	input.Root.Template.Spec.Tools = []v1alpha3.ToolBinding{{MCP: &v1alpha3.MCPToolBinding{
		Server: corev1.TypedLocalObjectReference{Kind: testMCPServerKind, Name: server.Name},
		Tools:  []string{"get_time", testEchoToolName, "add_numbers"},
	}}}
	input.Root.MCPTools = []translator.ResolvedMCPTool{{Binding: *input.Root.Template.Spec.Tools[0].MCP.DeepCopy(), Server: server}}

	revision, err := NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	if len(revision.Warnings) != 0 {
		t.Fatalf("MCP compatibility warnings = %v", revision.Warnings)
	}
	var configuration claudeconfig.Config
	if err := json.Unmarshal(revision.ConfigJSON, &configuration); err != nil {
		t.Fatal(err)
	}
	compiled := configuration.MCPServers["math-server"]
	if compiled.Type != "http" || compiled.URL != server.Spec.URL || compiled.Headers["X-Tenant"] != testNamespace ||
		!strings.HasPrefix(compiled.Headers["Authorization"], "${"+claudeconfig.MCPCredentialEnvPrefix) {
		t.Fatalf("compiled MCP = %#v", configuration.MCPServers)
	}
	if bytes.Contains(revision.ConfigJSON, []byte(credentialValue)) || bytes.Contains(revision.Provenance, []byte(credentialValue)) {
		t.Fatal("compiled MCP config or provenance contains credential material")
	}
	foundSecret := false
	for _, variable := range revision.Environment {
		if strings.HasPrefix(variable.Name, claudeconfig.MCPCredentialEnvPrefix) && variable.Value == translator.CredentialPlaceholder {
			foundSecret = true
		}
	}
	if !foundSecret {
		t.Fatalf("MCP credential environment missing: %#v", revision.Environment)
	}
	if !reflect.DeepEqual(revision.EgressDestinations, []string{testControllerOrigin, testAnthropicOrigin, "https://mcp.example.com:443"}) {
		t.Fatalf("egress = %v", revision.EgressDestinations)
	}
	if !bytes.Contains(revision.Provenance, []byte(`"kind":"RemoteMCPServer"`)) {
		t.Fatalf("provenance omits RemoteMCPServer: %s", revision.Provenance)
	}
}

func TestCompileMCPSelectionAndCompatibilityWarnings(t *testing.T) {
	model := v1alpha3.ModelConfigSpec{
		Provider: v1alpha3.ModelProviderAnthropic, Model: testAnthropicModel,
		APIKeySecret: testModelSecretName, APIKeySecretKey: testAPIKeyField,
	}
	input, reader := testInput(t, model, map[string][]byte{testAPIKeyField: []byte("secret")})
	server := &v1alpha3.RemoteMCPServer{
		ObjectMeta: metav1.ObjectMeta{Name: "tools", Namespace: testNamespace, Generation: 1},
		Spec:       v1alpha3.RemoteMCPServerSpec{URL: testMCPURL},
		Status: v1alpha3.RemoteMCPServerStatus{ObservedGeneration: 1, DiscoveredTools: []*v1alpha3.MCPTool{
			{Name: testFirstToolName}, {Name: testSecondToolName},
		}},
	}
	binding := v1alpha3.MCPToolBinding{Server: corev1.TypedLocalObjectReference{Kind: testMCPServerKind, Name: server.Name}}
	input.Root.MCPTools = []translator.ResolvedMCPTool{{Binding: binding, Server: server}}
	revision, err := NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input)
	if err != nil {
		t.Fatalf("omitted selection Compile() error = %v", err)
	}
	if len(revision.Warnings) != 0 {
		t.Fatalf("omitted selection warnings = %v", revision.Warnings)
	}

	input.Root.MCPTools[0].Binding.Tools = []string{testSecondToolName, testFirstToolName, testSecondToolName}
	for _, discovery := range []struct {
		name               string
		observedGeneration int64
	}{{name: "current discovery", observedGeneration: 1}, {name: "stale discovery", observedGeneration: 0}} {
		server.Status.ObservedGeneration = discovery.observedGeneration
		revision, err = NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input)
		if err != nil {
			t.Fatalf("%s selection Compile() error = %v", discovery.name, err)
		}
		if len(revision.Warnings) != 0 {
			t.Fatalf("%s: a streamable HTTP selection the harness enforces warns %v", discovery.name, revision.Warnings)
		}
		var selected claudeconfig.Config
		if err := json.Unmarshal(revision.ConfigJSON, &selected); err != nil {
			t.Fatal(err)
		}
		if got := selected.MCPServers["tools"].Tools; !slices.Equal(got, []string{testFirstToolName, testSecondToolName}) {
			t.Fatalf("%s: compiled tool selection = %v, want [one two]", discovery.name, got)
		}
	}

	server.Spec.Protocol = v1alpha3.RemoteMCPServerProtocolSse
	input.Root.MCPTools[0].Binding.Tools = []string{testFirstToolName}
	server.Status.ObservedGeneration = server.Generation
	revision, err = NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input)
	if err != nil {
		t.Fatalf("SSE partial selection Compile() error = %v", err)
	}
	if len(revision.Warnings) != 1 || !strings.Contains(revision.Warnings[0], "exposing the whole server") {
		t.Fatalf("SSE partial selection warnings = %v", revision.Warnings)
	}
	var sse claudeconfig.Config
	if err := json.Unmarshal(revision.ConfigJSON, &sse); err != nil {
		t.Fatal(err)
	}
	if got := sse.MCPServers["tools"].Tools; len(got) != 0 {
		t.Fatalf("SSE server compiled tool selection %v, which no forwarder enforces", got)
	}

	server.Status.ObservedGeneration = 0
	revision, err = NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input)
	if err != nil {
		t.Fatalf("SSE stale discovery Compile() error = %v", err)
	}
	if len(revision.Warnings) != 1 || !strings.Contains(revision.Warnings[0], "no current discovered tool set") {
		t.Fatalf("SSE stale discovery warnings = %v", revision.Warnings)
	}

	input.Root.MCPTools[0].Binding.Tools = []string{testFirstToolName, testSecondToolName}
	server.Status.ObservedGeneration = server.Generation
	revision, err = NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input)
	if err != nil {
		t.Fatalf("SSE whole-server selection Compile() error = %v", err)
	}
	if len(revision.Warnings) != 0 {
		t.Fatalf("SSE selection of every discovered tool warns %v", revision.Warnings)
	}

	server.Spec.Protocol = ""
	server.Status.ObservedGeneration = server.Generation
	input.Root.MCPTools[0].Binding.Tools = nil
	terminateOnClose := false
	server.Spec.TLS = &v1alpha3.TLSConfig{DisableVerify: true}
	server.Spec.Timeout = &metav1.Duration{Duration: time.Minute}
	server.Spec.TerminateOnClose = &terminateOnClose
	revision, err = NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input)
	if err != nil {
		t.Fatalf("unsupported MCP options Compile() error = %v", err)
	}
	if len(revision.Warnings) != 1 {
		t.Fatalf("unsupported MCP option warnings = %v", revision.Warnings)
	}
	for _, field := range []string{"custom TLS configuration", "terminateOnClose"} {
		if !strings.Contains(revision.Warnings[0], field) {
			t.Errorf("unsupported MCP option warning %q omits %q", revision.Warnings[0], field)
		}
	}
	if strings.Contains(revision.Warnings[0], "timeout") {
		t.Errorf("unsupported MCP option warning %q reports the honoured timeout", revision.Warnings[0])
	}
	var withTimeout claudeconfig.Config
	if err := json.Unmarshal(revision.ConfigJSON, &withTimeout); err != nil {
		t.Fatal(err)
	}
	if got := withTimeout.MCPServers["tools"].TimeoutMillis; got != 60000 {
		t.Fatalf("compiled MCP timeout = %dms, want 60000ms", got)
	}

	server.Spec.TLS = nil
	server.Spec.TerminateOnClose = nil
	server.Spec.Timeout = &metav1.Duration{Duration: 500 * time.Millisecond}
	revision, err = NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input)
	if err != nil {
		t.Fatalf("sub-second MCP timeout Compile() error = %v", err)
	}
	if len(revision.Warnings) != 1 || !strings.Contains(revision.Warnings[0], "timeout below 1s") {
		t.Fatalf("sub-second MCP timeout warnings = %v", revision.Warnings)
	}
	var subSecond claudeconfig.Config
	if err := json.Unmarshal(revision.ConfigJSON, &subSecond); err != nil {
		t.Fatal(err)
	}
	if got := subSecond.MCPServers["tools"].TimeoutMillis; got != 0 {
		t.Fatalf("sub-second MCP timeout compiled as %dms, want none", got)
	}

	server.Spec.Protocol = v1alpha3.RemoteMCPServerProtocol("STDIO")
	if _, err := NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input); err == nil || !strings.Contains(err.Error(), "unsupported protocol") {
		t.Fatalf("unsupported MCP protocol Compile() error = %v", err)
	}

	server.Spec.Protocol = v1alpha3.RemoteMCPServerProtocolStreamableHttp
	server.Spec.TLS = nil
	server.Spec.Timeout = nil
	server.Spec.TerminateOnClose = nil
	input.Root.MCPTools[0].Binding.Tools = []string{testFirstToolName}
	input.Root.MCPTools[0].Binding.RequireApproval = true
	revision, err = NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input)
	if err != nil {
		t.Fatalf("approval-required MCP binding Compile() error = %v", err)
	}
	var compiled claudeconfig.Config
	if err := json.Unmarshal(revision.ConfigJSON, &compiled); err != nil {
		t.Fatal(err)
	}
	if !compiled.MCPServers["tools"].RequireApproval {
		t.Fatalf("approval-required MCP server = %#v", compiled.MCPServers["tools"])
	}
	if len(revision.Warnings) != 0 || !slices.Equal(compiled.MCPServers["tools"].Tools, []string{testFirstToolName}) {
		t.Fatalf("approval-required partial selection = %v, warnings %v", compiled.MCPServers["tools"].Tools, revision.Warnings)
	}
}

func TestCompileLocalSharedAgent(t *testing.T) {
	modelSpec := v1alpha3.ModelConfigSpec{
		Provider: v1alpha3.ModelProviderAnthropic, Model: testRootModelName,
		APIKeySecret: testModelSecretName, APIKeySecretKey: testAPIKeyField,
		Anthropic: &v1alpha3.AnthropicConfig{BaseURL: testHTTPSGatewayURL},
	}
	input, reader := testInput(t, modelSpec, map[string][]byte{testAPIKeyField: []byte("secret")})
	childModelSpec := modelSpec
	childModelSpec.Model = "claude-specialist"
	child := &translator.AgentInput{
		Template: &translator.TemplateConfiguration{
			Name: "specialist-template", Namespace: testNamespace, Source: &metav1.ObjectMeta{Name: "specialist-template", Namespace: testNamespace, UID: "child-template-uid"},
			Spec: v1alpha3.AgentTemplateSpec{
				ModelConfig: &corev1.LocalObjectReference{Name: testChildModelName},
				Description: "template description", SystemPrompt: testSpecialistPrompt,
			},
		},
		ResolvedModelConfig: &translator.ResolvedModelConfig{Config: &v1alpha3.ModelConfig{
			ObjectMeta: metav1.ObjectMeta{Name: testChildModelName, Namespace: testNamespace, UID: "child-model-uid"},
			Spec:       childModelSpec,
		}},
		Instruction: "Return the specialist marker.",
	}
	input.Root.Template.Spec.Tools = []v1alpha3.ToolBinding{{SubAgent: &v1alpha3.SubAgentToolBinding{
		Name: testSpecialistName, Description: testSpecialistDescription,
		TemplateRef: &corev1.LocalObjectReference{Name: child.Template.Name},
	}}}
	input.Root.Shared = []translator.AgentInputBinding{{
		Name: testSpecialistName, Description: testSpecialistDescription, Agent: child,
	}}

	revision, err := NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	var configuration claudeconfig.Config
	if err := json.Unmarshal(revision.ConfigJSON, &configuration); err != nil {
		t.Fatal(err)
	}
	want := claudeconfig.Agent{
		Description: testSpecialistDescription, Prompt: "Return the specialist marker.", Model: "claude-specialist",
	}
	if !reflect.DeepEqual(configuration.Agents, map[string]claudeconfig.Agent{testSpecialistName: want}) {
		t.Fatalf("compiled agents = %#v, want specialist %#v", configuration.Agents, want)
	}
	for _, identity := range []string{`"name":"specialist-template"`, `"name":"child-model"`} {
		if !bytes.Contains(revision.Provenance, []byte(identity)) {
			t.Fatalf("provenance %s does not contain %s", revision.Provenance, identity)
		}
	}
}

func TestCompileRejectsUnsupportedLocalAgentConfiguration(t *testing.T) {
	modelSpec := v1alpha3.ModelConfigSpec{
		Provider: v1alpha3.ModelProviderAnthropic, Model: testRootModelName,
		APIKeySecret: testModelSecretName, APIKeySecretKey: testAPIKeyField,
	}
	tests := []struct {
		name   string
		mutate func(*translator.AgentInputBinding)
		want   string
	}{
		{name: "provider configuration", mutate: func(binding *translator.AgentInputBinding) {
			binding.Agent.ResolvedModelConfig.Config.Spec.APIKeySecret = "different-auth"
		}, want: "root agent's provider"},
		{name: "nested tools", mutate: func(binding *translator.AgentInputBinding) {
			binding.Agent.Template.Spec.Tools = []v1alpha3.ToolBinding{{MCP: &v1alpha3.MCPToolBinding{}}}
		}, want: "cannot contain MCP or nested agent tools"},
		{name: "plugins", mutate: func(binding *translator.AgentInputBinding) {
			binding.Agent.Template.Spec.Plugins = []v1alpha3.PluginBundle{{}}
		}, want: "cannot contain plugins"},
		{name: "invalid binding name", mutate: func(binding *translator.AgentInputBinding) {
			binding.Name = "not valid"
		}, want: "invalid compiled Claude configuration"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input, reader := testInput(t, modelSpec, map[string][]byte{testAPIKeyField: []byte("secret")})
			childSpec := modelSpec
			childSpec.Model = "claude-child"
			binding := translator.AgentInputBinding{
				Name: testSpecialistName, Description: testSpecialistDescription,
				Agent: &translator.AgentInput{
					Template: &translator.TemplateConfiguration{
						Name: testChildAgentName, Namespace: testNamespace, Source: &metav1.ObjectMeta{Name: testChildAgentName, Namespace: testNamespace},
						Spec: v1alpha3.AgentTemplateSpec{ModelConfig: &corev1.LocalObjectReference{Name: testChildModelName}},
					},
					ResolvedModelConfig: &translator.ResolvedModelConfig{Config: &v1alpha3.ModelConfig{ObjectMeta: metav1.ObjectMeta{Name: testChildModelName, Namespace: testNamespace}, Spec: childSpec}},
					Instruction:         testSpecialistPrompt,
				},
			}
			tt.mutate(&binding)
			input.Root.Shared = []translator.AgentInputBinding{binding}
			_, err := NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Compile() error = %v, want containing %q", err, tt.want)
			}
		})
	}
}

func TestCompileLocalAgentSkills(t *testing.T) {
	modelSpec := v1alpha3.ModelConfigSpec{
		Provider: v1alpha3.ModelProviderAnthropic, Model: testRootModelName,
		APIKeySecret: testModelSecretName, APIKeySecretKey: testAPIKeyField,
	}
	input, reader := testInput(t, modelSpec, map[string][]byte{testAPIKeyField: []byte("secret")})
	childSpec := modelSpec
	childSpec.Model = "claude-child"
	review := v1alpha3.AgentTemplateSkill{Name: testArtifactName, Source: v1alpha3.ArtifactSource{OCI: "registry.example.com/skills@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Path: testArtifactName}}
	input.Root.Shared = []translator.AgentInputBinding{{
		Name: testSpecialistName, Description: testSpecialistDescription,
		Agent: &translator.AgentInput{
			Template: &translator.TemplateConfiguration{
				Name: testChildAgentName, Namespace: testNamespace, Source: &metav1.ObjectMeta{Name: testChildAgentName, Namespace: testNamespace},
				Spec: v1alpha3.AgentTemplateSpec{ModelConfig: &corev1.LocalObjectReference{Name: testChildModelName}, Skills: []v1alpha3.AgentTemplateSkill{review}},
			},
			ResolvedModelConfig: &translator.ResolvedModelConfig{Config: &v1alpha3.ModelConfig{ObjectMeta: metav1.ObjectMeta{Name: testChildModelName, Namespace: testNamespace}, Spec: childSpec}},
			Instruction:         testSpecialistPrompt,
		},
	}}
	revision, err := NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input)
	require.NoError(t, err)
	configuration, err := claudeconfig.Parse(revision.ConfigJSON)
	require.NoError(t, err)
	require.Equal(t, []string{testArtifactName}, configuration.Agents[testSpecialistName].Skills)
	require.NotNil(t, configuration.SkillResources)
	require.Len(t, configuration.SkillResources.Skills, 1)
	require.Equal(t, testArtifactName, configuration.SkillResources.Skills[0].Name)
	require.Contains(t, revision.EgressDestinations, "https://registry.example.com:443")
	agents, err := configuration.AgentsJSON()
	require.NoError(t, err)
	require.Contains(t, agents, `"skills":["review"]`)
}

func testInput(t *testing.T, modelSpec v1alpha3.ModelConfigSpec, secretData map[string][]byte) (*translator.HarnessInput, translator.Collections) {
	t.Helper()
	harness := &translator.HarnessConfiguration{Name: testClaudeModel, Namespace: testNamespace, Source: &metav1.ObjectMeta{Name: testClaudeModel, Namespace: testNamespace, UID: "harness-uid"}, Spec: v1alpha3.HarnessSpec{
		Claude: &v1alpha3.ClaudeHarness{}, Workload: v1alpha3.HarnessWorkload{Image: "example.com/claude@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
		Substrate: v1alpha3.RuntimeSubstratePolicy{WorkerPoolRef: corev1.LocalObjectReference{Name: "default"}, SnapshotPolicy: v1alpha3.RuntimeSnapshotPolicy{Location: "snapshots"}},
	}}
	template := &translator.TemplateConfiguration{Name: testAssistantName, Namespace: testNamespace, Source: &metav1.ObjectMeta{Name: testAssistantName, Namespace: testNamespace, UID: "template-uid"}, Spec: v1alpha3.AgentTemplateSpec{
		ModelConfig: &corev1.LocalObjectReference{Name: "model"}, Description: testAssistantName, SystemPrompt: testSystemPrompt,
	}}
	model := &v1alpha3.ModelConfig{ObjectMeta: metav1.ObjectMeta{Name: "model", Namespace: testNamespace, UID: "model-uid"}, Spec: modelSpec}
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: testModelSecretName, Namespace: testNamespace, UID: "secret-uid"}, Data: secretData}
	mock := krttest.NewMock(t, []any{secret})
	collections := translator.Collections{
		Secrets:    krttest.GetMockCollection[*corev1.Secret](mock),
		ConfigMaps: krttest.GetMockCollection[*corev1.ConfigMap](mock),
	}
	return &translator.HarnessInput{AgentName: testRunnableAgentName, Harness: harness, Root: &translator.AgentInput{Template: template, ResolvedModelConfig: &translator.ResolvedModelConfig{Config: model}, Instruction: testSystemPrompt}}, collections
}

func TestCompileRuntimeTelemetry(t *testing.T) {
	t.Setenv(testTracesExporterEnv, testOTLPExporter)
	t.Setenv(testTracesEndpointEnv, testCollectorOrigin)
	model := v1alpha3.ModelConfigSpec{
		Provider: v1alpha3.ModelProviderAnthropic, Model: testAnthropicModel,
		APIKeySecret: testModelSecretName, APIKeySecretKey: testAPIKeyField,
	}
	input, reader := testInput(t, model, map[string][]byte{testAPIKeyField: []byte("secret")})
	input.Harness.Name = "fast"

	t.Setenv("OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT", "NO_CONTENT")
	revision, err := NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	config, err := claudeconfig.Parse(revision.ConfigJSON)
	if err != nil {
		t.Fatal(err)
	}
	// Changing the Harness name must not change the Agent runtime identity.
	want := tracing.RuntimeTelemetry{
		Runtime: tracing.RuntimeClaude, AgentName: testRunnableAgentName, AgentNamespace: testNamespace,
		Provider: "anthropic", Model: testAnthropicModel,
	}
	if config.RuntimeTelemetry != want {
		t.Fatalf("runtime telemetry = %#v, want %#v", config.RuntimeTelemetry, want)
	}
	if config.RuntimeTelemetry.CaptureLimit() != 0 {
		t.Fatal("content capture is not disabled by default")
	}

	t.Setenv("OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT", "SPAN_ONLY")
	t.Setenv("KAGENT_OTEL_MAX_CAPTURE_BYTES", "4096")
	captured, err := NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	capturedConfig, err := claudeconfig.Parse(captured.ConfigJSON)
	if err != nil {
		t.Fatal(err)
	}
	if !capturedConfig.RuntimeTelemetry.CaptureContent || capturedConfig.RuntimeTelemetry.CaptureLimit() != 4096 {
		t.Fatalf("captured runtime telemetry = %#v", capturedConfig.RuntimeTelemetry)
	}
	// A telemetry change lives only in the compiled configuration, which the
	// revision digest covers. Provenance records Kubernetes inputs, none of
	// which changed.
	if !bytes.Equal(revision.Provenance, captured.Provenance) {
		t.Fatal("changing the capture policy changed revision provenance")
	}
	before, err := revision.Digest()
	if err != nil {
		t.Fatal(err)
	}
	after, err := captured.Digest()
	if err != nil {
		t.Fatal(err)
	}
	if before == after {
		t.Fatal("changing the capture policy did not change the revision digest")
	}
}

func TestCompileRejectsAnUnusableCaptureBudget(t *testing.T) {
	t.Setenv("KAGENT_OTEL_MAX_CAPTURE_BYTES", "-1")
	config, warnings := translator.TelemetryConfigFromProcess()
	if len(warnings) != 1 {
		t.Fatalf("warnings = %v, want one", warnings)
	}
	if config.MaxCaptureBytes != 0 {
		t.Fatalf("MaxCaptureBytes = %d, want the shared default", config.MaxCaptureBytes)
	}
}

func TestCompiledTelemetryFitsTheActorEnvironmentBudget(t *testing.T) {
	for name, value := range map[string]string{
		testTracesExporterEnv: testOTLPExporter, testMetricsExporterEnv: testOTLPExporter, testLogsExporterEnv: testOTLPExporter,
		"OTEL_EXPORTER_OTLP_ENDPOINT": testCollectorOrigin, "OTEL_EXPORTER_OTLP_TIMEOUT": "10000",
		testTracesEndpointEnv: "http://traces:4317", "OTEL_EXPORTER_OTLP_TRACES_PROTOCOL": "grpc",
		"OTEL_EXPORTER_OTLP_LOGS_ENDPOINT": "http://logs:4318/v1/logs", "OTEL_EXPORTER_OTLP_LOGS_PROTOCOL": "http/protobuf",
		"OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT": "SPAN_ONLY", "KAGENT_OTEL_CAPTURE_RAW_API_BODIES": "true",
		"KAGENT_OTEL_RESOURCE_ATTRIBUTES": "deployment.environment.name=prod",
	} {
		t.Setenv(name, value)
	}
	model := v1alpha3.ModelConfigSpec{
		Provider: v1alpha3.ModelProviderAnthropic, Model: testAnthropicModel,
		APIKeySecret: testModelSecretName, APIKeySecretKey: testAPIKeyField,
	}
	input, reader := testInput(t, model, map[string][]byte{testAPIKeyField: []byte("secret"), testMCPTokenField: []byte(credentialValue)})
	server := &v1alpha3.RemoteMCPServer{
		ObjectMeta: metav1.ObjectMeta{Name: "math-server", Namespace: testNamespace, UID: "mcp-uid", Generation: 1},
		Spec: v1alpha3.RemoteMCPServerSpec{
			Protocol: v1alpha3.RemoteMCPServerProtocolStreamableHttp, URL: testMCPURL,
			HeadersFrom: []v1alpha3.ValueRef{{Name: "Authorization", ValueFrom: &v1alpha3.ValueSource{Type: v1alpha3.SecretValueSource, Name: testModelSecretName, Key: testMCPTokenField}}},
		},
		Status: v1alpha3.RemoteMCPServerStatus{ObservedGeneration: 1, DiscoveredTools: []*v1alpha3.MCPTool{{Name: testEchoToolName}}},
	}
	input.Root.Template.Spec.Tools = []v1alpha3.ToolBinding{{MCP: &v1alpha3.MCPToolBinding{
		Server: corev1.TypedLocalObjectReference{Kind: testMCPServerKind, Name: server.Name}, Tools: []string{testEchoToolName},
	}}}
	input.Root.MCPTools = []translator.ResolvedMCPTool{{Binding: *input.Root.Template.Spec.Tools[0].MCP.DeepCopy(), Server: server}}

	revision, err := NewCompiler(krt.TestingDummyContext{}, reader).Compile(t.Context(), input)
	if err != nil {
		t.Fatal(err)
	}
	revisionID, err := revision.Digest()
	if err != nil {
		t.Fatal(err)
	}
	template, err := substrate.ActorTemplateForRevision(&revision.Revision, revisionID)
	if err != nil {
		t.Fatalf("worst-case Claude actor does not fit Substrate: %v", err)
	}
	t.Logf("worst-case Claude actor uses %d of 32 environment variables", len(template.GetContainers()[0].GetEnv()))
}

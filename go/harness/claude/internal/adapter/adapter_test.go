package adapter

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kagent-dev/kagent/go/api/agentplugin"
	"github.com/kagent-dev/kagent/go/core/pkg/env"
	"github.com/kagent-dev/kagent/go/harness/claude/config"
	"github.com/kagent-dev/kagent/go/harness/runtime"
	"github.com/kagent-dev/kagent/go/pkg/tracing"
)

func TestNewMaterializesDurableDirectories(t *testing.T) {
	durableDir := filepath.Join(t.TempDir(), "data")
	ephemeralDir := filepath.Join(t.TempDir(), "credentials")
	workspace := filepath.Join(durableDir, "workspace")
	runner, err := New(context.Background(), Input{
		ConfigJSON: []byte(`{"version":6,"claude_executable":"claude","expected_claude_version":"2.1.285","strict_version":true,"max_event_bytes":100,"max_stderr_bytes":100,"interrupt_grace_millis":100}`),
		Workspace:  workspace,
		DurableDir: durableDir, EphemeralDir: ephemeralDir,
		Environment: []string{"PATH=/bin", "CLAUDE_CONFIG_DIR=/wrong", "DISABLE_UPDATES=0"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if runner == nil {
		t.Fatal("New() returned a nil runner")
	}
	for _, path := range []string{workspace, filepath.Join(durableDir, "claude")} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o700 {
			t.Errorf("%s permissions = %o, want 700", path, info.Mode().Perm())
		}
	}
}

func TestNativeProcessRetriesAreOptIn(t *testing.T) {
	for _, test := range []struct {
		name        string
		environment []string
		want        string
	}{
		{name: "unset", want: "unset"},
		{name: "empty", environment: []string{env.TestClaudeDisableRetries + "="}, want: "unset"},
		{name: "false", environment: []string{env.TestClaudeDisableRetries + "=false"}, want: "unset"},
		{name: "true", environment: []string{env.TestClaudeDisableRetries + "=true"}, want: "0"},
		{name: "preserve native setting", environment: []string{config.MaxRetriesEnvName + "=10"}, want: "10"},
		{name: "override native setting", environment: []string{env.TestClaudeDisableRetries + "=true", config.MaxRetriesEnvName + "=10"}, want: "0"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			executable := filepath.Join(dir, "claude")
			script := fmt.Sprintf("#!/bin/sh\n[ \"${CLAUDE_CODE_MAX_RETRIES-unset}\" = %s ] || exit 42\necho %s\n", test.want, config.PinnedClaudeVersion)
			if err := os.WriteFile(executable, []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			cfg := config.Production("claude-test", "help")
			cfg.ClaudeExecutable = executable
			raw, err := json.Marshal(cfg)
			if err != nil {
				t.Fatal(err)
			}
			runner, err := New(t.Context(), Input{
				ConfigJSON: raw, Workspace: filepath.Join(dir, "workspace"),
				DurableDir: filepath.Join(dir, "data"), EphemeralDir: filepath.Join(dir, "ephemeral"), Environment: test.environment,
			})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = runner.Close() })
			if err := runner.Validate(t.Context()); err != nil {
				t.Fatalf("native process did not receive the expected retry setting: %v", err)
			}
		})
	}
}

func TestToolSearchHasAThresholdBehindACustomBaseURL(t *testing.T) {
	baseURL := config.AnthropicBaseURLEnvName + "=https://gateway.example.com"
	for _, test := range []struct {
		name        string
		environment []string
		want        string
	}{
		{name: "provider endpoint", want: "unset"},
		{name: "custom base URL", environment: []string{baseURL}, want: "auto"},
		{name: "Harness sets it", environment: []string{baseURL, config.ToolSearchEnvName + "=true"}, want: "true"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			executable := filepath.Join(dir, "claude")
			script := fmt.Sprintf("#!/bin/sh\n[ \"${%s-unset}\" = %s ] || exit 42\necho %s\n", config.ToolSearchEnvName, test.want, config.PinnedClaudeVersion)
			require.NoError(t, os.WriteFile(executable, []byte(script), 0o700))
			cfg := config.Production("claude-test", "help")
			cfg.ClaudeExecutable = executable
			raw, err := json.Marshal(cfg)
			require.NoError(t, err)
			runner, err := New(t.Context(), Input{
				ConfigJSON: raw, Workspace: filepath.Join(dir, "workspace"),
				DurableDir: filepath.Join(dir, "data"), EphemeralDir: filepath.Join(dir, "ephemeral"), Environment: test.environment,
			})
			require.NoError(t, err)
			t.Cleanup(func() { _ = runner.Close() })
			require.NoError(t, runner.Validate(t.Context()), "Claude Code did not receive the expected tool search setting")
		})
	}
}

func TestNewMaterializesSkillsAndMCPConfig(t *testing.T) {
	durableDir := filepath.Join(t.TempDir(), "data")
	skillRoot := filepath.Join(durableDir, "generated", "claude")
	const sourceJSON = `{"git":{"url":"https://unavailable.invalid/review","commit":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","authenticated":true}}`
	var source agentplugin.Source
	require.NoError(t, json.Unmarshal([]byte(sourceJSON), &source))
	packageRoot := filepath.Join(durableDir, "generated", "packages", fmt.Sprintf("source-%x", sha256.Sum256([]byte(sourceJSON))))
	require.NoError(t, os.MkdirAll(packageRoot, 0o755))
	if err := os.WriteFile(filepath.Join(packageRoot, "SKILL.md"), []byte("# Review"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := config.Production("claude-test", "help")
	cfg.StrictVersion = false
	cfg.SkillResources = &agentplugin.Resources{Skills: []agentplugin.Skill{{
		Name: "review", Source: source,
	}}}
	cfg.MCPServers = map[string]config.MCPServer{"tools": {Type: "http", URL: "https://mcp.example.com/mcp"}}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ephemeralDir := filepath.Join(t.TempDir(), "generated")
	runner, err := New(context.Background(), Input{
		ConfigJSON: raw, Workspace: filepath.Join(durableDir, "workspace"), DurableDir: durableDir,
		EphemeralDir: ephemeralDir, Environment: []string{"PATH=/bin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		filepath.Join(skillRoot, ".claude", "skills", "review", "SKILL.md"): "# Review",
		filepath.Join(skillRoot, ".claude-plugin", "plugin.json"):           `{"name":"kagent-skills","skills":"./.claude/skills/"}`,
	} {
		contents, err := os.ReadFile(path)
		if err != nil || string(contents) != want {
			t.Fatalf("%s = %q, %v; want %q", path, contents, err, want)
		}
	}
	defer runner.Close()
	rawMCP, err := os.ReadFile(filepath.Join(ephemeralDir, "mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	var mcpConfig struct {
		Servers map[string]config.MCPServer `json:"mcpServers"`
	}
	if err := json.Unmarshal(rawMCP, &mcpConfig); err != nil {
		t.Fatal(err)
	}
	if len(mcpConfig.Servers) != 2 || mcpConfig.Servers["tools"].URL != "https://mcp.example.com/mcp" || mcpConfig.Servers[approvalMCPServerName].URL == "" {
		t.Fatalf("invalid MCP configuration")
	}
	if args := strings.Join(runner.Args(runtime.Turn{Prompt: "test"}), "\n"); !strings.Contains(args, "--plugin-dir\n"+skillRoot) {
		t.Fatalf("arguments do not expose materialized skills: %s", args)
	}
}

func TestNewMaterializesApprovalSettings(t *testing.T) {
	durableDir := filepath.Join(t.TempDir(), "data")
	ephemeralDir := filepath.Join(t.TempDir(), "generated")
	cfg := config.Production("claude-test", "help")
	cfg.StrictVersion = false
	cfg.MCPServers = map[string]config.MCPServer{
		"protected": {Type: "http", URL: "https://mcp.example.com/write", RequireApproval: true},
		"readonly":  {Type: "http", URL: "https://mcp.example.com/read"},
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	runner, err := New(context.Background(), Input{
		ConfigJSON: raw, Workspace: filepath.Join(durableDir, "workspace"), DurableDir: durableDir,
		EphemeralDir: ephemeralDir, Environment: []string{"PATH=/bin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runner.Close() })
	settings, err := os.ReadFile(filepath.Join(ephemeralDir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var approvalSettings struct {
		Permissions struct {
			Ask []string `json:"ask"`
		} `json:"permissions"`
		Hooks struct {
			PreToolUse []struct {
				Matcher string `json:"matcher"`
			} `json:"PreToolUse"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(settings, &approvalSettings); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(approvalSettings.Permissions.Ask, []string{"AskUserQuestion", "mcp__protected__*"}) || len(approvalSettings.Hooks.PreToolUse) != 1 || approvalSettings.Hooks.PreToolUse[0].Matcher != "*" {
		t.Fatalf("invalid durable approval settings: %s", settings)
	}

	mcpConfig, err := os.ReadFile(filepath.Join(ephemeralDir, "mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	var materialized struct {
		Servers map[string]struct {
			Type    string            `json:"type"`
			URL     string            `json:"url"`
			Headers map[string]string `json:"headers"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(mcpConfig, &materialized); err != nil {
		t.Fatal(err)
	}
	approvalServer := materialized.Servers[approvalMCPServerName]
	if approvalServer.Type != "http" || !strings.HasPrefix(approvalServer.URL, "http://127.0.0.1:") ||
		!strings.HasPrefix(approvalServer.Headers["Authorization"], "Bearer ") {
		t.Fatalf("private approval MCP server = %#v", approvalServer)
	}
	if len(materialized.Servers) != 3 {
		t.Fatalf("materialized MCP servers = %#v", materialized.Servers)
	}
	args := strings.Join(runner.Args(runtime.Turn{Prompt: "test"}), "\n")
	for _, required := range []string{
		"--setting-sources\n\n",
		"--settings\n" + filepath.Join(ephemeralDir, "settings.json"),
		"--dangerously-skip-permissions",
		"--permission-prompt-tool\nmcp__" + approvalMCPServerName + "__approve",
	} {
		if !strings.Contains(args, required) {
			t.Fatalf("approval arguments do not contain %q: %s", required, args)
		}
	}
	for _, forbidden := range []string{"--bare", "--permission-mode", "dontAsk"} {
		if strings.Contains(args, forbidden) {
			t.Fatalf("approval arguments contain %q: %s", forbidden, args)
		}
	}
}

func TestNewRejectsInvalidInput(t *testing.T) {
	input := Input{ConfigJSON: []byte(`{}`), Workspace: "relative", DurableDir: "relative", EphemeralDir: "relative"}
	if _, err := New(context.Background(), input); err == nil {
		t.Fatal("New() accepted invalid input")
	}
}

func TestMaterializeGoogleCredentials(t *testing.T) {
	dir := t.TempDir()
	raw := `{"type":"service_account","project_id":"test"}`
	environment, err := materializeGoogleCredentials([]string{"A=1", config.GoogleCredentialsJSONEnvName + "=" + raw}, dir)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "google-credentials.json")
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(contents) != raw {
		t.Fatalf("credentials = %q", contents)
	}
	if len(environment) != 2 || environment[0] != "A=1" || environment[1] != config.GoogleApplicationCredentialsEnvName+"="+path {
		t.Fatalf("environment = %v", environment)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("credential permissions = %v, %v", info, err)
	}
}

func TestSetEnvironmentOverridesExistingValue(t *testing.T) {
	got := setEnvironment([]string{"A=1", "A=2", "B=3"}, "A", "4")
	want := []string{"B=3", "A=4"}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("setEnvironment() = %v, want %v", got, want)
	}
}

func TestNativeTelemetryEnvironmentFollowsExportedSignals(t *testing.T) {
	for name, test := range map[string]struct {
		environment []string
		capture     bool
		want        []string
		absent      []string
	}{
		"off": {
			environment: []string{"OTEL_TRACES_EXPORTER=none", "OTEL_METRICS_EXPORTER=none", "OTEL_LOGS_EXPORTER=none"},
			capture:     true,
			absent:      []string{"CLAUDE_CODE_ENABLE_TELEMETRY", "OTEL_LOG_USER_PROMPTS"},
		},
		"traces without capture": {
			environment: []string{"OTEL_TRACES_EXPORTER=otlp", "OTEL_LOGS_EXPORTER=none"},
			want:        []string{"CLAUDE_CODE_ENABLE_TELEMETRY", "CLAUDE_CODE_ENHANCED_TELEMETRY_BETA"},
			absent:      []string{"OTEL_LOG_USER_PROMPTS", "OTEL_LOG_TOOL_CONTENT"},
		},
		"traces with capture": {
			environment: []string{"OTEL_TRACES_EXPORTER=otlp", "OTEL_LOGS_EXPORTER=none"},
			capture:     true,
			want:        []string{"OTEL_LOG_USER_PROMPTS", "OTEL_LOG_TOOL_DETAILS", "OTEL_LOG_TOOL_CONTENT"},
			absent:      []string{"OTEL_LOG_ASSISTANT_RESPONSES"},
		},
		"logs with capture": {
			environment: []string{"OTEL_TRACES_EXPORTER=none", "OTEL_LOGS_EXPORTER=otlp"},
			capture:     true,
			want:        []string{"OTEL_LOG_USER_PROMPTS", "OTEL_LOG_TOOL_DETAILS", "OTEL_LOG_ASSISTANT_RESPONSES"},
			absent:      []string{"OTEL_LOG_TOOL_CONTENT"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, enabled := nativeTelemetryEnvironment(test.environment, tracing.RuntimeTelemetry{CaptureContent: test.capture})
			if enabled != slices.Contains(got, "CLAUDE_CODE_ENABLE_TELEMETRY=1") {
				t.Errorf("enabled = %t for %v", enabled, got)
			}
			for _, flag := range test.want {
				if !slices.Contains(got, flag+"=1") {
					t.Errorf("%s missing from %v", flag, got)
				}
			}
			for _, flag := range test.absent {
				if slices.Contains(got, flag+"=1") {
					t.Errorf("%s set in %v", flag, got)
				}
			}
		})
	}
}

func TestLargeSystemPromptIsDeliveredThroughFile(t *testing.T) {
	// Given instructions larger than Linux's per-argument limit, when the
	// adapter prepares a turn, assert that the CLI receives a private file
	// containing the complete prompt instead of the prompt text in argv.
	prompt := strings.Repeat("Helpful context. ", 8000) + "bootstrap-large-prompt-end"
	cfg := config.Config{Version: config.Version, ClaudeExecutable: "claude", AppendSystemPrompt: prompt, MaxEventBytes: 4096, MaxStderrBytes: 1024, InterruptGraceMillis: 100}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	runner, err := New(t.Context(), Input{ConfigJSON: raw, Workspace: filepath.Join(directory, "workspace"), DurableDir: filepath.Join(directory, "data"), EphemeralDir: filepath.Join(directory, "ephemeral")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := runner.Close(); err != nil {
			t.Error(err)
		}
	})
	args := runner.Args(runtime.Turn{Prompt: "What is 2+2?"})
	index := slices.Index(args, "--append-system-prompt-file")
	if index < 0 || index+1 >= len(args) {
		t.Fatalf("missing prompt file argument: %v", args)
	}
	content, err := os.ReadFile(args[index+1])
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != prompt {
		t.Fatal("system prompt file lost compiled instructions")
	}
	info, err := os.Stat(args[index+1])
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("prompt permissions = %o", info.Mode().Perm())
	}
	if slices.Contains(args, prompt) || slices.Contains(args, "--append-system-prompt") {
		t.Fatal("system prompt is still passed inline")
	}
}

func TestNewFrontsTheServersWithAToolSelection(t *testing.T) {
	durableDir := filepath.Join(t.TempDir(), "data")
	ephemeralDir := filepath.Join(t.TempDir(), "generated")
	cfg := config.Production("claude-test", "help")
	cfg.StrictVersion = false
	cfg.MCPServers = map[string]config.MCPServer{
		"tools":     {Type: "http", URL: "https://tools.example.com/mcp", Headers: map[string]string{"X-Toolset": "preset:read-only"}, RequireApproval: true, Tools: []string{"read"}},
		"knowledge": {Type: "http", URL: "https://mcp.example.com/read", Headers: map[string]string{"X-Api-Key": "${KAGENT_CLAUDE_MCP_CREDENTIAL_ABC}"}},
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	runner, err := New(t.Context(), Input{
		ConfigJSON: raw, Workspace: filepath.Join(durableDir, "workspace"), DurableDir: durableDir,
		EphemeralDir: ephemeralDir, Environment: []string{"PATH=/bin"},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = runner.Close() })
	contents, err := os.ReadFile(filepath.Join(ephemeralDir, "mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	var written struct {
		Servers map[string]struct {
			Type    string            `json:"type"`
			URL     string            `json:"url"`
			Headers map[string]string `json:"headers"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(contents, &written); err != nil {
		t.Fatal(err)
	}
	tools := written.Servers["tools"]
	if tools.Type != "http" || !strings.HasPrefix(tools.URL, "http://127.0.0.1:") || len(tools.Headers) != 1 || !strings.HasPrefix(tools.Headers["Authorization"], "Bearer ") {
		t.Errorf("tools = %+v, want a loopback endpoint with only the loopback token", tools)
	}
	for _, leaked := range []string{"tools.example.com", "X-Toolset"} {
		if strings.Contains(string(contents), leaked) {
			t.Errorf("mcp.json carries fronted server detail %q: %s", leaked, contents)
		}
	}
	if knowledge := written.Servers["knowledge"]; knowledge.URL != "https://mcp.example.com/read" || knowledge.Headers["X-Api-Key"] != "${KAGENT_CLAUDE_MCP_CREDENTIAL_ABC}" {
		t.Errorf("knowledge = %+v, want the server Claude reaches directly", knowledge)
	}
	if args := strings.Join(runner.Args(runtime.Turn{Prompt: "test"}), "\n"); !strings.Contains(args, "--permission-prompt-tool\nmcp__kagent_hitl__approve\n") {
		t.Fatalf("the approval bridge is lost behind the forwarder: %s", args)
	}
}

func TestNewRefusesToFrontAnSSEServer(t *testing.T) {
	durableDir := filepath.Join(t.TempDir(), "data")
	cfg := config.Production("claude-test", "help")
	cfg.StrictVersion = false
	cfg.MCPServers = map[string]config.MCPServer{"legacy": {Type: "sse", URL: "https://mcp.example.com/sse", Tools: []string{"read"}}}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	_, err = New(t.Context(), Input{
		ConfigJSON: raw, Workspace: filepath.Join(durableDir, "workspace"), DurableDir: durableDir,
		EphemeralDir: filepath.Join(t.TempDir(), "generated"),
	})
	if err == nil || !strings.Contains(err.Error(), "streamable HTTP") {
		t.Fatalf("New() error = %v, want the SSE refusal", err)
	}
}

func TestSelectedServerKeepsItsOwnAuthorization(t *testing.T) {
	authorization := make(chan string, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		authorization <- request.Header.Get("Authorization")
		response.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(upstream.Close)
	cfg := config.Production("claude-test", "help")
	cfg.MCPServers = map[string]config.MCPServer{
		"selected": {Type: "http", URL: upstream.URL, Tools: []string{"read"}, Headers: map[string]string{
			"Authorization": "${KAGENT_CLAUDE_MCP_CREDENTIAL_TEST}",
		}},
	}
	_, err := frontMCPServers(&cfg, nil)
	require.ErrorContains(t, err, "KAGENT_CLAUDE_MCP_CREDENTIAL_TEST")
	forwarder, err := frontMCPServers(&cfg, []string{"KAGENT_CLAUDE_MCP_CREDENTIAL_TEST=gateway-placeholder"})
	require.NoError(t, err)
	t.Cleanup(func() { _ = forwarder.Close() })
	server := cfg.MCPServers["selected"]
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL,
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"read"}}`))
	require.NoError(t, err)
	request.Header.Set("Authorization", server.Headers["Authorization"])
	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	require.Equal(t, http.StatusAccepted, response.StatusCode)
	require.Equal(t, "gateway-placeholder", <-authorization)
}

func TestFrontedServerKeepsServerSettings(t *testing.T) {
	cfg := config.Production("claude-test", "help")
	cfg.MCPServers = map[string]config.MCPServer{"tools": {
		Type: "http", URL: "https://mcp.example.com/mcp", RequireApproval: true, TimeoutMillis: 180000, Tools: []string{"read"},
	}}
	forwarder, err := frontMCPServers(&cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = forwarder.Close() })

	fronted := cfg.MCPServers["tools"]
	if fronted.URL != forwarder.URL("tools") || !fronted.RequireApproval || fronted.TimeoutMillis != 180000 {
		t.Fatalf("fronted = %+v, want the loopback URL with the approval and timeout kept", fronted)
	}
}

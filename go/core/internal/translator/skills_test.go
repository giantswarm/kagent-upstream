package translator_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	runtimeconfig "github.com/kagent-dev/kagent/go/adk/pkg/config"
	"github.com/kagent-dev/kagent/go/api/agentplugin"
	"github.com/kagent-dev/kagent/go/api/bootstrap"
	configv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/config/v1"
	"github.com/kagent-dev/kagent/go/api/v1alpha3"
	"github.com/kagent-dev/kagent/go/core/internal/egress"
	"github.com/kagent-dev/kagent/go/core/internal/substrate"
	"github.com/kagent-dev/kagent/go/core/internal/translator"
	claudeconfig "github.com/kagent-dev/kagent/go/harness/claude/config"
	codexconfig "github.com/kagent-dev/kagent/go/harness/codex/config"
)

func TestCompileSkillImageVolumes(t *testing.T) {
	const image = "registry.example.com/skills@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	for _, kind := range []translator.HarnessType{translator.HarnessTypeKagent, translator.HarnessTypeCodex, translator.HarnessTypeClaude, translator.HarnessTypeBYO} {
		t.Run(string(kind), func(t *testing.T) {
			harness := &v1alpha3.Harness{ObjectMeta: metav1.ObjectMeta{Name: "runtime", Namespace: "test"}, Spec: v1alpha3.HarnessSpec{
				Workload:  v1alpha3.HarnessWorkload{Image: new(image), Command: []string{"/agent"}},
				Substrate: v1alpha3.RuntimeSubstratePolicy{WorkerPoolRef: corev1.LocalObjectReference{Name: "default"}, SnapshotPolicy: v1alpha3.RuntimeSnapshotPolicy{Location: "snapshots"}},
			}}
			model := modelConfig()
			model.Spec.APIKeySecret, model.Spec.APIKeySecretKey = "model-auth", "api-key"
			switch kind {
			case translator.HarnessTypeKagent:
				harness.Spec.Kagent = &v1alpha3.KagentHarness{}
			case translator.HarnessTypeCodex:
				harness.Spec.Codex = &v1alpha3.CodexHarness{}
				model.Spec.OpenAI = &v1alpha3.OpenAIConfig{APIFormat: new(v1alpha3.OpenAIAPIFormatResponses)}
			case translator.HarnessTypeClaude:
				harness.Spec.Claude = &v1alpha3.ClaudeHarness{}
				model.Spec.Provider = v1alpha3.ModelProviderAnthropic
			case translator.HarnessTypeBYO:
				harness.Spec.BYO = &v1alpha3.BYOHarness{}
			}
			secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "model-auth", Namespace: "test"}, Data: map[string][]byte{"api-key": []byte("test")}}
			template := &v1alpha3.AgentTemplate{ObjectMeta: metav1.ObjectMeta{Name: "skills", Namespace: "test"}, Spec: v1alpha3.AgentTemplateSpec{
				ModelConfig: &v1alpha3.ObjectReference{Name: model.Name}, SystemPrompt: "help",
				Skills:  []v1alpha3.AgentTemplateSkill{{Name: "review", Source: v1alpha3.ArtifactSource{OCI: image, Path: "skills/review"}}},
				Plugins: []v1alpha3.PluginBundle{{Source: v1alpha3.ArtifactSource{OCI: image, Path: "plugin"}, Skills: []string{"deploy"}}},
			}}
			c := compiler(t, harness, model, secret)
			result, err := c.CompileAgent(t.Context(), inlineAgent(harness, template))
			require.NoError(t, err)
			require.Equal(t, []translator.SkillImage{image}, result.SkillImages)
			require.NotContains(t, result.EgressDestinations, "https://registry.example.com:443")
			var resources *agentplugin.Resources
			switch kind {
			case translator.HarnessTypeCodex:
				var cfg codexconfig.Config
				require.NoError(t, json.Unmarshal(result.ConfigJSON, &cfg))
				resources = cfg.SkillResources
			case translator.HarnessTypeClaude:
				var cfg claudeconfig.Config
				require.NoError(t, json.Unmarshal(result.ConfigJSON, &cfg))
				resources = cfg.SkillResources
			default:
				var cfg configv1.ADKConfig
				require.NoError(t, runtimeconfig.Unmarshal(result.ConfigJSON, &cfg))
				compiledResources := runtimeconfig.PluginResources(cfg.Agent.AgentPlugins)
				resources = &compiledResources
			}
			require.NotNil(t, resources)
			require.Equal(t, result.SkillImages[0].MountPath(), resources.Skills[0].Source.Directory)
			require.Equal(t, "skills/review", resources.Skills[0].Source.Path)
			require.Equal(t, resources.Skills[0].Source.Directory, resources.Plugins[0].Source.Directory)
			require.Equal(t, "plugin", resources.Plugins[0].Source.Path)
			require.Equal(t, []string{"deploy"}, resources.Plugins[0].Skills)
			id, err := result.Digest()
			require.NoError(t, err)
			bundle, err := result.BootstrapBundle(id)
			require.NoError(t, err)
			actor, err := substrate.ActorTemplateForRevision(&result.Revision, id, bundle)
			require.NoError(t, err)
			require.Len(t, actor.Volumes, 6)
			require.Equal(t, image, actor.Volumes[5].Image.Reference)
			require.Equal(t, actor.Volumes[5].Name, actor.Containers[0].VolumeMounts[5].Name)
			require.Equal(t, resources.Skills[0].Source.Directory, actor.Containers[0].VolumeMounts[5].MountPath)
			// Delivery inputs affect revision identity independently of JSON/provenance.
			changed := result.Revision
			changed.SkillImages = nil
			changedID, err := changed.Digest()
			require.NoError(t, err)
			require.NotEqual(t, id, changedID)
			// The same digest in another repository is a separate source/mount.
			template.Spec.Plugins[0].Source.OCI = strings.Replace(image, "/skills@", "/other@", 1)
			updated, err := c.CompileAgent(t.Context(), inlineAgent(harness, template))
			require.NoError(t, err)
			require.Len(t, updated.SkillImages, 2)
			require.NotEqual(t, updated.SkillImages[0].MountPath(), updated.SkillImages[1].MountPath())
		})
	}
}

func TestCompileSkillSourceNormalization(t *testing.T) {
	const digest = "@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	var directory string
	for _, ref := range []string{"acme/skills" + digest, "docker.io/acme/skills" + digest, "index.docker.io/acme/skills" + digest} {
		result, err := translator.CompileSkillResources(&translator.TemplateConfiguration{Spec: v1alpha3.AgentTemplateSpec{
			Skills: []v1alpha3.AgentTemplateSkill{{Name: "skill", Source: v1alpha3.ArtifactSource{OCI: ref}}},
		}})
		require.NoError(t, err)
		if directory == "" {
			directory = result.Resources.Skills[0].Source.Directory
		}
		require.Equal(t, directory, result.Resources.Skills[0].Source.Directory)
	}
	for _, ref := range []string{"acme/skills:latest", "acme/skills@sha256:bad", "example.com/" + strings.Repeat("a", 450) + digest} {
		_, err := translator.CompileSkillResources(&translator.TemplateConfiguration{Spec: v1alpha3.AgentTemplateSpec{
			Skills: []v1alpha3.AgentTemplateSkill{{Name: "skill", Source: v1alpha3.ArtifactSource{OCI: ref}}},
		}})
		require.Error(t, err, "reference %q", ref)
	}
}

func TestPrivateGitPreparation(t *testing.T) {
	const origin = "https://forge.example:443"
	harness := &v1alpha3.Harness{ObjectMeta: metav1.ObjectMeta{Name: "runtime", Namespace: "test"}, Spec: v1alpha3.HarnessSpec{
		Kagent:    &v1alpha3.KagentHarness{},
		Substrate: v1alpha3.RuntimeSubstratePolicy{WorkerPoolRef: corev1.LocalObjectReference{Name: "default"}, SnapshotPolicy: v1alpha3.RuntimeSnapshotPolicy{Location: "snapshots"}},
	}}
	ref := &corev1.SecretKeySelector{LocalObjectReference: corev1.LocalObjectReference{Name: "private-skills"}, Key: "basic"}
	git := v1alpha3.GitArtifact{URL: origin + "/org/private.git", Commit: strings.Repeat("a", 40), CredentialRef: ref}
	template := &v1alpha3.AgentTemplate{Spec: v1alpha3.AgentTemplateSpec{
		ModelConfig: &v1alpha3.ObjectReference{Name: modelConfig().Name}, SystemPrompt: "help",
		Skills:  []v1alpha3.AgentTemplateSkill{{Name: "review", Source: v1alpha3.ArtifactSource{Git: &git}}},
		Plugins: []v1alpha3.PluginBundle{{Source: v1alpha3.ArtifactSource{Git: &v1alpha3.GitArtifact{URL: origin + "/org/public.git", Commit: git.Commit}}}},
	}}
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: harness.Namespace, Name: ref.Name}, Data: map[string][]byte{ref.Key: []byte("fixture-source-value"), "other": []byte("other-value")}}
	c := compiler(t, harness, modelConfig(), secret)
	compile := func() (*translator.CompileResult, error) {
		return c.CompileAgent(t.Context(), inlineAgent(harness, template))
	}
	result, err := compile()
	require.NoError(t, err)
	binding := egress.Credential{Origin: origin, Header: "authorization", Prefix: "Basic ", URI: "ate-secret://k8s.io/default/test/private-skills/basic"}
	require.Equal(t, []egress.Credential{binding}, result.PreparationAccess.Credentials)
	require.Empty(t, result.Credentials)
	require.NotContains(t, string(result.ConfigJSON), ref.Name)
	require.NotContains(t, string(result.ConfigJSON), "fixture-source-value")
	var process configv1.ADKConfig
	require.NoError(t, runtimeconfig.Unmarshal(result.ConfigJSON, &process))
	resources := runtimeconfig.PluginResources(process.Agent.AgentPlugins)
	require.True(t, resources.Skills[0].Source.Git.Authenticated)
	require.False(t, resources.Plugins[0].Source.Git.Authenticated)
	id, err := result.Digest()
	require.NoError(t, err)
	bundle, err := result.BootstrapBundle(id)
	require.NoError(t, err)
	actor, err := substrate.ActorTemplateForRevision(&result.Revision, id, bundle)
	require.NoError(t, err)
	var gitURI, audience string
	for _, rule := range actor.GoldenEgressPolicy.Rules {
		effects := rule.GetHttps().GetEffects()
		if rule.GetHttp() != nil {
			effects = rule.GetHttp().GetEffects()
		}
		for _, header := range effects.GetReplaceHeaders() {
			if token := header.GetActorJwt(); token != nil {
				require.Len(t, token.Audiences, 1)
				audience = token.Audiences[0]
			} else {
				gitURI = header.GetCredentialUri()
			}
		}
	}
	require.Equal(t, binding.URI, gitURI)
	require.Equal(t, bootstrap.Audience, audience)
	sessionPolicy, err := substrate.ActorEgressPolicy(result.Namespace, result.EgressDestinations, result.Credentials, result.ControlPlaneURL)
	require.NoError(t, err)
	require.NotContains(t, sessionPolicy.String(), binding.URI)
	template.Spec.Plugins[0].Source.Git.CredentialRef = ref.DeepCopy()
	template.Spec.Plugins[0].Source.Git.CredentialRef.Key = "other"
	_, err = compile()
	require.ErrorContains(t, err, "conflicting credentials")
	template.Spec.Plugins[0].Source.Git.CredentialRef = nil
	ref.Key = "other"
	changed, err := compile()
	require.NoError(t, err)
	changedID, err := changed.Digest()
	require.NoError(t, err)
	require.NotEqual(t, id, changedID)
	ref.Key = "absent"
	_, err = compile()
	require.ErrorContains(t, err, "does not contain key")
	git.URL = "http://forge.example/private.git"
	_, err = compile()
	require.ErrorContains(t, err, "requires an absolute HTTPS URL")
}

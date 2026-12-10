package substrate

import (
	"encoding/json"
	"fmt"
	"testing"

	a2apb "github.com/a2aproject/a2a-go/v2/a2apb/v1"
	"github.com/stretchr/testify/require"
	ateapipb "go.ate.dev/substrate/api/ateapi/v1"
	corev1 "k8s.io/api/core/v1"

	"github.com/kagent-dev/kagent/go/api/bootstrap"
	runtimev1 "github.com/kagent-dev/kagent/go/api/gen/kagent/runtime/v1"
	"github.com/kagent-dev/kagent/go/core/internal/translator"
	"github.com/kagent-dev/kagent/go/pkg/toolpath"
)

func toolImage(name string, digit byte) translator.ToolImage {
	digest := make([]byte, 64)
	for i := range digest {
		digest[i] = digit
	}
	return translator.ToolImage{Name: name, Reference: "registry.example.com/tools/" + name + "@sha256:" + string(digest)}
}

// toolsetBase renders the template of a revision with the Harness's tool
// images, as the reconciler does.
func toolsetBase(t *testing.T, harnessTools []translator.ToolImage, environment ...corev1.EnvVar) (*ateapipb.ActorTemplate, *runtimev1.BootstrapBundle) {
	t.Helper()
	spec := &translator.Revision{ControlPlaneURL: testControlPlaneURL, CPU: "1", Memory: "1Gi",
		Namespace: "agents", AgentName: "helper",
		Image:          "agent.example/image@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		WorkerPoolName: "default", SnapshotLocation: "snapshots",
		ConfigJSON: []byte(`{"instruction":"help"}`), AgentCard: &a2apb.AgentCard{Name: "helper", Version: "v1", Capabilities: &a2apb.AgentCapabilities{},
			SupportedInterfaces: []*a2apb.AgentInterface{{Url: "http://127.0.0.1:80", ProtocolBinding: "GRPC", ProtocolVersion: "1.0"}}, DefaultInputModes: []string{"text"}, DefaultOutputModes: []string{"text"}},
		ToolImages: harnessTools, Environment: environment,
	}
	revisionID, err := spec.Digest()
	require.NoError(t, err)
	bundle, err := spec.BootstrapBundle(revisionID)
	require.NoError(t, err)
	template, err := ActorTemplateForRevision(spec, revisionID, bundle)
	require.NoError(t, err)
	return template, bundle
}

func toolsetBundle(t *testing.T, base *runtimev1.BootstrapBundle, id translator.RevisionID) *runtimev1.BootstrapBundle {
	t.Helper()
	bundle, err := bootstrap.NewBundle(id.String(), base.GetConfigJson(), base.GetAgentCardJson())
	require.NoError(t, err)
	return bundle
}

func environmentOf(template *ateapipb.ActorTemplate) map[string]string {
	result := map[string]string{}
	for _, variable := range template.GetContainers()[0].GetEnv() {
		result[variable.GetName()] = variable.GetValue()
	}
	return result
}

func TestToolsetRevisionIDIgnoresOrder(t *testing.T) {
	goTool, nodeTool := toolImage("go", 'b'), toolImage("node", 'c')
	first, err := ToolsetRevisionID("base", SessionToolset{Images: []translator.ToolImage{goTool, nodeTool}, EgressDestinations: []string{"https://proxy.golang.org:443", "https://registry.npmjs.org:443"}})
	require.NoError(t, err)
	second, err := ToolsetRevisionID("base", SessionToolset{Images: []translator.ToolImage{nodeTool, goTool}, EgressDestinations: []string{"https://registry.npmjs.org:443", "https://proxy.golang.org:443", "https://proxy.golang.org:443"}})
	require.NoError(t, err)
	require.Equal(t, first, second)

	other, err := ToolsetRevisionID("other-base", SessionToolset{Images: []translator.ToolImage{goTool, nodeTool}, EgressDestinations: []string{"https://proxy.golang.org:443", "https://registry.npmjs.org:443"}})
	require.NoError(t, err)
	require.NotEqual(t, first, other)
	withoutOrigins, err := ToolsetRevisionID("base", SessionToolset{Images: []translator.ToolImage{goTool, nodeTool}})
	require.NoError(t, err)
	require.NotEqual(t, first, withoutOrigins)

	_, err = ToolsetRevisionID("base", SessionToolset{})
	require.Error(t, err)
}

func TestActorTemplateWithToolsMountsSessionToolsAfterTheHarness(t *testing.T) {
	base, baseBundle := toolsetBase(t, []translator.ToolImage{toolImage("git", 'a')})
	toolset := SessionToolset{Images: []translator.ToolImage{toolImage("go", 'b')}}
	id, err := ToolsetRevisionID(baseBundle.GetRevision(), toolset)
	require.NoError(t, err)
	bundle := toolsetBundle(t, baseBundle, id)

	template, err := ActorTemplateWithTools(base, "helper", id, bundle, toolset.Images)
	require.NoError(t, err)

	require.Equal(t, "helper-"+id.Short(), template.GetMetadata().GetName())
	require.Equal(t, base.GetMetadata().GetAtespace(), template.GetMetadata().GetAtespace())
	require.Empty(t, template.GetMetadata().GetUid())
	require.Nil(t, template.GetStatus())
	environment := environmentOf(template)
	require.Equal(t, toolpath.BinDir("git")+":"+toolpath.BinDir("go"), environment[toolpath.EnvName])
	var descriptor bootstrap.Descriptor
	require.NoError(t, json.Unmarshal([]byte(environment[bootstrap.Environment]), &descriptor))
	require.NoError(t, descriptor.Verify(bundle))
	require.Equal(t, testControlPlaneURL, descriptor.ControlPlaneURL)

	volumes := template.GetVolumes()
	require.Equal(t, "tool-go", volumes[len(volumes)-1].GetName())
	require.Equal(t, toolImage("go", 'b').Reference, volumes[len(volumes)-1].GetImage().GetReference())
	mounts := template.GetContainers()[0].GetVolumeMounts()
	require.Equal(t, toolpath.MountPath("go"), mounts[len(mounts)-1].GetMountPath())
	// The golden boot keeps the bootstrap policy of the base revision.
	require.Equal(t, base.GetGoldenEgressPolicy(), template.GetGoldenEgressPolicy())

	// The base template is not changed.
	require.Equal(t, toolpath.BinDir("git"), environmentOf(base)[toolpath.EnvName])
}

func TestActorTemplateWithToolsAddsTheToolPathWithoutHarnessTools(t *testing.T) {
	base, baseBundle := toolsetBase(t, nil)
	toolset := SessionToolset{Images: []translator.ToolImage{toolImage("go", 'b'), toolImage("node", 'c')}}
	id, err := ToolsetRevisionID(baseBundle.GetRevision(), toolset)
	require.NoError(t, err)

	template, err := ActorTemplateWithTools(base, "helper", id, toolsetBundle(t, baseBundle, id), toolset.Images)
	require.NoError(t, err)
	env := template.GetContainers()[0].GetEnv()
	require.Equal(t, toolpath.EnvName, env[len(env)-2].GetName())
	require.Equal(t, toolpath.BinDir("go")+":"+toolpath.BinDir("node"), env[len(env)-2].GetValue())
	require.Equal(t, bootstrap.Environment, env[len(env)-1].GetName())
}

func TestActorTemplateWithToolsRefusals(t *testing.T) {
	base, baseBundle := toolsetBase(t, []translator.ToolImage{toolImage("go", 'a')})
	toolset := SessionToolset{Images: []translator.ToolImage{toolImage("go", 'b')}}
	id, err := ToolsetRevisionID(baseBundle.GetRevision(), toolset)
	require.NoError(t, err)
	bundle := toolsetBundle(t, baseBundle, id)

	_, err = ActorTemplateWithTools(base, "helper", id, bundle, toolset.Images)
	require.ErrorContains(t, err, `tool image "go" is already mounted by the Harness`)

	_, err = ActorTemplateWithTools(base, "helper", id, baseBundle, []translator.ToolImage{toolImage("node", 'c')})
	require.ErrorContains(t, err, "bootstrap revision mismatch")

	_, err = ActorTemplateWithTools(base, "helper", id, bundle, []translator.ToolImage{{Name: "node", Reference: "registry.example.com/tools/node:22"}})
	require.ErrorContains(t, err, "pinned by sha256 digest")
}

func TestActorTemplateWithToolsKeepsSubstrateBounds(t *testing.T) {
	var environment []corev1.EnvVar
	// The revision renders 9 variables of its own (trust, service version,
	// bootstrap), so 22 more leave room for exactly one.
	for i := range 22 {
		environment = append(environment, corev1.EnvVar{Name: fmt.Sprintf("VAR_%d", i), Value: "x"})
	}
	base, baseBundle := toolsetBase(t, nil, environment...)
	require.Len(t, base.GetContainers()[0].GetEnv(), 31)
	toolset := SessionToolset{Images: []translator.ToolImage{toolImage("go", 'b')}}
	id, err := ToolsetRevisionID(baseBundle.GetRevision(), toolset)
	require.NoError(t, err)
	_, err = ActorTemplateWithTools(base, "helper", id, toolsetBundle(t, baseBundle, id), toolset.Images)
	require.NoError(t, err)

	base, baseBundle = toolsetBase(t, nil, append(environment, corev1.EnvVar{Name: "VAR_22", Value: "x"})...)
	id, err = ToolsetRevisionID(baseBundle.GetRevision(), toolset)
	require.NoError(t, err)
	_, err = ActorTemplateWithTools(base, "helper", id, toolsetBundle(t, baseBundle, id), toolset.Images)
	require.ErrorContains(t, err, "33 environment variables")

	var many []translator.ToolImage
	for i := range 32 {
		many = append(many, toolImage(fmt.Sprintf("tool-%d", i), 'd'))
	}
	base, baseBundle = toolsetBase(t, nil)
	id, err = ToolsetRevisionID(baseBundle.GetRevision(), SessionToolset{Images: many})
	require.NoError(t, err)
	_, err = ActorTemplateWithTools(base, "helper", id, toolsetBundle(t, baseBundle, id), many)
	require.ErrorContains(t, err, "Substrate supports at most 32 volumes")
}

func TestToolsetProvenanceKeepsTheBaseAndRecordsTheToolset(t *testing.T) {
	toolset := SessionToolset{Images: []translator.ToolImage{toolImage("node", 'c'), toolImage("go", 'b')}, EgressDestinations: []string{"https://proxy.golang.org:443"}}
	raw, err := ToolsetProvenance([]byte(`{"name":"helper","uid":"u1"}`), "base", toolset)
	require.NoError(t, err)
	var provenance struct {
		Name    string `json:"name"`
		UID     string `json:"uid"`
		Toolset struct {
			Base               string                 `json:"base"`
			Images             []translator.ToolImage `json:"images"`
			EgressDestinations []string               `json:"egressDestinations"`
		} `json:"toolset"`
	}
	require.NoError(t, json.Unmarshal(raw, &provenance))
	require.Equal(t, "helper", provenance.Name)
	require.Equal(t, "u1", provenance.UID)
	require.Equal(t, "base", provenance.Toolset.Base)
	require.Equal(t, []string{"go", "node"}, []string{provenance.Toolset.Images[0].Name, provenance.Toolset.Images[1].Name})
	require.Equal(t, toolset.EgressDestinations, provenance.Toolset.EgressDestinations)

	_, err = ToolsetProvenance(raw, "toolset", toolset)
	require.ErrorContains(t, err, "is a toolset revision")
}

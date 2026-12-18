package crconvert

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

const (
	testImageField             = "image"
	testTemplateField          = "template"
	testHarnessField           = "harness"
	testEgressField            = "egress"
	testHarnessRefField        = "harnessRef"
	testAPIKeyPassthroughField = "apiKeyPassthrough" // #nosec G101 -- ModelConfig field name, not a credential.
	testReplicasField          = "replicas"
	testAgentKind              = "Agent"
	testEgressPolicyKind       = "EgressPolicy"
	testHarnessKind            = "Harness"
	testModelField             = "model"
	testRuntimeImage           = "img"
	testHTTPOrigin             = "https://proxy.golang.org"
	testModelConfigKind        = "ModelConfig"
	testHarnessName            = "a-harness"
	testAgentUID               = "agent-a-uid"
	testBackupName             = "crs"
	testBackupNamespace        = "kagent"
	testNameField              = "name"
	testSpecField              = "spec"
	testNamespace              = "team-a"
	testToolImagesField        = "toolImages"
	testWorkloadField          = "workload"
)

func object(kind, namespace, name string, spec map[string]any) *unstructured.Unstructured {
	obj := &unstructured.Unstructured{Object: map[string]any{testSpecField: spec}}
	obj.SetAPIVersion(Group + "/" + Version)
	obj.SetKind(kind)
	obj.SetNamespace(namespace)
	obj.SetName(name)
	return obj
}

func TestConvertAgent(t *testing.T) {
	inline := map[string]any{"systemMessage": "hi", "modelConfig": "default"}
	harness := map[string]any{testWorkloadField: map[string]any{testImageField: testRuntimeImage, testToolImagesField: []any{map[string]any{testNameField: "go", "oci": "oci://go"}}}}
	converted, err := Convert(object(testAgentKind, testNamespace, "a", map[string]any{
		testTemplateField:  inline,
		testHarnessField:   harness,
		testEgressField:    []any{testHTTPOrigin, "tls://db.example.com:5432"},
		"egressPolicyRefs": []any{map[string]any{testNameField: "shared"}},
	}))
	require.NoError(t, err)
	require.True(t, converted.Changed)
	require.Equal(t, map[string]any{
		testTemplateField:   map[string]any{"inline": inline},
		testHarnessRefField: map[string]any{testNameField: testHarnessName},
		"egressPolicyRefs":  []any{map[string]any{testNameField: "shared"}, map[string]any{testNameField: "a-egress"}},
	}, converted.Object.Object[testSpecField])
	require.Len(t, converted.Created, 2)
	require.Equal(t, testHarnessKind, converted.Created[0].GetKind())
	require.Equal(t, harness, converted.Created[0].Object[testSpecField])
	require.Equal(t, testEgressPolicyKind, converted.Created[1].GetKind())
	require.Equal(t, map[string]any{"destinations": []any{
		map[string]any{"origin": testHTTPOrigin}, map[string]any{"origin": "tls://db.example.com:5432"},
	}}, converted.Created[1].Object[testSpecField])

	byRef, err := Convert(object(testAgentKind, testNamespace, "b", map[string]any{
		"templateRef": map[string]any{testNameField: "t"}, testHarnessRefField: map[string]any{testNameField: "h"},
	}))
	require.NoError(t, err)
	require.Equal(t, map[string]any{testTemplateField: map[string]any{"ref": map[string]any{testNameField: "t"}}, testHarnessRefField: map[string]any{testNameField: "h"}},
		byRef.Object.Object[testSpecField])
	require.Empty(t, byRef.Created)

	again, err := Convert(converted.Object)
	require.NoError(t, err)
	require.False(t, again.Changed, "an Agent in the v1.0.1 shape is left alone")

	_, err = Convert(object(testAgentKind, testNamespace, "c", map[string]any{testTemplateField: inline, "templateRef": map[string]any{testNameField: "t"}}))
	require.Error(t, err)
}

func TestConvertedObjectsCarryNoHelmOwnership(t *testing.T) {
	agent := object(testAgentKind, testNamespace, "a", map[string]any{testEgressField: []any{testHTTPOrigin}})
	agent.SetAnnotations(map[string]string{
		"meta.helm.sh/release-name":      "a",
		"meta.helm.sh/release-namespace": testNamespace,
	})
	converted, err := Convert(agent)
	require.NoError(t, err)
	require.Len(t, converted.Created, 1)
	require.Empty(t, converted.Created[0].GetAnnotations(), "the release adopts the object through helm-controller's take-ownership, not through copied annotations")
}

func TestConvertModelConfig(t *testing.T) {
	converted, err := Convert(object(testModelConfigKind, testNamespace, "m", map[string]any{testModelField: "x", testAPIKeyPassthroughField: true}))
	require.NoError(t, err)
	require.Equal(t, map[string]any{testModelField: "x", "tokenPassthrough": true}, converted.Object.Object[testSpecField])
	off, err := Convert(object(testModelConfigKind, testNamespace, "n", map[string]any{testModelField: "x", testAPIKeyPassthroughField: false}))
	require.NoError(t, err)
	require.Equal(t, map[string]any{testModelField: "x"}, off.Object.Object[testSpecField])
}

func TestConvertModelConfigOpenAICredentialType(t *testing.T) {
	responses := "responses"
	for name, tc := range map[string]struct {
		openAI  map[string]any
		want    map[string]any
		changed bool
	}{
		"a ChatGPT login calls the ChatGPT Codex backend without the field": {
			openAI:  map[string]any{"apiFormat": responses, "credentialType": "chatgptOAuth"},
			want:    map[string]any{"apiFormat": responses, "baseUrl": "https://chatgpt.com/backend-api/codex"},
			changed: true,
		},
		"a ChatGPT login keeps its own baseUrl": {
			openAI:  map[string]any{"apiFormat": responses, "credentialType": "chatgptOAuth", "baseUrl": "https://proxy.example.com/codex"},
			want:    map[string]any{"apiFormat": responses, "baseUrl": "https://proxy.example.com/codex"},
			changed: true,
		},
		"an API key drops the field": {
			openAI:  map[string]any{"apiFormat": responses, "credentialType": "apiKey"},
			want:    map[string]any{"apiFormat": responses},
			changed: true,
		},
		"a model without the field is left alone": {
			openAI: map[string]any{"apiFormat": responses},
			want:   map[string]any{"apiFormat": responses},
		},
	} {
		t.Run(name, func(t *testing.T) {
			converted, err := Convert(object(testModelConfigKind, testNamespace, "m", map[string]any{testModelField: "x", "provider": "OpenAI", "openAI": tc.openAI}))
			require.NoError(t, err)
			require.Equal(t, tc.changed, converted.Changed)
			require.Equal(t, map[string]any{testModelField: "x", "provider": "OpenAI", "openAI": tc.want}, converted.Object.Object[testSpecField])
		})
	}
}

func TestConvertPreservesGitSourceCredentials(t *testing.T) {
	source := map[string]any{"git": map[string]any{
		"url": "https://forge.example/skills", "commit": strings.Repeat("a", 40),
		"credentialRef": map[string]any{testNameField: "skill-auth", "key": "basic"},
	}}
	template := map[string]any{
		"skills":  []any{map[string]any{testNameField: "review", "source": source}},
		"plugins": []any{map[string]any{"source": source}},
	}
	agent, err := Convert(object(testAgentKind, testNamespace, "a", map[string]any{testTemplateField: template}))
	require.NoError(t, err)
	inline, found, err := unstructured.NestedMap(agent.Object.Object, testSpecField, testTemplateField, "inline")
	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, template, inline)
	referenced, err := Convert(object("AgentTemplate", testNamespace, "review", template))
	require.NoError(t, err)
	require.Equal(t, template, referenced.Object.Object[testSpecField])
}

func testClient(t *testing.T, objects ...client.Object) client.WithWatch {
	t.Helper()
	scheme := runtime.NewScheme()
	require.NoError(t, corev1.AddToScheme(scheme))
	for _, kind := range Kinds {
		gv := schema.GroupVersion{Group: Group, Version: Version}
		scheme.AddKnownTypeWithName(gv.WithKind(kind), &unstructured.Unstructured{})
		scheme.AddKnownTypeWithName(gv.WithKind(kind+"List"), &unstructured.UnstructuredList{})
	}
	return fake.NewClientBuilder().WithScheme(scheme).WithObjects(objects...).Build()
}

func TestBackupThenApply(t *testing.T) {
	ctx := t.Context()
	agent := object(testAgentKind, testNamespace, "a", map[string]any{
		testTemplateField: map[string]any{"systemMessage": "hi"},
		testHarnessField:  map[string]any{testWorkloadField: map[string]any{testImageField: testRuntimeImage}},
		testEgressField:   []any{testHTTPOrigin},
	})
	agent.SetUID(testAgentUID)
	model := object(testModelConfigKind, testNamespace, "m", map[string]any{testModelField: "x", testAPIKeyPassthroughField: true})
	untouched := object("RemoteMCPServer", testNamespace, "r", map[string]any{"url": "https://mcp.example"})
	c := testClient(t, agent, model, untouched)

	saved, err := Backup(ctx, c, testBackupNamespace, testBackupName)
	require.NoError(t, err)
	require.Equal(t, map[string]int{testAgentKind: 1, testModelConfigKind: 1, "RemoteMCPServer": 1}, saved.Saved)
	again, err := Backup(ctx, c, testBackupNamespace, testBackupName)
	require.NoError(t, err)
	require.Empty(t, again.Saved, "a backup that exists is kept")

	applied, err := Apply(ctx, c, testBackupNamespace, testBackupName)
	require.NoError(t, err)
	require.Equal(t, map[string]int{testAgentKind: 1, testModelConfigKind: 1}, applied.Converted)
	require.Equal(t, map[string]int{testHarnessKind: 1, testEgressPolicyKind: 1}, applied.Created)

	live := object(testAgentKind, testNamespace, "a", nil)
	require.NoError(t, c.Get(ctx, client.ObjectKeyFromObject(live), live))
	require.Equal(t, map[string]any{testNameField: testHarnessName}, live.Object[testSpecField].(map[string]any)[testHarnessRefField])
	harness := object(testHarnessKind, testNamespace, testHarnessName, nil)
	require.NoError(t, c.Get(ctx, client.ObjectKeyFromObject(harness), harness))
	require.Equal(t, "a", harness.GetOwnerReferences()[0].Name)
	require.Equal(t, agent.GetUID(), harness.GetOwnerReferences()[0].UID)
	liveModel := object(testModelConfigKind, testNamespace, "m", nil)
	require.NoError(t, c.Get(ctx, client.ObjectKeyFromObject(liveModel), liveModel))
	require.Empty(t, liveModel.GetOwnerReferences())
	require.Equal(t, map[string]any{testModelField: "x", "tokenPassthrough": true}, liveModel.Object[testSpecField])

	second, err := Apply(ctx, c, testBackupNamespace, testBackupName)
	require.NoError(t, err, "a second apply finds the objects it created and writes the same specs")
	require.Equal(t, applied.Converted, second.Converted)
}

func TestBackupRebuildsAnInterruptedMultiPartBackup(t *testing.T) {
	ctx := t.Context()
	large := strings.Repeat("x", partBytes/2+1)
	var objects []client.Object
	for _, name := range []string{"a", "b", "c"} {
		objects = append(objects, object("RemoteMCPServer", testNamespace, name, map[string]any{"url": "https://mcp.example", "description": large}))
	}
	c := testClient(t, objects...)
	creates := 0
	interrupted := interceptor.NewClient(c, interceptor.Funcs{
		Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			if _, ok := obj.(*corev1.Secret); ok {
				creates++
				if creates == 2 {
					return errors.New("the Job was stopped")
				}
			}
			return c.Create(ctx, obj, opts...)
		},
	})

	_, err := Backup(ctx, interrupted, testBackupNamespace, testBackupName)
	require.ErrorContains(t, err, "the Job was stopped")
	_, err = Load(ctx, c, testBackupNamespace, testBackupName)
	require.ErrorContains(t, err, "has 1 parts", "the part saved before the interruption is not a backup")

	again, err := Backup(ctx, c, testBackupNamespace, testBackupName)
	require.NoError(t, err)
	require.Equal(t, map[string]int{"RemoteMCPServer": 3}, again.Saved, "the incomplete backup is saved again")
	loaded, err := Load(ctx, c, testBackupNamespace, testBackupName)
	require.NoError(t, err)
	require.Len(t, loaded, 3)
	for i, obj := range loaded {
		require.Equal(t, objects[i].GetName(), obj.GetName())
		require.Equal(t, large, obj.Object[testSpecField].(map[string]any)["description"])
	}
	secrets := &corev1.SecretList{}
	require.NoError(t, c.List(ctx, secrets, client.InNamespace(testBackupNamespace)))
	require.Len(t, secrets.Items, 3)
}

func TestApplyReusesResourcesOwnedByTheAgent(t *testing.T) {
	for _, kind := range []string{testHarnessKind, testEgressPolicyKind} {
		t.Run(kind, func(t *testing.T) {
			owner := metav1.OwnerReference{APIVersion: Group + "/" + Version, Kind: testAgentKind, Name: "a", UID: testAgentUID}
			kubernetesClient, _, existing := backupWithExistingResource(t, kind, []metav1.OwnerReference{owner})
			for range 2 {
				_, err := Apply(t.Context(), kubernetesClient, testBackupNamespace, testBackupName)
				require.NoError(t, err)
			}
			after := existing.DeepCopy()
			require.NoError(t, kubernetesClient.Get(t.Context(), client.ObjectKeyFromObject(existing), after))
			require.Equal(t, existing.Object, after.Object)
		})
	}
}

func TestApplyRefusesUnexpectedResourceOwners(t *testing.T) {
	owner := metav1.OwnerReference{APIVersion: Group + "/" + Version, Kind: testAgentKind, Name: "a", UID: testAgentUID}
	ownerWithDifferentUID := owner
	ownerWithDifferentUID.UID = "another-agent-uid"
	ownerWithDifferentName, ownerWithDifferentKind, ownerWithDifferentAPIVersion := owner, owner, owner
	ownerWithDifferentName.Name = "another-agent"
	ownerWithDifferentKind.Kind = "AgentTemplate"
	ownerWithDifferentAPIVersion.APIVersion = "another.example/v1"
	for _, kind := range []string{testHarnessKind, testEgressPolicyKind} {
		for _, scenario := range []struct {
			name   string
			owners []metav1.OwnerReference
		}{
			{name: "a different owner UID", owners: []metav1.OwnerReference{ownerWithDifferentUID}},
			{name: "a different owner name", owners: []metav1.OwnerReference{ownerWithDifferentName}},
			{name: "a different owner kind", owners: []metav1.OwnerReference{ownerWithDifferentKind}},
			{name: "a different owner API version", owners: []metav1.OwnerReference{ownerWithDifferentAPIVersion}},
			{name: "no owner"},
			{name: "an additional owner", owners: []metav1.OwnerReference{owner, ownerWithDifferentUID}},
		} {
			t.Run(kind+"/"+scenario.name, func(t *testing.T) {
				kubernetesClient, agent, existing := backupWithExistingResource(t, kind, scenario.owners)
				_, err := Apply(t.Context(), kubernetesClient, testBackupNamespace, testBackupName)
				require.ErrorContains(t, err, kind+" team-a/"+existing.GetName()+" has unexpected ownership")
				after := existing.DeepCopy()
				require.NoError(t, kubernetesClient.Get(t.Context(), client.ObjectKeyFromObject(existing), after))
				require.Equal(t, existing.Object, after.Object)
				liveAgent := agent.DeepCopy()
				require.NoError(t, kubernetesClient.Get(t.Context(), client.ObjectKeyFromObject(agent), liveAgent))
				require.Equal(t, agent.Object[testSpecField], liveAgent.Object[testSpecField])
			})
		}
	}
}

func backupWithExistingResource(t *testing.T, kind string, owners []metav1.OwnerReference) (client.WithWatch, *unstructured.Unstructured, *unstructured.Unstructured) {
	t.Helper()
	agent := object(testAgentKind, testNamespace, "a", map[string]any{
		testHarnessField: map[string]any{testWorkloadField: map[string]any{testImageField: testRuntimeImage}},
		testEgressField:  []any{testHTTPOrigin},
	})
	agent.SetUID(testAgentUID)
	converted, err := Convert(agent)
	require.NoError(t, err)
	var existing *unstructured.Unstructured
	for _, resource := range converted.Created {
		if resource.GetKind() == kind {
			existing = resource
		}
	}
	require.NotNil(t, existing)
	existing.SetOwnerReferences(owners)
	kubernetesClient := testClient(t, agent, existing)
	require.NoError(t, kubernetesClient.Get(t.Context(), client.ObjectKeyFromObject(existing), existing))
	_, err = Backup(t.Context(), kubernetesClient, testBackupNamespace, testBackupName)
	require.NoError(t, err)
	return kubernetesClient, agent, existing
}

func TestContainsSeesPrunedFields(t *testing.T) {
	sent := map[string]any{testWorkloadField: map[string]any{testImageField: testRuntimeImage, testToolImagesField: []any{"x"}}, testReplicasField: int64(2)}
	require.True(t, Contains(map[string]any{testWorkloadField: map[string]any{testImageField: testRuntimeImage, testToolImagesField: []any{"x"}}, testReplicasField: float64(2), "extra": 1}, sent))
	require.False(t, Contains(map[string]any{testWorkloadField: map[string]any{testImageField: testRuntimeImage}, testReplicasField: int64(2)}, sent))
}

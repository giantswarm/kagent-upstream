package session

import (
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrlclient "sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	apiv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/api/v1"
	kagentv1alpha3 "github.com/kagent-dev/kagent/go/api/v1alpha3"
	"github.com/kagent-dev/kagent/go/core/internal/service/serviceerrors"
)

const shareHarnessSessionID = "11111111-1111-4111-8111-111111111111"

func shareHarnessService(t *testing.T, agent *kagentv1alpha3.Agent, objects ...ctrlclient.Object) (*Service, *serviceTestStore) {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := kagentv1alpha3.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	kube := fake.NewClientBuilder().WithScheme(scheme).WithObjects(objects...).Build()
	store := &serviceTestStore{getResult: &apiv1.Session{
		Id:    shareHarnessSessionID,
		Agent: &apiv1.AgentProvenance{Ref: &apiv1.ResourceReference{Namespace: agent.Namespace, Name: agent.Name}},
		State: apiv1.RuntimeState_RUNTIME_STATE_READY,
	}}
	return NewService(store, serviceTestAuthorizer{}, serviceTestWorkflow{}, WithAgentReader(kube)), store
}

func shareHarnessAgent(harness string) *kagentv1alpha3.Agent {
	return &kagentv1alpha3.Agent{
		ObjectMeta: metav1.ObjectMeta{Namespace: "team", Name: "coder"},
		Spec:       kagentv1alpha3.AgentSpec{HarnessRef: corev1.LocalObjectReference{Name: harness}},
	}
}

func TestServiceCreateWritableShareOnlyOnTheKagentRuntime(t *testing.T) {
	for _, harnessRuntime := range []struct {
		name    string
		spec    kagentv1alpha3.HarnessSpec
		allowed bool
	}{
		{name: "kagent", spec: kagentv1alpha3.HarnessSpec{Kagent: &kagentv1alpha3.KagentHarness{}}, allowed: true},
		{name: "claude", spec: kagentv1alpha3.HarnessSpec{Claude: &kagentv1alpha3.ClaudeHarness{}}},
		{name: "codex", spec: kagentv1alpha3.HarnessSpec{Codex: &kagentv1alpha3.CodexHarness{}}},
		{name: "byo", spec: kagentv1alpha3.HarnessSpec{BYO: &kagentv1alpha3.BYOHarness{}}},
	} {
		for _, permission := range []apiv1.SessionSharePermission{
			apiv1.SessionSharePermission_SESSION_SHARE_PERMISSION_READ_ONLY,
			apiv1.SessionSharePermission_SESSION_SHARE_PERMISSION_READ_WRITE,
		} {
			t.Run(harnessRuntime.name+"/"+permission.String(), func(t *testing.T) {
				agent := shareHarnessAgent(harnessRuntime.name)
				harness := &kagentv1alpha3.Harness{
					ObjectMeta: metav1.ObjectMeta{Namespace: "team", Name: harnessRuntime.name},
					Spec:       harnessRuntime.spec,
				}
				service, store := shareHarnessService(t, agent, agent, harness)
				share, token, err := service.CreateShare(serviceTestContext("alice"), shareHarnessSessionID, permission, 0)
				writable := permission == apiv1.SessionSharePermission_SESSION_SHARE_PERMISSION_READ_WRITE
				if writable && (store.getID != shareHarnessSessionID || store.getCreator != "alice") {
					t.Fatalf("session lookup = %q of %q, want the caller's session", store.getID, store.getCreator)
				}
				if harnessRuntime.allowed || !writable {
					if err != nil {
						t.Fatal(err)
					}
					if share.GetSessionId() != shareHarnessSessionID || token == "" || store.shareUserID != "alice" {
						t.Fatalf("share = %+v (token %t) of %q, want a share of the caller's session", share, token != "", store.shareUserID)
					}
					return
				}
				if !serviceerrors.IsCode(err, serviceerrors.CodeFailedPrecondition) {
					t.Fatalf("CreateShare error = %v, want FailedPrecondition", err)
				}
				if share != nil || token != "" || store.tokenHash != nil {
					t.Fatal("refused share returned or stored credentials")
				}
			})
		}
	}
}

func TestServiceCreateShareRefusedWhenHarnessMissing(t *testing.T) {
	agent := shareHarnessAgent("kagent")
	service, store := shareHarnessService(t, agent, agent)
	_, _, err := service.CreateShare(serviceTestContext("alice"), shareHarnessSessionID,
		apiv1.SessionSharePermission_SESSION_SHARE_PERMISSION_READ_WRITE, 0)
	if !serviceerrors.IsCode(err, serviceerrors.CodeUnavailable) {
		t.Fatalf("CreateShare error = %v, want Unavailable", err)
	}
	if store.tokenHash != nil {
		t.Fatal("a share of a session whose Harness cannot be read was stored")
	}
}

func TestServiceCreateShareRefusedWhenAgentMissing(t *testing.T) {
	service, store := shareHarnessService(t, shareHarnessAgent("kagent"))
	_, _, err := service.CreateShare(serviceTestContext("alice"), shareHarnessSessionID,
		apiv1.SessionSharePermission_SESSION_SHARE_PERMISSION_READ_WRITE, 0)
	if !serviceerrors.IsCode(err, serviceerrors.CodeFailedPrecondition) {
		t.Fatalf("CreateShare error = %v, want FailedPrecondition", err)
	}
	if store.tokenHash != nil {
		t.Fatal("a share of a session whose Agent is gone was stored")
	}
}

func TestServiceCreateShareRefusalNamesRemedyOnly(t *testing.T) {
	lower := strings.ToLower(errShareRunsSenderCode)
	if !strings.Contains(lower, "start a session of their own") {
		t.Fatalf("refusal %q names no remedy", errShareRunsSenderCode)
	}
	for _, detail := range []string{"harness", "claude", "kubernetes", "namespace", "gateway", "slack", "egress", "token"} {
		if strings.Contains(lower, detail) {
			t.Fatalf("refusal %q carries the detail %q", errShareRunsSenderCode, detail)
		}
	}
}

func TestServiceCreateReadOnlyShareReadsNoAgent(t *testing.T) {
	service, store := shareHarnessService(t, shareHarnessAgent("claude"))
	share, token, err := service.CreateShare(serviceTestContext("alice"), shareHarnessSessionID,
		apiv1.SessionSharePermission_SESSION_SHARE_PERMISSION_READ_ONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if share.GetSessionId() != shareHarnessSessionID || token == "" || store.tokenHash == nil {
		t.Fatalf("share = %+v (token %t), want a stored read-only share", share, token != "")
	}
}

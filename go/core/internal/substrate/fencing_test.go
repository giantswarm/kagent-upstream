package substrate

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	ateapipb "go.ate.dev/substrate/api/ateapi/v1"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"
)

type fencedSuspendFake struct {
	ateapipb.ControlClient
	requests []*ateapipb.SuspendActorRequest
}

func (f *fencedSuspendFake) SuspendActor(_ context.Context, in *ateapipb.SuspendActorRequest, _ ...grpc.CallOption) (*ateapipb.SuspendActorResponse, error) {
	f.requests = append(f.requests, in)
	return &ateapipb.SuspendActorResponse{Actor: &ateapipb.Actor{
		Metadata: &ateapipb.ResourceMetadata{Uid: "uid"},
		Status:   &ateapipb.ActorStatus{State: ateapipb.ActorState_ACTOR_STATE_SUSPENDED},
	}}, nil
}

func TestSuspendActorCarriesTheContextsFencingToken(t *testing.T) {
	fake := &fencedSuspendFake{}
	client := &Client{ControlClient: fake, cfg: Config{CallTimeout: time.Second}}

	_, err := client.SuspendActor(WithFencingToken(t.Context(), "executor-a", 7), "team-a", "actor")
	require.NoError(t, err)
	_, err = client.SuspendActor(t.Context(), "team-a", "actor")
	require.NoError(t, err)

	require.Len(t, fake.requests, 2)
	require.True(t, proto.Equal(&ateapipb.FencingToken{Holder: "executor-a", Generation: 7}, fake.requests[0].GetFencingToken()))
	require.Nil(t, fake.requests[1].GetFencingToken(), "a call without a token is sent unfenced")
}

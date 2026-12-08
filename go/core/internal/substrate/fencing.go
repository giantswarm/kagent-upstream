package substrate

import (
	"context"

	ateapipb "go.ate.dev/substrate/api/ateapi/v1"
)

type fencingTokenKey struct{}

// WithFencingToken returns a context whose SuspendActor calls carry token,
// so Substrate refuses the call with FailedPrecondition once it has recorded
// a newer token for the Actor (the Substrate line's FencingToken). Calls on a
// context without one are sent unfenced.
func WithFencingToken(ctx context.Context, holder string, generation int64) context.Context {
	return context.WithValue(ctx, fencingTokenKey{}, &ateapipb.FencingToken{Holder: holder, Generation: generation})
}

// FencingTokenFrom returns the fencing token WithFencingToken put on ctx, nil for none.
func FencingTokenFrom(ctx context.Context) *ateapipb.FencingToken {
	token, _ := ctx.Value(fencingTokenKey{}).(*ateapipb.FencingToken)
	return token
}

package serviceerrors

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kagent-dev/kagent/go/core/pkg/auth"
)

func TestAnUndecidedCheckIsUnavailableNotDenied(t *testing.T) {
	undecided := NewNotAuthorized("Not authorized", fmt.Errorf("%w: review get agents: timeout", auth.ErrReviewUnavailable))
	require.True(t, IsCode(undecided, CodeUnavailable), "undecided = %v", undecided)
	denied := NewNotAuthorized("Not authorized", errors.New("denied"))
	require.True(t, IsCode(denied, CodePermissionDenied), "denied = %v", denied)
}

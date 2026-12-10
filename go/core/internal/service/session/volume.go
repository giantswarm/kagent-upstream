package session

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
	"unicode"

	utilvalidation "k8s.io/apimachinery/pkg/util/validation"

	apiv1 "github.com/kagent-dev/kagent/go/api/gen/kagent/api/v1"
	"github.com/kagent-dev/kagent/go/core/internal/service/serviceerrors"
	"github.com/kagent-dev/kagent/go/core/internal/substrate"
)

// VolumeAdmission decides whether a caller may create a session of agent on
// the volume it names. An installation configures one; without it, every
// request that names a volume is refused, so no caller mounts a volume of its
// choosing.
type VolumeAdmission interface {
	// Admit returns what the session is admitted with when token proves that
	// caller may create a session of agent on source, and the refusal
	// otherwise.
	Admit(ctx context.Context, caller string, agent *apiv1.ResourceReference, source *apiv1.SessionVolumeSource, token string) (Admitted, error)
}

// Admitted is what an admission admits a session with.
type Admitted struct {
	// Changed are the workspace's repositories (owner/repository) that changed
	// since the volume's last sync, which the runtime fetches into the
	// session's directory.
	Changed []string
}

// WithVolumeAdmission lets sessions be created on a volume source the
// admission admits. Without one, every request that names a source or carries
// an admission token is refused.
func WithVolumeAdmission(admission VolumeAdmission) Option {
	return func(service *Service) {
		service.volumeAdmission = admission
	}
}

// CreateRequest is what a new conversation is created from.
type CreateRequest struct {
	Agent     *apiv1.ResourceReference
	RequestID string
	// Name is the optional display name. Empty leaves the conversation
	// identified by its id.
	Name string
	// VolumeSource is the workspace volume the session works in and how its
	// actor mounts it. Nil creates a session without one.
	VolumeSource *apiv1.SessionVolumeSource
	// AdmissionToken is the proof the configured admission verifies for
	// VolumeSource. It is read by the admission and nowhere else.
	AdmissionToken string
	// ToolImages run the session on the Agent's latest revision prepared with
	// them (WithToolImages). Empty runs it on that revision as it is.
	ToolImages []*apiv1.SessionToolImage
}

// admitVolume refuses a volume source the installation's admission does not
// admit. The admission token is handed to the admission and to nothing else:
// it never reaches the store or a response.
func (s *Service) admitVolume(ctx context.Context, caller string, request CreateRequest) (Admitted, error) {
	if request.VolumeSource == nil && request.AdmissionToken == "" {
		return Admitted{}, nil
	}
	if s.volumeAdmission == nil {
		return Admitted{}, serviceerrors.NewFailedPrecondition("this installation admits no Session volume", nil)
	}
	admitted, err := s.volumeAdmission.Admit(ctx, caller, request.Agent, request.VolumeSource, request.AdmissionToken)
	if _, ok := errors.AsType[*serviceerrors.Error](err); ok {
		return Admitted{}, err
	}
	if err != nil {
		return Admitted{}, serviceerrors.NewPermissionDenied("Session volume source was not admitted", err)
	}
	return admitted, nil
}

// A CSI driver is named like a Kubernetes CSIDriver object, which the CSI
// specification bounds at 63 characters; a volume handle is the driver's own
// and opaque, bounded only so a row cannot grow without limit. A source mounts
// its volume a few times at most: the session's own directory and the shared
// read-only directories.
const (
	maxCSIDriverLength    = 63
	maxVolumeHandleLength = 1024
	maxVolumeMounts       = 8
	// durableDirectory is the actor's durable directory, which its snapshot
	// holds: no volume is mounted there.
	durableDirectory = "/data"
)

// validateVolumeSource checks what the transport's protobuf rules check for a
// gRPC caller, so a direct caller of the service gets the same answer.
func validateVolumeSource(source *apiv1.SessionVolumeSource) error {
	driver := source.GetVolume().GetCsiDriver()
	if problems := utilvalidation.IsDNS1123Subdomain(driver); len(problems) > 0 || len(driver) > maxCSIDriverLength {
		return serviceerrors.NewInvalidArgument("volume_source.volume.csi_driver must be a CSI driver name of at most 63 characters", nil)
	}
	handle := source.GetVolume().GetVolumeHandle()
	if handle == "" || len(handle) > maxVolumeHandleLength || strings.ContainsFunc(handle, isSpaceOrControl) {
		return serviceerrors.NewInvalidArgument("volume_source.volume.volume_handle must be 1-1024 characters without whitespace or control characters", nil)
	}
	mounts := source.GetMounts()
	if len(mounts) == 0 || len(mounts) > maxVolumeMounts {
		return serviceerrors.NewInvalidArgument(fmt.Sprintf("volume_source.mounts must name 1-%d mounts", maxVolumeMounts), nil)
	}
	readWrite := 0
	mountPaths := make(map[string]struct{}, len(mounts))
	for _, mount := range mounts {
		if !isCleanRelativePath(mount.GetSubPath()) {
			return serviceerrors.NewInvalidArgument("volume_source.mounts[].sub_path must be a clean relative path without . or .. segments", nil)
		}
		mountPath := mount.GetMountPath()
		if !path.IsAbs(mountPath) || path.Clean(mountPath) != mountPath || mountPath == "/" || strings.ContainsFunc(mountPath, isSpaceOrControl) {
			return serviceerrors.NewInvalidArgument("volume_source.mounts[].mount_path must be a clean absolute path", nil)
		}
		if mountPath == durableDirectory || strings.HasPrefix(mountPath, durableDirectory+"/") {
			return serviceerrors.NewInvalidArgument("volume_source.mounts[].mount_path must be outside "+durableDirectory, nil)
		}
		if _, seen := mountPaths[mountPath]; seen {
			return serviceerrors.NewInvalidArgument("volume_source.mounts[].mount_path must be unique", nil)
		}
		mountPaths[mountPath] = struct{}{}
		if !mount.GetReadOnly() {
			readWrite++
		}
	}
	if readWrite > 1 {
		return serviceerrors.NewInvalidArgument("volume_source.mounts may have one read-write mount, the session's own directory", nil)
	}
	// The actor mounts the volume where every revision's ActorTemplate
	// declares it, so a source must fit that layout.
	if err := substrate.ValidateWorkspaceLayout(source); err != nil {
		return serviceerrors.NewInvalidArgument("volume_source: "+err.Error(), nil)
	}
	return nil
}

// isCleanRelativePath reports whether p names a directory below a root
// without leaving it: no leading slash, no empty, "." or ".." segment, and no
// whitespace or control characters.
func isCleanRelativePath(p string) bool {
	if p == "" || strings.ContainsFunc(p, isSpaceOrControl) {
		return false
	}
	for segment := range strings.SplitSeq(p, "/") {
		if segment == "" || segment == "." || segment == ".." {
			return false
		}
	}
	return true
}

func isSpaceOrControl(r rune) bool {
	return unicode.IsSpace(r) || unicode.IsControl(r)
}

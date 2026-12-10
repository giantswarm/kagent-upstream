package substrate

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	ateapipb "go.ate.dev/substrate/api/ateapi/v1"
	"google.golang.org/protobuf/proto"

	"github.com/kagent-dev/kagent/go/api/bootstrap"
	runtimev1 "github.com/kagent-dev/kagent/go/api/gen/kagent/runtime/v1"
	"github.com/kagent-dev/kagent/go/core/internal/translator"
	"github.com/kagent-dev/kagent/go/pkg/toolpath"
)

// SessionToolset is what a session adds to its Agent revision's runtime: tool
// images mounted after the Harness's and the canonical origins those tools
// reach.
type SessionToolset struct {
	Images             []translator.ToolImage `json:"images"`
	EgressDestinations []string               `json:"egressDestinations,omitempty"`
}

// ToolsetRevisionID identifies an Agent revision prepared with a session
// toolset. Sessions of one revision that name the same images and origins, in
// any order, share it and its ActorTemplate.
func ToolsetRevisionID(baseRevision string, toolset SessionToolset) (translator.RevisionID, error) {
	if baseRevision == "" || len(toolset.Images) == 0 {
		return translator.RevisionID{}, fmt.Errorf("a toolset revision requires a base revision and at least one tool image")
	}
	raw, err := json.Marshal(struct {
		Base string `json:"base"`
		SessionToolset
	}{Base: baseRevision, SessionToolset: toolset.canonical()})
	if err != nil {
		return translator.RevisionID{}, fmt.Errorf("encode toolset revision: %w", err)
	}
	return sha256.Sum256(raw), nil
}

// ToolsetProvenance records toolset on the provenance of the revision it was
// derived from, under the "toolset" key, beside the base revision's ID.
func ToolsetProvenance(base []byte, baseRevision string, toolset SessionToolset) ([]byte, error) {
	provenance := map[string]json.RawMessage{}
	if err := json.Unmarshal(base, &provenance); err != nil {
		return nil, fmt.Errorf("decode base revision provenance: %w", err)
	}
	if _, exists := provenance["toolset"]; exists {
		return nil, fmt.Errorf("base revision %s is a toolset revision", baseRevision)
	}
	raw, err := json.Marshal(struct {
		Base string `json:"base"`
		SessionToolset
	}{Base: baseRevision, SessionToolset: toolset.canonical()})
	if err != nil {
		return nil, fmt.Errorf("encode toolset provenance: %w", err)
	}
	provenance["toolset"] = raw
	return json.Marshal(provenance)
}

func (t SessionToolset) canonical() SessionToolset {
	images := slices.Clone(t.Images)
	slices.SortFunc(images, func(a, b translator.ToolImage) int { return strings.Compare(a.Name, b.Name) })
	destinations := slices.Clone(t.EgressDestinations)
	slices.Sort(destinations)
	return SessionToolset{Images: images, EgressDestinations: slices.Compact(destinations)}
}

// ActorTemplateWithTools derives the template of a toolset revision from its
// base revision's template: the same runtime with the session's tool images
// mounted after the Harness's, their bin directories appended to
// KAGENT_TOOL_PATHS, and the bootstrap descriptor naming bundle, the toolset
// revision's own. Server-owned metadata and status are not copied.
func ActorTemplateWithTools(base *ateapipb.ActorTemplate, agentName string, revisionID translator.RevisionID, bundle *runtimev1.BootstrapBundle, images []translator.ToolImage) (*ateapipb.ActorTemplate, error) {
	if revisionID.IsZero() {
		return nil, fmt.Errorf("runtime revision ID is required")
	}
	if err := bootstrap.ValidateBundle(bundle); err != nil {
		return nil, err
	}
	if bundle.GetRevision() != revisionID.String() {
		return nil, fmt.Errorf("bootstrap revision mismatch")
	}
	if len(base.GetContainers()) != 1 {
		return nil, fmt.Errorf("base ActorTemplate has %d containers; expected the runtime container alone", len(base.GetContainers()))
	}
	volumes, mounts, names, err := toolImageVolumes(images)
	if err != nil {
		return nil, err
	}
	template := proto.CloneOf(actorTemplateSpec(base))
	template.Metadata.Name = revisionActorTemplateName(agentName, revisionID)
	container := template.Containers[0]
	for _, volume := range volumes {
		if slices.ContainsFunc(template.Volumes, func(existing *ateapipb.Volume) bool { return existing.GetName() == volume.GetName() }) {
			return nil, fmt.Errorf("tool image %q is already mounted by the Harness", strings.TrimPrefix(volume.GetName(), toolImageVolumePrefix))
		}
	}
	template.Volumes = append(template.Volumes, volumes...)
	container.VolumeMounts = append(container.VolumeMounts, mounts...)

	descriptorAt := slices.IndexFunc(container.Env, func(variable *ateapipb.EnvVar) bool { return variable.GetName() == bootstrap.Environment })
	if descriptorAt < 0 {
		return nil, fmt.Errorf("base ActorTemplate has no bootstrap descriptor")
	}
	var descriptor bootstrap.Descriptor
	if err := json.Unmarshal([]byte(container.Env[descriptorAt].GetValue()), &descriptor); err != nil {
		return nil, fmt.Errorf("decode base bootstrap descriptor: %w", err)
	}
	descriptor.Revision, descriptor.SHA256 = revisionID.String(), bundle.GetSha256()
	if err := descriptor.Validate(); err != nil {
		return nil, err
	}
	descriptorJSON, err := json.Marshal(descriptor)
	if err != nil {
		return nil, fmt.Errorf("encode bootstrap descriptor: %w", err)
	}
	container.Env[descriptorAt].Value = string(descriptorJSON)

	toolPaths := toolpath.JoinBinDirs(names)
	if at := slices.IndexFunc(container.Env, func(variable *ateapipb.EnvVar) bool { return variable.GetName() == toolpath.EnvName }); at >= 0 {
		container.Env[at].Value = toolpath.ExtendPath(container.Env[at].GetValue(), toolPaths)
	} else {
		// Before the descriptor, where a revision with Harness tool images has it.
		container.Env = slices.Insert(container.Env, descriptorAt, &ateapipb.EnvVar{Name: toolpath.EnvName, Value: toolPaths})
	}
	if len(container.Env) > 32 {
		return nil, fmt.Errorf("runtime revision has %d environment variables with its tool images; Substrate supports at most 32", len(container.Env))
	}
	if len(template.Volumes) > 32 || len(container.VolumeMounts) > 32 {
		return nil, fmt.Errorf("runtime revision has %d volumes and %d container mounts with its tool images; Substrate supports at most 32 volumes and 32 mounts per container", len(template.Volumes), len(container.VolumeMounts))
	}
	return template, nil
}

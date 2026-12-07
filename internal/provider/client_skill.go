// Copyright groundcover 2026
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/go-openapi/runtime"
	"github.com/go-openapi/strfmt"
	"golang.org/x/mod/semver"

	"github.com/groundcover-com/groundcover-sdk-go/pkg/client/agent"
	"github.com/groundcover-com/groundcover-sdk-go/pkg/models"
	gcsdktransport "github.com/groundcover-com/groundcover-sdk-go/pkg/transport"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

const terraformProviderUserAgent = "terraform-provider-groundcover"

// Set this to the first released backend version that supports scoped writes.
const firstScopedSkillWritesVersion = ""

func (c *SdkClientWrapper) supportsScopedSkillWrites(ctx context.Context) bool {
	if c.scopedSkillWritesMinVersion == "" {
		return false
	}

	// The version belongs to the backend selected by this SDK transport.
	var result struct {
		Version string `json:"version"`
	}
	_, err := c.sdkClient.Transport.Submit(&runtime.ClientOperation{
		ID:                 "getBackendVersion",
		Method:             http.MethodGet,
		PathPattern:        "/api/system/is-latest-version",
		ProducesMediaTypes: []string{runtime.JSONMime},
		Context:            ctx,
		Params: runtime.ClientRequestWriterFunc(func(r runtime.ClientRequest, _ strfmt.Registry) error {
			return r.SetTimeout(defaultTimeout)
		}),
		Reader: runtime.ClientResponseReaderFunc(func(r runtime.ClientResponse, consumer runtime.Consumer) (any, error) {
			if r.Code() != http.StatusOK {
				return nil, fmt.Errorf("backend version lookup returned HTTP %d", r.Code())
			}
			return nil, consumer.Consume(r.Body(), &result)
		}),
	})
	if err != nil {
		tflog.Debug(ctx, "Backend version unavailable; using shared Skills endpoints")
		return false
	}
	version := "v" + strings.TrimPrefix(result.Version, "v")
	minimum := "v" + strings.TrimPrefix(c.scopedSkillWritesMinVersion, "v")
	// Deployment releases include all three components; x/mod also accepts short forms such as v2.
	return strings.Count(version, ".") >= 2 && semver.IsValid(version) && semver.IsValid(minimum) && semver.Compare(version, minimum) >= 0
}

func skillRequestOptions() []agent.ClientOption {
	return []agent.ClientOption{
		gcsdktransport.WithHeadersOverride(http.Header{
			"User-Agent": []string{terraformProviderUserAgent},
		}),
	}
}

const (
	orgSkillsPath = "/api/agent/skills/org"
	orgSkillPath  = orgSkillsPath + "/{skill_id}"
)

func (c *SdkClientWrapper) skillWriteOptions(ctx context.Context, orgPath string) ([]agent.ClientOption, bool) {
	opts := skillRequestOptions()
	if !c.supportsScopedSkillWrites(ctx) {
		return opts, false
	}
	return append(opts, func(op *runtime.ClientOperation) { op.PathPattern = orgPath }), true
}

func (c *SdkClientWrapper) CreateSkill(ctx context.Context, req *models.AgentSkillRequest) (*models.AgentSkillDetail, error) {
	tflog.Debug(ctx, "Executing SDK Call: Create Skill")
	opts, scoped := c.skillWriteOptions(ctx, orgSkillsPath)
	if scoped && req != nil {
		// The org collection sets visibility and rejects an explicit is_organizational.
		body := *req
		body.IsOrganizational = nil
		req = &body
	}
	params := agent.NewAgentCreateSkillParams().WithContext(ctx).WithTimeout(defaultTimeout).WithBody(req)
	resp, err := c.sdkClient.Agent.AgentCreateSkill(params, nil, opts...)
	if err != nil {
		return nil, handleApiError(ctx, err, "CreateSkill", skillRequestName(req))
	}
	if resp == nil || resp.Payload == nil || resp.Payload.Skill == nil {
		return nil, errors.New("create skill response payload was nil")
	}
	return resp.Payload.Skill, nil
}

func (c *SdkClientWrapper) GetSkill(ctx context.Context, id string) (*models.AgentSkillDetail, error) {
	tflog.Debug(ctx, "Executing SDK Call: Get Skill", map[string]any{"id": id})
	resp, err := c.getSkillByID(ctx, id)
	if err != nil {
		return nil, handleApiError(ctx, err, "GetSkill", id)
	}
	if resp == nil || resp.Payload == nil || resp.Payload.Skill == nil {
		return nil, errors.New("get skill response payload was nil")
	}
	return resp.Payload.Skill, nil
}

func (c *SdkClientWrapper) getSkillByID(ctx context.Context, id string) (*agent.AgentGetSkillOK, error) {
	params := agent.NewAgentGetSkillParams().WithContext(ctx).WithTimeout(defaultTimeout).WithSkillID(id)
	return c.sdkClient.Agent.AgentGetSkill(params, nil, skillRequestOptions()...)
}

func (c *SdkClientWrapper) UpdateSkill(ctx context.Context, id string, req *models.AgentSkillRequest) (*models.AgentSkillDetail, error) {
	tflog.Debug(ctx, "Executing SDK Call: Update Skill", map[string]any{"id": id})
	opts, _ := c.skillWriteOptions(ctx, orgSkillPath)
	params := agent.NewAgentUpdateSkillParams().WithContext(ctx).WithTimeout(defaultTimeout).WithSkillID(id).WithBody(req)
	resp, err := c.sdkClient.Agent.AgentUpdateSkill(params, nil, opts...)
	if err != nil {
		return nil, handleApiError(ctx, err, "UpdateSkill", skillRequestName(req))
	}
	if resp == nil || resp.Payload == nil || resp.Payload.Skill == nil {
		return nil, errors.New("update skill response payload was nil")
	}
	return resp.Payload.Skill, nil
}

func (c *SdkClientWrapper) DeleteSkill(ctx context.Context, id string) error {
	tflog.Debug(ctx, "Executing SDK Call: Delete Skill", map[string]any{"id": id})
	opts, scoped := c.skillWriteOptions(ctx, orgSkillPath)
	params := agent.NewAgentDeleteSkillParams().WithContext(ctx).WithTimeout(defaultTimeout).WithSkillID(id)
	_, err := c.sdkClient.Agent.AgentDeleteSkill(params, nil, opts...)
	if err == nil {
		return nil
	}
	var missing *agent.AgentDeleteSkillNotFound
	if scoped && errors.As(err, &missing) {
		// A server missing the scoped route can also return 404. Keep state if the shared read finds the Skill.
		_, readErr := c.getSkillByID(ctx, id)
		var missingOnRead *agent.AgentGetSkillNotFound
		if errors.As(readErr, &missingOnRead) {
			return nil
		}
		if readErr != nil {
			return fmt.Errorf("confirming deletion of Skill %q: %w", id, readErr)
		}
		return fmt.Errorf("organizational delete returned 404 but Skill %q still exists", id)
	}
	mappedErr := handleApiError(ctx, err, "DeleteSkill", id)
	if !scoped && errors.Is(mappedErr, ErrNotFound) {
		return nil
	}
	return mappedErr
}

func skillRequestName(req *models.AgentSkillRequest) string {
	if req == nil || req.Name == nil {
		return "<unknown>"
	}
	return *req.Name
}

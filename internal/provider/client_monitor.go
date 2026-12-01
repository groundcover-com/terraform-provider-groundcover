package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/go-openapi/runtime"
	"github.com/go-openapi/strfmt"
	"github.com/groundcover-com/groundcover-sdk-go/pkg/client/monitors"
	"github.com/groundcover-com/groundcover-sdk-go/pkg/models"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

func (c *SdkClientWrapper) CreateMonitor(ctx context.Context, monitorReq *models.CreateMonitorRequest) (*models.CreateMonitorResponse, error) {
	identifier := "<unknown_monitor>"
	if monitorReq != nil && monitorReq.Title != nil {
		identifier = *monitorReq.Title
	}
	isProvisioned := false
	if monitorReq != nil && monitorReq.IsProvisioned != nil {
		isProvisioned = *monitorReq.IsProvisioned
	}
	logFields := map[string]any{"title": identifier, "is_provisioned": isProvisioned}
	tflog.Debug(ctx, "Executing SDK Call: Create Monitor", logFields)

	params := monitors.NewCreateMonitorParams().
		WithContext(ctx).
		WithTimeout(defaultTimeout).
		WithBody(monitorReq)

	resp, err := c.sdkClient.Monitors.CreateMonitor(params, nil, monitors.WithContentTypeApplicationxYaml)
	if err != nil {
		return nil, handleApiError(ctx, err, "CreateMonitor", identifier)
	}

	if resp == nil {
		tflog.Error(ctx, "SDK CreateMonitor returned nil response and nil error, which is unexpected.", logFields)
		return nil, errors.New("internal SDK error: CreateMonitor returned nil response without error")
	}

	respId := "<nil_or_empty_response>"
	if resp.Payload != nil && resp.Payload.MonitorID != "" {
		respId = resp.Payload.MonitorID
	} else if resp.Payload != nil {
		tflog.Warn(ctx, "CreateMonitor response payload contained an empty MonitorID", logFields)
	} else {
		tflog.Warn(ctx, "CreateMonitor response payload was nil", logFields)
	}

	tflog.Debug(ctx, "SDK Call Successful: Create Monitor", map[string]any{"id": respId})
	return resp.Payload, nil
}

func (c *SdkClientWrapper) GetMonitor(ctx context.Context, id string) ([]byte, error) {
	logFields := map[string]any{"id": id}
	tflog.Debug(ctx, "Executing SDK Call: Get Monitor YAML", logFields)

	params := monitors.NewGetMonitorParams().
		WithContext(ctx).
		WithTimeout(defaultTimeout).
		WithID(id)

	resp, err := c.sdkClient.Monitors.GetMonitor(params, nil)
	if err != nil {
		return nil, handleApiError(ctx, err, "GetMonitor", id)
	}

	if resp == nil {
		tflog.Error(ctx, "SDK GetMonitor returned nil response and nil error, which is unexpected.", logFields)
		return nil, errors.New("internal SDK error: GetMonitor returned nil response without error")
	}

	var yamlLength int

	if resp.Payload != nil {
		yamlLength = len(resp.Payload)
	} else {
		tflog.Warn(ctx, "SDK GetMonitor returned nil payload", map[string]any{"id": id})
	}

	tflog.Debug(ctx, "SDK Call Successful: Get Monitor YAML", map[string]any{"id": id, "yaml_length": yamlLength})
	return resp.Payload, nil
}

// monitorDetailsParams writes the path param for GET /api/monitors/{id}/details,
// which the public SDK has no client method for.
type monitorDetailsParams struct {
	id string
}

func (p monitorDetailsParams) WriteToRequest(r runtime.ClientRequest, _ strfmt.Registry) error {
	if err := r.SetTimeout(defaultTimeout); err != nil {
		return err
	}
	return r.SetPathParam("id", p.id)
}

type monitorDetailsResponse struct {
	IsProvisioned bool `json:"isProvisioned"`
}

// monitorDetailsReader decodes the body as JSON itself, whatever the response Content-Type.
type monitorDetailsReader struct{}

func (monitorDetailsReader) ReadResponse(resp runtime.ClientResponse, _ runtime.Consumer) (any, error) {
	if resp.Code() != 200 {
		return nil, runtime.NewAPIError("[GET /api/monitors/{id}/details] getMonitorDetails", resp, resp.Code())
	}
	var details monitorDetailsResponse
	if err := json.NewDecoder(resp.Body()).Decode(&details); err != nil {
		return nil, fmt.Errorf("decode monitor details: %w", err)
	}
	return &details, nil
}

func (c *SdkClientWrapper) GetMonitorIsProvisioned(ctx context.Context, id string) (bool, error) {
	tflog.Debug(ctx, "Executing API Call: Get Monitor Details", map[string]any{"id": id})

	result, err := c.sdkClient.Transport.Submit(&runtime.ClientOperation{
		ID:                 "getMonitorDetails",
		Method:             "GET",
		PathPattern:        "/api/monitors/{id}/details",
		ProducesMediaTypes: []string{"application/json"},
		ConsumesMediaTypes: []string{"application/json"},
		Schemes:            []string{"https"},
		Params:             monitorDetailsParams{id: id},
		Reader:             monitorDetailsReader{},
		Context:            ctx,
	})
	if err != nil {
		return false, handleApiError(ctx, err, "GetMonitorDetails", id)
	}
	return result.(*monitorDetailsResponse).IsProvisioned, nil
}

func (c *SdkClientWrapper) UpdateMonitor(ctx context.Context, id string, monitorReq *models.UpdateMonitorRequest) error {
	identifier := "<unknown_monitor>"
	if monitorReq != nil && monitorReq.Title != nil {
		identifier = *monitorReq.Title
	}
	logFields := map[string]any{"id": id, "title": identifier}
	tflog.Debug(ctx, "Executing SDK Call: Update Monitor", logFields)

	params := monitors.NewUpdateMonitorParams().
		WithContext(ctx).
		WithTimeout(defaultTimeout).
		WithID(id).
		WithBody(monitorReq)

	_, err := c.sdkClient.Monitors.UpdateMonitor(params, nil, monitors.WithContentTypeApplicationxYaml)
	if err != nil {
		return handleApiError(ctx, err, "UpdateMonitor", id)
	}

	tflog.Debug(ctx, "SDK Call Successful: Update Monitor", logFields)
	return nil
}

func (c *SdkClientWrapper) DeleteMonitor(ctx context.Context, id string) error {
	logFields := map[string]any{"id": id}
	tflog.Debug(ctx, "Executing SDK Call: Delete Monitor", logFields)

	params := monitors.NewDeleteMonitorParams().
		WithContext(ctx).
		WithTimeout(defaultTimeout).
		WithID(id)

	_, err := c.sdkClient.Monitors.DeleteMonitor(params, nil)
	if err != nil {
		mappedErr := handleApiError(ctx, err, "DeleteMonitor", id)
		if errors.Is(mappedErr, ErrNotFound) {
			tflog.Warn(ctx, "SDK Call Result: Monitor Not Found during Delete (Idempotent Success)", logFields)
			return nil
		}
		return mappedErr
	}

	tflog.Debug(ctx, "SDK Call Successful: Delete Monitor", logFields)
	return nil
}

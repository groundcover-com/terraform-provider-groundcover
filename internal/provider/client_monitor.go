package provider

import (
	"context"
	"errors"
	"net/http"

	"github.com/go-openapi/runtime"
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

// GetMonitor returns the monitor YAML and is_provisioned from the details route.
// Backends before 2026-06 have no details route, so on a 404 it falls back to the YAML
// route and returns a nil flag; a 404 there means the monitor is gone.
func (c *SdkClientWrapper) GetMonitor(ctx context.Context, id string) ([]byte, *bool, error) {
	// Crossplane reads with an empty id before creating; the details route answers that with a 400.
	if id == "" {
		return nil, nil, ErrNotFound
	}
	params := monitors.NewGetMonitorDetailsParams().
		WithContext(ctx).
		WithTimeout(defaultTimeout).
		WithID(id)

	resp, err := c.sdkClient.Monitors.GetMonitorDetails(params, nil, notFoundWithAnyBody)
	if err == nil {
		isProvisioned := resp.Payload.IsProvisioned
		return []byte(resp.Payload.Data), &isProvisioned, nil
	}
	if err = handleApiError(ctx, err, "GetMonitorDetails", id); !errors.Is(err, ErrNotFound) {
		return nil, nil, err
	}

	yaml, err := c.getMonitorYaml(ctx, id)
	return yaml, nil, err
}

// notFoundWithAnyBody turns a 404 into a not-found error without decoding the body: a
// backend without the details route may answer with a body the SDK can't decode. The SDK
// still picks a decoder by Content-Type first, so a 404 with a type it has no decoder for
// (e.g. application/problem+json) fails instead of falling back.
func notFoundWithAnyBody(op *runtime.ClientOperation) {
	op.Reader = notFoundReader{op.Reader}
}

type notFoundReader struct{ runtime.ClientResponseReader }

func (r notFoundReader) ReadResponse(resp runtime.ClientResponse, consumer runtime.Consumer) (any, error) {
	if resp.Code() == http.StatusNotFound {
		return nil, runtime.NewAPIError("getMonitorDetails", nil, resp.Code())
	}
	return r.ClientResponseReader.ReadResponse(resp, consumer)
}

func (c *SdkClientWrapper) getMonitorYaml(ctx context.Context, id string) ([]byte, error) {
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

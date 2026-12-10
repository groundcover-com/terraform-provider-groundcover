// Copyright groundcover 2026
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"context"
	"errors"

	ingestionQuotasClient "github.com/groundcover-com/groundcover-sdk-go/pkg/client/ingestion_quotas"
	"github.com/groundcover-com/groundcover-sdk-go/pkg/models"
	"github.com/hashicorp/terraform-plugin-log/tflog"
)

func (c *SdkClientWrapper) CreateLogsQuota(ctx context.Context, req *models.IngestionQuotaRequest) (*models.IngestionQuota, error) {
	tflog.Debug(ctx, "Executing SDK Call: Create Logs Quota")
	params := ingestionQuotasClient.NewCreateLogsQuotaParams().WithContext(ctx).WithTimeout(defaultTimeout).WithBody(req)
	resp, err := c.sdkClient.IngestionQuotas.CreateLogsQuota(params, nil)
	if err != nil {
		return nil, handleApiError(ctx, err, "CreateLogsQuota", logsQuotaRequestName(req))
	}
	if resp == nil || resp.Payload == nil {
		return nil, errors.New("create logs quota response payload was nil")
	}
	return resp.Payload, nil
}

func (c *SdkClientWrapper) GetLogsQuota(ctx context.Context, id string) (*models.IngestionQuota, error) {
	tflog.Debug(ctx, "Executing SDK Call: Get Logs Quota", map[string]any{"id": id})
	params := ingestionQuotasClient.NewGetLogsQuotaParams().WithContext(ctx).WithTimeout(defaultTimeout).WithID(id)
	resp, err := c.sdkClient.IngestionQuotas.GetLogsQuota(params, nil)
	if err != nil {
		return nil, handleApiError(ctx, err, "GetLogsQuota", id)
	}
	if resp == nil || resp.Payload == nil {
		return nil, errors.New("get logs quota response payload was nil")
	}
	return resp.Payload, nil
}

func (c *SdkClientWrapper) UpdateLogsQuota(ctx context.Context, id string, req *models.IngestionQuotaRequest) (*models.IngestionQuota, error) {
	tflog.Debug(ctx, "Executing SDK Call: Update Logs Quota", map[string]any{"id": id})
	params := ingestionQuotasClient.NewUpdateLogsQuotaParams().WithContext(ctx).WithTimeout(defaultTimeout).WithID(id).WithBody(req)
	resp, err := c.sdkClient.IngestionQuotas.UpdateLogsQuota(params, nil)
	if err != nil {
		return nil, handleApiError(ctx, err, "UpdateLogsQuota", id)
	}
	if resp == nil || resp.Payload == nil {
		return nil, errors.New("update logs quota response payload was nil")
	}
	return resp.Payload, nil
}

func (c *SdkClientWrapper) DeleteLogsQuota(ctx context.Context, id string) error {
	tflog.Debug(ctx, "Executing SDK Call: Delete Logs Quota", map[string]any{"id": id})
	params := ingestionQuotasClient.NewDeleteLogsQuotaParams().WithContext(ctx).WithTimeout(defaultTimeout).WithID(id)
	_, err := c.sdkClient.IngestionQuotas.DeleteLogsQuota(params, nil)
	if err == nil {
		return nil
	}
	mappedErr := handleApiError(ctx, err, "DeleteLogsQuota", id)
	if errors.Is(mappedErr, ErrNotFound) {
		return nil
	}
	return mappedErr
}

func (c *SdkClientWrapper) GetLogsQuotaSettings(ctx context.Context) (*models.IngestionQuotaSettings, error) {
	tflog.Debug(ctx, "Executing SDK Call: Get Logs Quota Settings")
	params := ingestionQuotasClient.NewGetLogsQuotaSettingsParams().WithContext(ctx).WithTimeout(defaultTimeout)
	resp, err := c.sdkClient.IngestionQuotas.GetLogsQuotaSettings(params, nil)
	if err != nil {
		return nil, handleApiError(ctx, err, "GetLogsQuotaSettings", logsQuotaSettingsID)
	}
	if resp == nil || resp.Payload == nil {
		return nil, errors.New("get logs quota settings response payload was nil")
	}
	return resp.Payload, nil
}

func (c *SdkClientWrapper) UpdateLogsQuotaSettings(ctx context.Context, req *models.IngestionQuotaSettingsRequest) (*models.IngestionQuotaSettingsUpdated, error) {
	tflog.Debug(ctx, "Executing SDK Call: Update Logs Quota Settings")
	params := ingestionQuotasClient.NewUpdateLogsQuotaSettingsParams().WithContext(ctx).WithTimeout(defaultTimeout).WithBody(req)
	resp, err := c.sdkClient.IngestionQuotas.UpdateLogsQuotaSettings(params, nil)
	if err != nil {
		return nil, handleApiError(ctx, err, "UpdateLogsQuotaSettings", logsQuotaSettingsID)
	}
	if resp == nil || resp.Payload == nil {
		return nil, errors.New("update logs quota settings response payload was nil")
	}
	return resp.Payload, nil
}

func logsQuotaRequestName(req *models.IngestionQuotaRequest) string {
	if req == nil || req.Name == nil {
		return "<unknown>"
	}
	return *req.Name
}

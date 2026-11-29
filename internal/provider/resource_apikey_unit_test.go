// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"testing"
	"time"

	"github.com/go-openapi/strfmt"
	"github.com/groundcover-com/groundcover-sdk-go/pkg/models"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

type apiKeyMockClient struct {
	ApiClient
	keys []*models.ListAPIKeysResponseItem
}

func (m *apiKeyMockClient) ListApiKeys(_ context.Context, _ *bool, _ *bool) ([]*models.ListAPIKeysResponseItem, error) {
	return m.keys, nil
}

func TestReadApiKeyWithFutureExpiration(t *testing.T) {
	expiry := strfmt.DateTime(time.Now().Add(24 * time.Hour))
	r := &apiKeyResource{client: &apiKeyMockClient{keys: []*models.ListAPIKeysResponseItem{
		{ID: "key-id", Name: "key", ExpiredAt: expiry},
	}}}
	state := apiKeyResourceModel{Id: types.StringValue("key-id")}

	diags := r.readApiKey(context.Background(), &state)

	if len(diags) != 0 {
		t.Fatalf("readApiKey() diagnostics = %v", diags)
	}
	if state.Name.ValueString() != "key" || state.ExpiredAt.ValueString() != expiry.String() {
		t.Fatalf("state not populated: name=%q expired_at=%q", state.Name.ValueString(), state.ExpiredAt.ValueString())
	}
}

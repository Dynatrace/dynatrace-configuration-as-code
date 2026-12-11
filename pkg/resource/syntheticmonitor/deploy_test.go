//go:build unit

/*
 * @license
 * Copyright 2026 Dynatrace LLC
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 * http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package syntheticmonitor_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/api"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/synthetic"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/internal/idutils"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config/coordinate"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config/parameter"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/resource/syntheticmonitor"
)

const payload = `{"name":"my monitor","type":"HTTP"}`

var testCoordinate = coordinate.Coordinate{Project: "project", Type: string(config.SyntheticMonitorID), ConfigId: "monitor"}

type updateCall struct {
	id   string
	body string
}

// fakeClient records all calls and returns the configured responses.
type fakeClient struct {
	listResponse   api.ListResponse
	listErr        error
	createResponse api.Response
	createErr      error
	updateErrs     map[string]error

	listOptions []synthetic.ListMonitorsOptions
	createCalls []string
	updateCalls []updateCall
}

func (f *fakeClient) ListMonitors(_ context.Context, opts synthetic.ListMonitorsOptions) (api.ListResponse, error) {
	f.listOptions = append(f.listOptions, opts)
	return f.listResponse, f.listErr
}

func (f *fakeClient) CreateMonitor(_ context.Context, body []byte) (api.Response, error) {
	f.createCalls = append(f.createCalls, string(body))
	return f.createResponse, f.createErr
}

func (f *fakeClient) UpdateMonitor(_ context.Context, id string, body []byte) (api.Response, error) {
	f.updateCalls = append(f.updateCalls, updateCall{id: id, body: string(body)})
	return api.Response{}, f.updateErrs[id]
}

func newConfig(originObjectID string) *config.Config {
	return &config.Config{
		Coordinate:     testCoordinate,
		Type:           config.SyntheticMonitor{},
		OriginObjectId: originObjectID,
	}
}

func expectedPayload() string {
	return `{"externalId":"` + idutils.GenerateExternalID(testCoordinate) + `","name":"my monitor","type":"HTTP"}`
}

func listOf(objects ...string) api.ListResponse {
	resp := api.ListResponse{}
	for _, o := range objects {
		resp.Objects = append(resp.Objects, []byte(o))
	}
	return resp
}

func notFoundErr() error {
	return api.APIError{StatusCode: http.StatusNotFound}
}

func TestDeploy_CreatesMonitorIfNoneExists(t *testing.T) {
	client := &fakeClient{createResponse: api.Response{Data: []byte(`{"id":"HTTP_MONITOR-1"}`)}}

	entity, err := syntheticmonitor.NewDeployAPI(client).Deploy(t.Context(), parameter.Properties{}, payload, newConfig(""))

	require.NoError(t, err)
	assert.Equal(t, "HTTP_MONITOR-1", entity.Properties[config.IdParameter])
	assert.Equal(t, testCoordinate, entity.Coordinate)
	// the monitor is looked up by its externalId before creating it
	require.Len(t, client.listOptions, 1)
	assert.Equal(t, "externalId("+idutils.GenerateExternalID(testCoordinate)+")", client.listOptions[0].MonitorSelector)
	require.Len(t, client.createCalls, 1)
	assert.JSONEq(t, expectedPayload(), client.createCalls[0])
	assert.Empty(t, client.updateCalls)
}

func TestDeploy_UpdatesMonitorFoundByExternalID(t *testing.T) {
	client := &fakeClient{listResponse: listOf(`{"id":"HTTP_MONITOR-1","name":"my monitor"}`)}

	entity, err := syntheticmonitor.NewDeployAPI(client).Deploy(t.Context(), parameter.Properties{}, payload, newConfig(""))

	require.NoError(t, err)
	assert.Equal(t, "HTTP_MONITOR-1", entity.Properties[config.IdParameter])
	require.Len(t, client.updateCalls, 1)
	assert.Equal(t, "HTTP_MONITOR-1", client.updateCalls[0].id)
	assert.JSONEq(t, expectedPayload(), client.updateCalls[0].body)
	assert.Empty(t, client.createCalls)
}

func TestDeploy_UpdatesMonitorByOriginObjectID(t *testing.T) {
	client := &fakeClient{}

	entity, err := syntheticmonitor.NewDeployAPI(client).Deploy(t.Context(), parameter.Properties{}, payload, newConfig("HTTP_MONITOR-ORIGIN"))

	require.NoError(t, err)
	assert.Equal(t, "HTTP_MONITOR-ORIGIN", entity.Properties[config.IdParameter])
	require.Len(t, client.updateCalls, 1)
	assert.Equal(t, "HTTP_MONITOR-ORIGIN", client.updateCalls[0].id)
	assert.Empty(t, client.listOptions)
	assert.Empty(t, client.createCalls)
}

func TestDeploy_OriginObjectIDNotFound_FallsBackToExternalID(t *testing.T) {
	client := &fakeClient{
		updateErrs:   map[string]error{"HTTP_MONITOR-ORIGIN": notFoundErr()},
		listResponse: listOf(`{"id":"HTTP_MONITOR-1"}`),
	}

	entity, err := syntheticmonitor.NewDeployAPI(client).Deploy(t.Context(), parameter.Properties{}, payload, newConfig("HTTP_MONITOR-ORIGIN"))

	require.NoError(t, err)
	assert.Equal(t, "HTTP_MONITOR-1", entity.Properties[config.IdParameter])
	require.Len(t, client.updateCalls, 2)
	assert.Equal(t, "HTTP_MONITOR-1", client.updateCalls[1].id)
}

func TestDeploy_OriginObjectIDNotFound_FallsBackToCreate(t *testing.T) {
	client := &fakeClient{
		updateErrs:     map[string]error{"HTTP_MONITOR-ORIGIN": notFoundErr()},
		createResponse: api.Response{Data: []byte(`{"id":"HTTP_MONITOR-NEW"}`)},
	}

	entity, err := syntheticmonitor.NewDeployAPI(client).Deploy(t.Context(), parameter.Properties{}, payload, newConfig("HTTP_MONITOR-ORIGIN"))

	require.NoError(t, err)
	assert.Equal(t, "HTTP_MONITOR-NEW", entity.Properties[config.IdParameter])
	assert.Len(t, client.createCalls, 1)
}

func TestDeploy_Errors(t *testing.T) {
	apiErr := api.APIError{StatusCode: http.StatusBadRequest, Body: []byte(`{"error":{"constraintViolations":[{"message":"invalid location"}]}}`)}

	tests := []struct {
		name           string
		client         *fakeClient
		originObjectID string
		payload        string
		errorContains  string
	}{
		{
			name:          "invalid JSON payload",
			client:        &fakeClient{},
			payload:       `{`,
			errorContains: "failed to parse synthetic monitor payload",
		},
		{
			name:           "updating origin object fails with other error than 404",
			client:         &fakeClient{updateErrs: map[string]error{"ORIGIN": apiErr}},
			originObjectID: "ORIGIN",
			payload:        payload,
			errorContains:  "invalid location",
		},
		{
			name:          "listing fails",
			client:        &fakeClient{listErr: errors.New("list failed")},
			payload:       payload,
			errorContains: "list failed",
		},
		{
			name:          "more than one monitor with the same externalId",
			client:        &fakeClient{listResponse: listOf(`{"id":"A"}`, `{"id":"B"}`)},
			payload:       payload,
			errorContains: "found more than one synthetic monitor",
		},
		{
			name:          "updating the match fails",
			client:        &fakeClient{listResponse: listOf(`{"id":"A"}`), updateErrs: map[string]error{"A": apiErr}},
			payload:       payload,
			errorContains: "invalid location",
		},
		{
			name:          "creating fails with constraint violations",
			client:        &fakeClient{createErr: apiErr},
			payload:       payload,
			errorContains: "constraintViolations",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := syntheticmonitor.NewDeployAPI(tt.client).Deploy(t.Context(), parameter.Properties{}, tt.payload, newConfig(tt.originObjectID))

			assert.ErrorContains(t, err, tt.errorContains)
		})
	}
}

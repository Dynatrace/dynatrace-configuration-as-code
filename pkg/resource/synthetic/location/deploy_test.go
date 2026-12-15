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

package location

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/api"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/synthetic"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config/coordinate"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config/parameter"
)

const (
	locationName = "my location"
	payload      = `{"name":"my location","type":"PRIVATE"}`
)

var testCoordinate = coordinate.Coordinate{Project: "project", Type: string(config.SyntheticLocation), ConfigId: "location"}

type updateCall struct {
	id   string
	body string
}

// fakeClient records all calls and returns the configured responses.
// updateErrs is consumed one error per UpdateLocation call; once exhausted, UpdateLocation succeeds.
type fakeClient struct {
	listResponse   api.ListResponse
	listErr        error
	createResponse api.Response
	createErr      error
	updateErrs     []error

	listCalls   []synthetic.ListLocationsOptions
	createCalls []string
	updateCalls []updateCall
}

func (f *fakeClient) ListLocations(_ context.Context, opts synthetic.ListLocationsOptions) (api.ListResponse, error) {
	f.listCalls = append(f.listCalls, opts)
	return f.listResponse, f.listErr
}

func (f *fakeClient) CreateLocation(_ context.Context, body []byte) (api.Response, error) {
	f.createCalls = append(f.createCalls, string(body))
	return f.createResponse, f.createErr
}

func (f *fakeClient) UpdateLocation(_ context.Context, id string, body []byte) (api.Response, error) {
	f.updateCalls = append(f.updateCalls, updateCall{id: id, body: string(body)})
	if len(f.updateErrs) == 0 {
		return api.Response{}, nil
	}
	err := f.updateErrs[0]
	f.updateErrs = f.updateErrs[1:]
	return api.Response{}, err
}

func newConfig(originObjectID string) *config.Config {
	return &config.Config{
		Coordinate:     testCoordinate,
		Type:           config.SyntheticType{Resource: config.SyntheticLocation},
		OriginObjectId: originObjectID,
	}
}

func nameProperties() parameter.Properties {
	return parameter.Properties{config.NameParameter: locationName}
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

func TestDeploy_CreatesLocationIfNoneMatches(t *testing.T) {
	client := &fakeClient{
		listResponse:   listOf(`{"id":"SYNTHETIC_LOCATION-OTHER","name":"other"}`),
		createResponse: api.Response{Data: []byte(`{"id":"SYNTHETIC_LOCATION-1"}`)},
	}

	entity, err := NewDeployAPI(client).Deploy(t.Context(), nameProperties(), payload, newConfig(""))

	require.NoError(t, err)
	assert.Equal(t, "SYNTHETIC_LOCATION-1", entity.Properties[config.IdParameter])
	assert.Equal(t, testCoordinate, entity.Coordinate)
	assert.Equal(t, []string{payload}, client.createCalls)
	assert.Empty(t, client.updateCalls)
}

func TestDeploy_ListsOnlyPrivateLocations(t *testing.T) {
	client := &fakeClient{createResponse: api.Response{Data: []byte(`{"id":"SYNTHETIC_LOCATION-1"}`)}}

	_, err := NewDeployAPI(client).Deploy(t.Context(), nameProperties(), payload, newConfig(""))

	require.NoError(t, err)
	assert.Equal(t, []synthetic.ListLocationsOptions{{Type: "PRIVATE"}}, client.listCalls)
}

func TestDeploy_UpdatesLocationFoundByName(t *testing.T) {
	client := &fakeClient{listResponse: listOf(
		`{"id":"SYNTHETIC_LOCATION-OTHER","name":"other"}`,
		`{"id":"SYNTHETIC_LOCATION-1","name":"my location"}`,
	)}

	entity, err := NewDeployAPI(client).Deploy(t.Context(), nameProperties(), payload, newConfig(""))

	require.NoError(t, err)
	assert.Equal(t, "SYNTHETIC_LOCATION-1", entity.Properties[config.IdParameter])
	assert.Equal(t, []updateCall{{id: "SYNTHETIC_LOCATION-1", body: payload}}, client.updateCalls)
	assert.Empty(t, client.createCalls)
}

func TestDeploy_UpdatesByOriginObjectIDWithoutListing(t *testing.T) {
	client := &fakeClient{}

	entity, err := NewDeployAPI(client).Deploy(t.Context(), nameProperties(), payload, newConfig("SYNTHETIC_LOCATION-ORIGIN"))

	require.NoError(t, err)
	assert.Equal(t, "SYNTHETIC_LOCATION-ORIGIN", entity.Properties[config.IdParameter])
	assert.Equal(t, []updateCall{{id: "SYNTHETIC_LOCATION-ORIGIN", body: payload}}, client.updateCalls)
	assert.Empty(t, client.listCalls)
	assert.Empty(t, client.createCalls)
}

func TestDeploy_UnknownOriginObjectID_FallsBackToName(t *testing.T) {
	client := &fakeClient{
		listResponse: listOf(`{"id":"SYNTHETIC_LOCATION-1","name":"my location"}`),
		updateErrs:   []error{notFoundErr()},
	}

	entity, err := NewDeployAPI(client).Deploy(t.Context(), nameProperties(), payload, newConfig("SYNTHETIC_LOCATION-GONE"))

	require.NoError(t, err)
	assert.Equal(t, "SYNTHETIC_LOCATION-1", entity.Properties[config.IdParameter])
	assert.Equal(t, []updateCall{
		{id: "SYNTHETIC_LOCATION-GONE", body: payload},
		{id: "SYNTHETIC_LOCATION-1", body: payload},
	}, client.updateCalls)
}

func TestDeploy_UnknownOriginObjectID_FallsBackToCreate(t *testing.T) {
	client := &fakeClient{
		createResponse: api.Response{Data: []byte(`{"id":"SYNTHETIC_LOCATION-1"}`)},
		updateErrs:     []error{notFoundErr()},
	}

	entity, err := NewDeployAPI(client).Deploy(t.Context(), nameProperties(), payload, newConfig("SYNTHETIC_LOCATION-GONE"))

	require.NoError(t, err)
	assert.Equal(t, "SYNTHETIC_LOCATION-1", entity.Properties[config.IdParameter])
	assert.Len(t, client.createCalls, 1)
}

func TestDeploy_Errors(t *testing.T) {
	apiErr := api.APIError{StatusCode: http.StatusBadRequest, Body: []byte(`{"error":{"constraintViolations":[{"message":"invalid node"}]}}`)}

	tests := []struct {
		name           string
		client         *fakeClient
		properties     parameter.Properties
		originObjectID string
		errorContains  string
	}{
		{
			name:          "missing name",
			client:        &fakeClient{},
			properties:    parameter.Properties{},
			errorContains: "missing `name`",
		},
		{
			name:           "updating by originObjectId fails with other error than 404",
			client:         &fakeClient{updateErrs: []error{apiErr}},
			properties:     nameProperties(),
			originObjectID: "SYNTHETIC_LOCATION-ORIGIN",
			errorContains:  "invalid node",
		},
		{
			name:          "listing fails",
			client:        &fakeClient{listErr: errors.New("list failed")},
			properties:    nameProperties(),
			errorContains: "list failed",
		},
		{
			name:          "listed location is invalid JSON",
			client:        &fakeClient{listResponse: listOf(`{`)},
			properties:    nameProperties(),
			errorContains: "failed to unmarshal synthetic location",
		},
		{
			name: "more than one location with the same name",
			client: &fakeClient{listResponse: listOf(
				`{"id":"A","name":"my location"}`,
				`{"id":"B","name":"my location"}`,
			)},
			properties:    nameProperties(),
			errorContains: "found more than one synthetic location with name",
		},
		{
			name: "updating location found by name fails",
			client: &fakeClient{
				listResponse: listOf(`{"id":"A","name":"my location"}`),
				updateErrs:   []error{apiErr},
			},
			properties:    nameProperties(),
			errorContains: "invalid node",
		},
		{
			name:          "creating fails with constraint violations",
			client:        &fakeClient{createErr: apiErr},
			properties:    nameProperties(),
			errorContains: "constraintViolations",
		},
		{
			name:          "create response is invalid JSON",
			client:        &fakeClient{createResponse: api.Response{Data: []byte(`{`)}},
			properties:    nameProperties(),
			errorContains: "failed to unmarshal create response",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewDeployAPI(tt.client).Deploy(t.Context(), tt.properties, payload, newConfig(tt.originObjectID))

			assert.ErrorContains(t, err, tt.errorContains)
		})
	}
}

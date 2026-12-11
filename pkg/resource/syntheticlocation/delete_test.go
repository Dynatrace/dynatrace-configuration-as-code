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

package syntheticlocation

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
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/delete/pointer"
)

// fakeDeleteClient records all calls; deleteErrs maps a location id to the error DeleteLocation returns for it.
type fakeDeleteClient struct {
	listResponse api.ListResponse
	listErr      error
	deleteErrs   map[string]error

	listCalls   []synthetic.ListLocationsOptions
	deleteCalls []string
}

func (f *fakeDeleteClient) ListLocations(_ context.Context, opts synthetic.ListLocationsOptions) (api.ListResponse, error) {
	f.listCalls = append(f.listCalls, opts)
	return f.listResponse, f.listErr
}

func (f *fakeDeleteClient) DeleteLocation(_ context.Context, id string) error {
	f.deleteCalls = append(f.deleteCalls, id)
	return f.deleteErrs[id]
}

var privateLocationsOnly = []synthetic.ListLocationsOptions{{Type: "PRIVATE"}}

func byName(name string) pointer.DeletePointer {
	return pointer.DeletePointer{Type: string(config.SyntheticLocationID), Identifier: name}
}

func byObjectID(id string) pointer.DeletePointer {
	return pointer.DeletePointer{Type: string(config.SyntheticLocationID), OriginObjectId: id}
}

func badRequestErr() error {
	return api.APIError{StatusCode: http.StatusBadRequest}
}

func TestDelete_NoEntries_DoesNothing(t *testing.T) {
	c := &fakeDeleteClient{}

	err := NewDeleter(c).Delete(t.Context(), nil)

	require.NoError(t, err)
	assert.Empty(t, c.listCalls)
	assert.Empty(t, c.deleteCalls)
}

func TestDelete_ByObjectID_DeletesWithoutListing(t *testing.T) {
	c := &fakeDeleteClient{}

	err := NewDeleter(c).Delete(t.Context(), []pointer.DeletePointer{byObjectID("loc-1")})

	require.NoError(t, err)
	assert.Empty(t, c.listCalls)
	assert.Equal(t, []string{"loc-1"}, c.deleteCalls)
}

func TestDelete_ByName_DeletesPrivateLocationWithThatName(t *testing.T) {
	c := &fakeDeleteClient{listResponse: listOf(`{"id":"loc-1","name":"other"}`, `{"id":"loc-2","name":"my location"}`)}

	err := NewDeleter(c).Delete(t.Context(), []pointer.DeletePointer{byName("my location")})

	require.NoError(t, err)
	assert.Equal(t, privateLocationsOnly, c.listCalls)
	assert.Equal(t, []string{"loc-2"}, c.deleteCalls)
}

func TestDelete_ByName_NoMatch_DeletesNothing(t *testing.T) {
	c := &fakeDeleteClient{listResponse: listOf(`{"id":"loc-1","name":"other"}`)}

	err := NewDeleter(c).Delete(t.Context(), []pointer.DeletePointer{byName("my location")})

	require.NoError(t, err)
	assert.Empty(t, c.deleteCalls)
}

func TestDelete_NotFound_IsTreatedAsAlreadyDeleted(t *testing.T) {
	c := &fakeDeleteClient{deleteErrs: map[string]error{"loc-1": notFoundErr()}}

	err := NewDeleter(c).Delete(t.Context(), []pointer.DeletePointer{byObjectID("loc-1")})

	require.NoError(t, err)
	assert.Equal(t, []string{"loc-1"}, c.deleteCalls)
}

func TestDelete_ContinuesAfterFailedEntry(t *testing.T) {
	c := &fakeDeleteClient{deleteErrs: map[string]error{"loc-1": badRequestErr()}}

	err := NewDeleter(c).Delete(t.Context(), []pointer.DeletePointer{byObjectID("loc-1"), byObjectID("loc-2")})

	assert.ErrorContains(t, err, "failed to delete 1 synthetic location(s)")
	assert.Equal(t, []string{"loc-1", "loc-2"}, c.deleteCalls)
}

func TestDelete_Errors(t *testing.T) {
	tests := []struct {
		name            string
		client          *fakeDeleteClient
		dp              pointer.DeletePointer
		wantDeleteCalls []string
	}{
		{
			name:   "list fails",
			client: &fakeDeleteClient{listErr: errors.New("list failed")},
			dp:     byName("my location"),
		},
		{
			name:   "listed location is invalid JSON",
			client: &fakeDeleteClient{listResponse: listOf(`not json`)},
			dp:     byName("my location"),
		},
		{
			name:   "more than one location with the name",
			client: &fakeDeleteClient{listResponse: listOf(`{"id":"loc-1","name":"my location"}`, `{"id":"loc-2","name":"my location"}`)},
			dp:     byName("my location"),
		},
		{
			name:            "delete fails",
			client:          &fakeDeleteClient{deleteErrs: map[string]error{"loc-1": badRequestErr()}},
			dp:              byObjectID("loc-1"),
			wantDeleteCalls: []string{"loc-1"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := NewDeleter(tt.client).Delete(t.Context(), []pointer.DeletePointer{tt.dp})

			assert.Error(t, err)
			assert.Equal(t, tt.wantDeleteCalls, tt.client.deleteCalls)
		})
	}
}

func TestDeleteSingle_ReturnsAPIError(t *testing.T) {
	c := &fakeDeleteClient{deleteErrs: map[string]error{"loc-1": badRequestErr()}}

	err := NewDeleter(c).deleteSingle(t.Context(), byObjectID("loc-1"))

	// the API error must be part of the returned error, so that the user sees why the deletion failed
	var apiErr api.APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
	assert.ErrorContains(t, err, "loc-1")
}

func TestDeleteAll_DeletesAllPrivateLocations(t *testing.T) {
	c := &fakeDeleteClient{listResponse: listOf(`{"id":"loc-1","name":"a"}`, `{"id":"loc-2","name":"b"}`)}

	err := NewDeleter(c).DeleteAll(t.Context())

	require.NoError(t, err)
	assert.Equal(t, privateLocationsOnly, c.listCalls)
	assert.Equal(t, []string{"loc-1", "loc-2"}, c.deleteCalls)
}

func TestDeleteAll_NotFound_IsTreatedAsAlreadyDeleted(t *testing.T) {
	c := &fakeDeleteClient{
		listResponse: listOf(`{"id":"loc-1","name":"a"}`),
		deleteErrs:   map[string]error{"loc-1": notFoundErr()},
	}

	err := NewDeleter(c).DeleteAll(t.Context())

	require.NoError(t, err)
}

func TestDeleteAll_ContinuesAfterFailedDeletion(t *testing.T) {
	c := &fakeDeleteClient{
		listResponse: listOf(`{"id":"loc-1","name":"a"}`, `{"id":"loc-2","name":"b"}`),
		deleteErrs:   map[string]error{"loc-1": badRequestErr()},
	}

	err := NewDeleter(c).DeleteAll(t.Context())

	assert.ErrorContains(t, err, "failed to delete 1 synthetic location(s)")
	assert.Equal(t, []string{"loc-1", "loc-2"}, c.deleteCalls)
}

func TestDeleteAll_ListErrors(t *testing.T) {
	tests := []struct {
		name   string
		client *fakeDeleteClient
	}{
		{"list fails", &fakeDeleteClient{listErr: errors.New("list failed")}},
		{"listed location is invalid JSON", &fakeDeleteClient{listResponse: listOf(`not json`)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := NewDeleter(tt.client).DeleteAll(t.Context())

			assert.Error(t, err)
			assert.Empty(t, tt.client.deleteCalls)
		})
	}
}

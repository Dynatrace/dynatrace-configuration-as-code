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
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/delete/pointer"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/resource/syntheticmonitor"
)

// fakeDeleteClient records all calls; deleteErrs maps a monitor id to the error DeleteMonitor returns for it.
type fakeDeleteClient struct {
	listResponse api.ListResponse
	listErr      error
	deleteErrs   map[string]error

	listCalls   []synthetic.ListMonitorsOptions
	deleteCalls []string
}

func (f *fakeDeleteClient) ListMonitors(_ context.Context, opts synthetic.ListMonitorsOptions) (api.ListResponse, error) {
	f.listCalls = append(f.listCalls, opts)
	return f.listResponse, f.listErr
}

func (f *fakeDeleteClient) DeleteMonitor(_ context.Context, id string) error {
	f.deleteCalls = append(f.deleteCalls, id)
	return f.deleteErrs[id]
}

func byCoordinate() pointer.DeletePointer {
	return pointer.DeletePointer{Project: testCoordinate.Project, Type: testCoordinate.Type, Identifier: testCoordinate.ConfigId}
}

func byObjectID(id string) pointer.DeletePointer {
	return pointer.DeletePointer{Type: string(config.SyntheticMonitorID), OriginObjectId: id}
}

func badRequestErr() error {
	return api.APIError{StatusCode: http.StatusBadRequest}
}

func TestDelete_NoEntries_DoesNothing(t *testing.T) {
	c := &fakeDeleteClient{}

	err := syntheticmonitor.NewDeleter(c).Delete(t.Context(), nil)

	require.NoError(t, err)
	assert.Empty(t, c.listCalls)
	assert.Empty(t, c.deleteCalls)
}

func TestDelete_ByObjectID_DeletesWithoutListing(t *testing.T) {
	c := &fakeDeleteClient{}

	err := syntheticmonitor.NewDeleter(c).Delete(t.Context(), []pointer.DeletePointer{byObjectID("mon-1")})

	require.NoError(t, err)
	assert.Empty(t, c.listCalls)
	assert.Equal(t, []string{"mon-1"}, c.deleteCalls)
}

func TestDelete_ByCoordinate_DeletesMonitorFoundByExternalID(t *testing.T) {
	c := &fakeDeleteClient{listResponse: listOf(`{"id":"mon-1"}`)}

	err := syntheticmonitor.NewDeleter(c).Delete(t.Context(), []pointer.DeletePointer{byCoordinate()})

	require.NoError(t, err)
	wantSelector := "externalId(" + idutils.GenerateExternalID(testCoordinate) + ")"
	assert.Equal(t, []synthetic.ListMonitorsOptions{{MonitorSelector: wantSelector}}, c.listCalls)
	assert.Equal(t, []string{"mon-1"}, c.deleteCalls)
}

func TestDelete_ByCoordinate_NoMatch_DeletesNothing(t *testing.T) {
	c := &fakeDeleteClient{listResponse: listOf()}

	err := syntheticmonitor.NewDeleter(c).Delete(t.Context(), []pointer.DeletePointer{byCoordinate()})

	require.NoError(t, err)
	assert.Empty(t, c.deleteCalls)
}

func TestDelete_NotFound_IsTreatedAsAlreadyDeleted(t *testing.T) {
	c := &fakeDeleteClient{deleteErrs: map[string]error{"mon-1": notFoundErr()}}

	err := syntheticmonitor.NewDeleter(c).Delete(t.Context(), []pointer.DeletePointer{byObjectID("mon-1")})

	require.NoError(t, err)
	assert.Equal(t, []string{"mon-1"}, c.deleteCalls)
}

func TestDelete_ContinuesAfterFailedEntry(t *testing.T) {
	c := &fakeDeleteClient{deleteErrs: map[string]error{"mon-1": badRequestErr()}}

	err := syntheticmonitor.NewDeleter(c).Delete(t.Context(), []pointer.DeletePointer{byObjectID("mon-1"), byObjectID("mon-2")})

	assert.ErrorContains(t, err, "failed to delete 1 synthetic monitor(s)")
	assert.Equal(t, []string{"mon-1", "mon-2"}, c.deleteCalls)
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
			dp:     byCoordinate(),
		},
		{
			name:   "listed monitor is invalid JSON",
			client: &fakeDeleteClient{listResponse: listOf(`not json`)},
			dp:     byCoordinate(),
		},
		{
			name:   "more than one monitor with the externalId",
			client: &fakeDeleteClient{listResponse: listOf(`{"id":"mon-1"}`, `{"id":"mon-2"}`)},
			dp:     byCoordinate(),
		},
		{
			name:            "delete fails",
			client:          &fakeDeleteClient{deleteErrs: map[string]error{"mon-1": badRequestErr()}},
			dp:              byObjectID("mon-1"),
			wantDeleteCalls: []string{"mon-1"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := syntheticmonitor.NewDeleter(tt.client).Delete(t.Context(), []pointer.DeletePointer{tt.dp})

			assert.Error(t, err)
			assert.Equal(t, tt.wantDeleteCalls, tt.client.deleteCalls)
		})
	}
}

func TestDeleteAll_DeletesAllMonitors(t *testing.T) {
	c := &fakeDeleteClient{listResponse: listOf(`{"id":"mon-1"}`, `{"id":"mon-2"}`)}

	err := syntheticmonitor.NewDeleter(c).DeleteAll(t.Context())

	require.NoError(t, err)
	assert.Equal(t, []synthetic.ListMonitorsOptions{{}}, c.listCalls)
	assert.Equal(t, []string{"mon-1", "mon-2"}, c.deleteCalls)
}

func TestDeleteAll_NotFound_IsTreatedAsAlreadyDeleted(t *testing.T) {
	c := &fakeDeleteClient{
		listResponse: listOf(`{"id":"mon-1"}`),
		deleteErrs:   map[string]error{"mon-1": notFoundErr()},
	}

	err := syntheticmonitor.NewDeleter(c).DeleteAll(t.Context())

	require.NoError(t, err)
}

func TestDeleteAll_ContinuesAfterFailedDeletion(t *testing.T) {
	c := &fakeDeleteClient{
		listResponse: listOf(`{"id":"mon-1"}`, `{"id":"mon-2"}`),
		deleteErrs:   map[string]error{"mon-1": badRequestErr()},
	}

	err := syntheticmonitor.NewDeleter(c).DeleteAll(t.Context())

	assert.ErrorContains(t, err, "failed to delete 1 synthetic monitor(s)")
	assert.Equal(t, []string{"mon-1", "mon-2"}, c.deleteCalls)
}

func TestDeleteAll_ListErrors(t *testing.T) {
	tests := []struct {
		name   string
		client *fakeDeleteClient
	}{
		{"list fails", &fakeDeleteClient{listErr: errors.New("list failed")}},
		{"listed monitor is invalid JSON", &fakeDeleteClient{listResponse: listOf(`not json`)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := syntheticmonitor.NewDeleter(tt.client).DeleteAll(t.Context())

			assert.Error(t, err)
			assert.Empty(t, tt.client.deleteCalls)
		})
	}
}

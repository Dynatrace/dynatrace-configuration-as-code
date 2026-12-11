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

package delete_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	libAPI "github.com/dynatrace/dynatrace-configuration-as-code-core/api"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/synthetic"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/internal/featureflags"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/api"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/client"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/delete"
)

// deletionLog is shared by the synthetic fakes to record the deletions of both types.
type deletionLog struct {
	deleted []string
}

type fakeSyntheticMonitorClient struct {
	log      *deletionLog
	monitors libAPI.ListResponse
}

func (f fakeSyntheticMonitorClient) ListMonitors(context.Context, synthetic.ListMonitorsOptions) (libAPI.ListResponse, error) {
	return f.monitors, nil
}

func (f fakeSyntheticMonitorClient) GetMonitor(context.Context, string) (libAPI.Response, error) {
	return libAPI.Response{}, assert.AnError
}

func (f fakeSyntheticMonitorClient) CreateMonitor(context.Context, []byte) (libAPI.Response, error) {
	return libAPI.Response{}, assert.AnError
}

func (f fakeSyntheticMonitorClient) UpdateMonitor(context.Context, string, []byte) (libAPI.Response, error) {
	return libAPI.Response{}, assert.AnError
}

func (f fakeSyntheticMonitorClient) DeleteMonitor(_ context.Context, id string) error {
	f.log.deleted = append(f.log.deleted, "monitor:"+id)
	return nil
}

type fakeSyntheticLocationClient struct {
	log       *deletionLog
	locations libAPI.ListResponse
}

func (f fakeSyntheticLocationClient) ListLocations(context.Context, synthetic.ListLocationsOptions) (libAPI.ListResponse, error) {
	return f.locations, nil
}

func (f fakeSyntheticLocationClient) GetLocation(context.Context, string) (libAPI.Response, error) {
	return libAPI.Response{}, assert.AnError
}

func (f fakeSyntheticLocationClient) CreateLocation(context.Context, []byte) (libAPI.Response, error) {
	return libAPI.Response{}, assert.AnError
}

func (f fakeSyntheticLocationClient) UpdateLocation(context.Context, string, []byte) (libAPI.Response, error) {
	return libAPI.Response{}, assert.AnError
}

func (f fakeSyntheticLocationClient) DeleteLocation(_ context.Context, id string) error {
	f.log.deleted = append(f.log.deleted, "location:"+id)
	return nil
}

func syntheticClientSet(l *deletionLog) client.ClientSet {
	return client.ClientSet{
		SyntheticMonitorClient: fakeSyntheticMonitorClient{log: l, monitors: libAPI.ListResponse{Objects: [][]byte{[]byte(`{"id":"mon-1"}`)}}},
		SyntheticLocationClient: fakeSyntheticLocationClient{log: l, locations: libAPI.ListResponse{Objects: [][]byte{
			[]byte(`{"id":"loc-1","name":"my location"}`),
		}}},
	}
}

func syntheticDeleteEntries() delete.DeleteEntries {
	return delete.DeleteEntries{
		string(config.SyntheticLocationID): {{Type: string(config.SyntheticLocationID), OriginObjectId: "loc-1"}},
		string(config.SyntheticMonitorID):  {{Type: string(config.SyntheticMonitorID), OriginObjectId: "mon-1"}},
	}
}

func TestDelete_SyntheticV2(t *testing.T) {
	t.Run("With enabled FF, monitors and locations are deleted", func(t *testing.T) {
		t.Setenv(featureflags.SyntheticV2.EnvName(), "true")
		l := &deletionLog{}

		err := delete.Configs(t.Context(), syntheticClientSet(l), syntheticDeleteEntries())

		require.NoError(t, err)
		assert.ElementsMatch(t, []string{"monitor:mon-1", "location:loc-1"}, l.deleted)
	})

	t.Run("With enabled FF, location is deleted by name", func(t *testing.T) {
		t.Setenv(featureflags.SyntheticV2.EnvName(), "true")
		l := &deletionLog{}
		entries := delete.DeleteEntries{
			string(config.SyntheticLocationID): {{Type: string(config.SyntheticLocationID), Identifier: "my location"}},
		}

		err := delete.Configs(t.Context(), syntheticClientSet(l), entries)

		require.NoError(t, err)
		assert.Equal(t, []string{"location:loc-1"}, l.deleted)
	})

	t.Run("With disabled FF, nothing is deleted", func(t *testing.T) {
		t.Setenv(featureflags.SyntheticV2.EnvName(), "false")
		l := &deletionLog{}

		err := delete.Configs(t.Context(), syntheticClientSet(l), syntheticDeleteEntries())

		require.NoError(t, err)
		assert.Empty(t, l.deleted)
	})
}

func TestDeleteAll_SyntheticV2(t *testing.T) {
	t.Run("With enabled FF, monitors and locations are deleted", func(t *testing.T) {
		t.Setenv(featureflags.SyntheticV2.EnvName(), "true")
		l := &deletionLog{}

		err := delete.All(t.Context(), syntheticClientSet(l), api.APIs{})

		require.NoError(t, err)
		assert.ElementsMatch(t, []string{"monitor:mon-1", "location:loc-1"}, l.deleted)
	})

	t.Run("With disabled FF, nothing is deleted", func(t *testing.T) {
		t.Setenv(featureflags.SyntheticV2.EnvName(), "false")
		l := &deletionLog{}

		err := delete.All(t.Context(), syntheticClientSet(l), api.APIs{})

		require.NoError(t, err)
		assert.Empty(t, l.deleted)
	})
}

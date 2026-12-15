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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/api"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/synthetic"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config/coordinate"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config/parameter/value"
)

type fakeDownloadClient struct {
	listResponse api.ListResponse
	listErr      error
	getData      map[string]string
	getErrs      map[string]error

	listCalls []synthetic.ListLocationsOptions
	getCalls  []string
}

func (f *fakeDownloadClient) ListLocations(_ context.Context, opts synthetic.ListLocationsOptions) (api.ListResponse, error) {
	f.listCalls = append(f.listCalls, opts)
	return f.listResponse, f.listErr
}

func (f *fakeDownloadClient) GetLocation(_ context.Context, id string) (api.Response, error) {
	f.getCalls = append(f.getCalls, id)
	return api.Response{Data: []byte(f.getData[id])}, f.getErrs[id]
}

func downloadedLocations(t *testing.T, client *fakeDownloadClient) []config.Config {
	t.Helper()
	result, err := NewDownloadAPI(client).Download(t.Context(), "project")
	require.NoError(t, err)
	return result[string(config.SyntheticLocation)]
}

func templateContent(t *testing.T, c config.Config) string {
	t.Helper()
	content, err := c.Template.Content()
	require.NoError(t, err)
	return content
}

func TestDownload_GetsEachPrivateLocation(t *testing.T) {
	client := &fakeDownloadClient{
		listResponse: listOf(`{"id":"SYNTHETIC_LOCATION-1","name":"a"}`, `{"id":"SYNTHETIC_LOCATION-2","name":"b"}`),
		getData: map[string]string{
			"SYNTHETIC_LOCATION-1": `{"id":"SYNTHETIC_LOCATION-1","name":"a"}`,
			"SYNTHETIC_LOCATION-2": `{"id":"SYNTHETIC_LOCATION-2","name":"b"}`,
		},
	}

	configs := downloadedLocations(t, client)

	assert.Len(t, configs, 2)
	assert.Equal(t, []synthetic.ListLocationsOptions{{Type: "PRIVATE"}}, client.listCalls, "public locations are not downloaded")
	assert.Equal(t, []string{"SYNTHETIC_LOCATION-1", "SYNTHETIC_LOCATION-2"}, client.getCalls)
}

func TestDownload_CreatesConfigFromLocation(t *testing.T) {
	client := &fakeDownloadClient{
		listResponse: listOf(`{"id":"SYNTHETIC_LOCATION-1","name":"my location"}`),
		getData: map[string]string{
			"SYNTHETIC_LOCATION-1": `{"id":"SYNTHETIC_LOCATION-1","name":"my location","type":"PRIVATE","latitude":48.3,"countryName":"Austria"}`,
		},
	}

	configs := downloadedLocations(t, client)

	require.Len(t, configs, 1)
	c := configs[0]
	assert.Equal(t, coordinate.Coordinate{Project: "project", Type: string(config.SyntheticLocation), ConfigId: "SYNTHETIC_LOCATION-1"}, c.Coordinate)
	assert.Equal(t, "SYNTHETIC_LOCATION-1", c.OriginObjectId)
	assert.Equal(t, config.SyntheticType{Resource: config.SyntheticLocation}, c.Type)
	assert.Equal(t, &value.ValueParameter{Value: "my location"}, c.Parameters[config.NameParameter])
	// id is removed, the name is parameterized, and computed fields are kept.
	assert.JSONEq(t, `{"name":"{{.name}}","type":"PRIVATE","latitude":48.3,"countryName":"Austria"}`, templateContent(t, c))
}

func TestDownload_EscapesGoTemplating(t *testing.T) {
	client := &fakeDownloadClient{
		listResponse: listOf(`{"id":"SYNTHETIC_LOCATION-1"}`),
		getData:      map[string]string{"SYNTHETIC_LOCATION-1": `{"name":"{{ value }}","description":"{{ value }}"}`},
	}

	configs := downloadedLocations(t, client)

	require.Len(t, configs, 1)
	// The name parameter keeps the original value, as parameter values are not rendered as Go templates.
	assert.Equal(t, &value.ValueParameter{Value: "{{ value }}"}, configs[0].Parameters[config.NameParameter])
	assert.JSONEq(t, "{\"name\":\"{{.name}}\",\"description\":\"{{`{{`}} value {{`}}`}}\"}", templateContent(t, configs[0]))
}

func TestDownload_SkipsLocationsThatCanNotBeDownloaded(t *testing.T) {
	client := &fakeDownloadClient{
		listResponse: listOf(`{"id":"GET_FAILS"}`, `{"id":"NO_NAME"}`, `{"id":"INVALID_JSON"}`, `{"id":"OK"}`),
		getData: map[string]string{
			"NO_NAME":      `{"type":"PRIVATE"}`,
			"INVALID_JSON": `{`,
			"OK":           `{"name":"ok"}`,
		},
		getErrs: map[string]error{"GET_FAILS": errors.New("get failed")},
	}

	configs := downloadedLocations(t, client)

	require.Len(t, configs, 1)
	assert.Equal(t, "OK", configs[0].OriginObjectId)
}

func TestDownload_ListError_ReturnsNoConfigsAndNoError(t *testing.T) {
	client := &fakeDownloadClient{listErr: errors.New("list failed")}

	result, err := NewDownloadAPI(client).Download(t.Context(), "project")

	assert.NoError(t, err)
	assert.Empty(t, result)
	assert.Empty(t, client.getCalls)
}

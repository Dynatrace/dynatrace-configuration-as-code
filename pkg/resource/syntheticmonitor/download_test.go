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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/api"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/synthetic"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config/coordinate"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/resource/syntheticmonitor"
)

type fakeDownloadClient struct {
	listResponse api.ListResponse
	listErr      error
	getData      map[string]string
	getErrs      map[string]error

	listCalls []synthetic.ListMonitorsOptions
	getCalls  []string
}

func (f *fakeDownloadClient) ListMonitors(_ context.Context, opts synthetic.ListMonitorsOptions) (api.ListResponse, error) {
	f.listCalls = append(f.listCalls, opts)
	return f.listResponse, f.listErr
}

func (f *fakeDownloadClient) GetMonitor(_ context.Context, id string) (api.Response, error) {
	f.getCalls = append(f.getCalls, id)
	return api.Response{Data: []byte(f.getData[id])}, f.getErrs[id]
}

func downloadedMonitors(t *testing.T, client *fakeDownloadClient) []config.Config {
	t.Helper()
	result, err := syntheticmonitor.NewDownloadAPI(client).Download(t.Context(), "project")
	require.NoError(t, err)
	return result[string(config.SyntheticMonitorID)]
}

func templateContent(t *testing.T, c config.Config) string {
	t.Helper()
	content, err := c.Template.Content()
	require.NoError(t, err)
	return content
}

func TestDownload_GetsEachListedMonitor(t *testing.T) {
	client := &fakeDownloadClient{
		listResponse: listOf(`{"id":"HTTP_MONITOR-1","name":"a"}`, `{"id":"HTTP_MONITOR-2","name":"b"}`),
		getData: map[string]string{
			"HTTP_MONITOR-1": `{"id":"HTTP_MONITOR-1","name":"a"}`,
			"HTTP_MONITOR-2": `{"id":"HTTP_MONITOR-2","name":"b"}`,
		},
	}

	configs := downloadedMonitors(t, client)

	assert.Len(t, configs, 2)
	assert.Equal(t, []synthetic.ListMonitorsOptions{{}}, client.listCalls, "all monitors are listed without a selector")
	assert.Equal(t, []string{"HTTP_MONITOR-1", "HTTP_MONITOR-2"}, client.getCalls)
}

func TestDownload_CreatesConfigFromMonitor(t *testing.T) {
	client := &fakeDownloadClient{
		listResponse: listOf(`{"id":"HTTP_MONITOR-1","name":"my monitor"}`),
		getData: map[string]string{
			"HTTP_MONITOR-1": `{"id":"HTTP_MONITOR-1","externalId":"ext","name":"my monitor","type":"HTTP","modificationTimestamp":123}`,
		},
	}

	configs := downloadedMonitors(t, client)

	require.Len(t, configs, 1)
	c := configs[0]
	assert.Equal(t, coordinate.Coordinate{Project: "project", Type: string(config.SyntheticMonitorID), ConfigId: "HTTP_MONITOR-1"}, c.Coordinate)
	assert.Equal(t, "HTTP_MONITOR-1", c.OriginObjectId)
	assert.Equal(t, config.SyntheticMonitor{}, c.Type)
	assert.Empty(t, c.Parameters)
	// id and externalId are removed; everything else, including computed fields, is kept unchanged.
	assert.JSONEq(t, `{"name":"my monitor","type":"HTTP","modificationTimestamp":123}`, templateContent(t, c))
}

func TestDownload_SkipsMonitorsThatCanNotBeDownloaded(t *testing.T) {
	client := &fakeDownloadClient{
		listResponse: listOf(`{"id":"GET_FAILS"}`, `{"id":"INVALID_JSON"}`, `{"id":"OK"}`),
		getData: map[string]string{
			"INVALID_JSON": `{`,
			"OK":           `{"name":"ok"}`,
		},
		getErrs: map[string]error{"GET_FAILS": errors.New("get failed")},
	}

	configs := downloadedMonitors(t, client)

	require.Len(t, configs, 1)
	assert.Equal(t, "OK", configs[0].OriginObjectId)
}

func TestDownload_ListError_ReturnsNoConfigsAndNoError(t *testing.T) {
	client := &fakeDownloadClient{listErr: errors.New("list failed")}

	result, err := syntheticmonitor.NewDownloadAPI(client).Download(t.Context(), "project")

	assert.NoError(t, err)
	assert.Empty(t, result)
	assert.Empty(t, client.getCalls)
}

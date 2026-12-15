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

package synthetic_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/project"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/resource/synthetic"
)

type stubDownloadable struct {
	configs project.ConfigsPerType
	err     error
}

func (s stubDownloadable) Download(context.Context, string) (project.ConfigsPerType, error) {
	return s.configs, s.err
}

func TestDownload_MergesConfigsOfAllResources(t *testing.T) {
	monitors := []config.Config{{OriginObjectId: "monitor-1"}}
	locations := []config.Config{{OriginObjectId: "location-1"}}
	api := synthetic.NewDownloadAPI(
		stubDownloadable{configs: project.ConfigsPerType{string(config.SyntheticMonitor): monitors}},
		stubDownloadable{configs: project.ConfigsPerType{string(config.SyntheticLocation): locations}},
	)

	result, err := api.Download(t.Context(), "project")

	require.NoError(t, err)
	assert.Equal(t, project.ConfigsPerType{"synthetic-v2-monitor": monitors, "synthetic-v2-location": locations}, result)
}

func TestDownload_Error_IsReturned(t *testing.T) {
	api := synthetic.NewDownloadAPI(stubDownloadable{}, stubDownloadable{err: assert.AnError})

	_, err := api.Download(t.Context(), "project")

	assert.ErrorIs(t, err, assert.AnError)
}

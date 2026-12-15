//go:build unit

/*
* @license
* Copyright 2023 Dynatrace LLC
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

package download

import (
	"context"
	"slices"
	"strconv"
	"sync"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/dynatrace/dynatrace-configuration-as-code/v2/internal/featureflags"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/api"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/client"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/client/dtclient"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/manifest"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/resource"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/resource/classic"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/resource/synthetic"
)

func containsSyntheticDownloadable(downloadables []resource.Downloadable) bool {
	return slices.ContainsFunc(downloadables, func(d resource.Downloadable) bool {
		_, ok := d.(*synthetic.DownloadAPI)
		return ok
	})
}

func platformAuth() manifest.Auth {
	return manifest.Auth{AccessToken: &manifest.AuthSecret{}, OAuth: &manifest.OAuth{}}
}

func TestPrepareDownloadables_SyntheticV2(t *testing.T) {
	tests := []struct {
		name      string
		ffEnabled bool
		only      OnlyOptions
		auth      manifest.Auth
		want      bool
	}{
		{name: "FF off: not downloaded", ffEnabled: false, auth: platformAuth(), want: false},
		{name: "FF on, no only-flags: downloaded", ffEnabled: true, auth: platformAuth(), want: true},
		{name: "FF on, only synthetic: downloaded", ffEnabled: true, only: OnlyOptions{OnlySyntheticFlag: true}, auth: platformAuth(), want: true},
		{name: "FF on, other only-flag: not downloaded", ffEnabled: true, only: OnlyOptions{OnlySloV2Flag: true}, auth: platformAuth(), want: false},
		{name: "FF on, no platform credentials: skipped", ffEnabled: true, auth: manifest.Auth{AccessToken: &manifest.AuthSecret{}}, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(featureflags.SyntheticV2.EnvName(), strconv.FormatBool(tt.ffEnabled))
			opts := downloadConfigsOptions{onlyOptions: tt.only, auth: tt.auth}

			downloadables, err := prepareDownloadables(api.NewAPIs(), opts, &client.ClientSet{ConfigClient: client.NewMockConfigClient(gomock.NewController(t))})

			require.NoError(t, err)
			assert.Equal(t, tt.want, containsSyntheticDownloadable(downloadables))
		})
	}
}

func TestPrepareDownloadables_SyntheticV2_OnlyFlagWithoutPlatformCredentials_Errors(t *testing.T) {
	t.Setenv(featureflags.SyntheticV2.EnvName(), "true")
	opts := downloadConfigsOptions{
		onlyOptions: OnlyOptions{OnlySyntheticFlag: true},
		auth:        manifest.Auth{AccessToken: &manifest.AuthSecret{}},
	}

	_, err := prepareDownloadables(api.NewAPIs(), opts, &client.ClientSet{})

	assert.ErrorContains(t, err, "no platform credentials")
}

func TestPrepareDownloadables_SyntheticV2_ExcludesClassicSyntheticAPIs(t *testing.T) {
	allAPIs := []string{api.Dashboard, api.SyntheticMonitor, api.SyntheticLocation}
	tests := []struct {
		name      string
		ffEnabled bool
		auth      manifest.Auth
		wantAPIs  []string
	}{
		{name: "v2 is downloaded: classic synthetic APIs are excluded", ffEnabled: true, auth: platformAuth(), wantAPIs: []string{api.Dashboard}},
		{name: "FF off: classic synthetic APIs are kept", ffEnabled: false, auth: platformAuth(), wantAPIs: allAPIs},
		{name: "no platform credentials: classic synthetic APIs are kept", ffEnabled: true, auth: manifest.Auth{AccessToken: &manifest.AuthSecret{}}, wantAPIs: allAPIs},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(featureflags.SyntheticV2.EnvName(), strconv.FormatBool(tt.ffEnabled))
			configClient, listedAPIs := recordingConfigClient(t)
			opts := downloadConfigsOptions{auth: tt.auth}

			downloadables, err := prepareDownloadables(api.NewAPIs().Filter(api.RetainByName(allAPIs)), opts, &client.ClientSet{ConfigClient: configClient})
			require.NoError(t, err)

			// Running the classic download reveals which APIs it was configured with.
			for _, d := range downloadables {
				if classicDownload, ok := d.(*classic.DownloadAPI); ok {
					_, err := classicDownload.Download(t.Context(), "project")
					require.NoError(t, err)
				}
			}
			assert.ElementsMatch(t, tt.wantAPIs, listedAPIs())
		})
	}
}

// recordingConfigClient returns a config client that lists no configs and a function returning the IDs of all listed APIs.
func recordingConfigClient(t *testing.T) (*client.MockConfigClient, func() []string) {
	t.Helper()
	var mutex sync.Mutex
	var listed []string
	configClient := client.NewMockConfigClient(gomock.NewController(t))
	configClient.EXPECT().List(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, a api.API) ([]dtclient.Value, error) {
		mutex.Lock()
		defer mutex.Unlock()
		listed = append(listed, a.ID)
		return nil, nil
	}).AnyTimes()

	return configClient, func() []string {
		mutex.Lock()
		defer mutex.Unlock()
		return slices.Clone(listed)
	}
}

func TestGetDownloadCommand_SyntheticV2OnlyFlag(t *testing.T) {
	t.Run("flag is unknown if the FF is off", func(t *testing.T) {
		t.Setenv(featureflags.SyntheticV2.EnvName(), "false")

		err := newMonaco(t).download("--url http://some.url --oauth-client-id id --oauth-client-secret secret --" + OnlySyntheticFlag)

		assert.ErrorContains(t, err, "unknown flag: --"+OnlySyntheticFlag)
	})

	t.Run("flag sets the only-option if the FF is on", func(t *testing.T) {
		t.Setenv(featureflags.SyntheticV2.EnvName(), "true")

		m := newMonaco(t)
		m.EXPECT().DownloadConfigs(gomock.Any(), gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, _ afero.Fs, opts downloadCmdOptions) error {
				assert.True(t, opts.onlyOptions[OnlySyntheticFlag])
				return nil
			})

		err := m.download("--url http://some.url --oauth-client-id id --oauth-client-secret secret --" + OnlySyntheticFlag)

		assert.NoError(t, err)
	})
}

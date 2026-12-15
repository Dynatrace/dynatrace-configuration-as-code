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
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/resource/syntheticlocation"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/resource/syntheticmonitor"
)

type syntheticDownloadables struct {
	monitor, location bool
}

func presentSyntheticDownloadables(downloadables []resource.Downloadable) syntheticDownloadables {
	return syntheticDownloadables{
		monitor: slices.ContainsFunc(downloadables, func(d resource.Downloadable) bool {
			_, ok := d.(*syntheticmonitor.DownloadAPI)
			return ok
		}),
		location: slices.ContainsFunc(downloadables, func(d resource.Downloadable) bool {
			_, ok := d.(*syntheticlocation.DownloadAPI)
			return ok
		}),
	}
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
		want      syntheticDownloadables
	}{
		{
			name:      "FF off: nothing is downloaded",
			ffEnabled: false,
			auth:      platformAuth(),
			want:      syntheticDownloadables{},
		},
		{
			name:      "FF on, no only-flags: both are downloaded",
			ffEnabled: true,
			auth:      platformAuth(),
			want:      syntheticDownloadables{monitor: true, location: true},
		},
		{
			name:      "FF on, only monitors",
			ffEnabled: true,
			only:      OnlyOptions{OnlySyntheticMonitorV2Flag: true},
			auth:      platformAuth(),
			want:      syntheticDownloadables{monitor: true},
		},
		{
			name:      "FF on, only locations",
			ffEnabled: true,
			only:      OnlyOptions{OnlySyntheticLocationV2Flag: true},
			auth:      platformAuth(),
			want:      syntheticDownloadables{location: true},
		},
		{
			name:      "FF on, both only-flags",
			ffEnabled: true,
			only:      OnlyOptions{OnlySyntheticMonitorV2Flag: true, OnlySyntheticLocationV2Flag: true},
			auth:      platformAuth(),
			want:      syntheticDownloadables{monitor: true, location: true},
		},
		{
			name:      "FF on, other only-flag: nothing is downloaded",
			ffEnabled: true,
			only:      OnlyOptions{OnlySloV2Flag: true},
			auth:      platformAuth(),
			want:      syntheticDownloadables{},
		},
		{
			name:      "FF on, no platform credentials: skipped",
			ffEnabled: true,
			auth:      manifest.Auth{AccessToken: &manifest.AuthSecret{}},
			want:      syntheticDownloadables{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(featureflags.SyntheticV2.EnvName(), strconv.FormatBool(tt.ffEnabled))
			opts := downloadConfigsOptions{onlyOptions: tt.only, auth: tt.auth}

			downloadables, err := prepareDownloadables(api.NewAPIs(), opts, &client.ClientSet{ConfigClient: client.NewMockConfigClient(gomock.NewController(t))})

			require.NoError(t, err)
			assert.Equal(t, tt.want, presentSyntheticDownloadables(downloadables))
		})
	}
}

func TestPrepareDownloadables_SyntheticV2_SingleOnlyFlagWithoutPlatformCredentials_Errors(t *testing.T) {
	t.Setenv(featureflags.SyntheticV2.EnvName(), "true")

	for _, flag := range []OnlyFlag{OnlySyntheticMonitorV2Flag, OnlySyntheticLocationV2Flag} {
		t.Run(flag, func(t *testing.T) {
			opts := downloadConfigsOptions{
				onlyOptions: OnlyOptions{flag: true},
				auth:        manifest.Auth{AccessToken: &manifest.AuthSecret{}},
			}

			_, err := prepareDownloadables(api.NewAPIs(), opts, &client.ClientSet{})

			assert.ErrorContains(t, err, "no platform credentials")
		})
	}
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

func TestGetDownloadCommand_SyntheticV2OnlyFlags(t *testing.T) {
	t.Run("flags are unknown if the FF is off", func(t *testing.T) {
		t.Setenv(featureflags.SyntheticV2.EnvName(), "false")

		for _, flag := range []OnlyFlag{OnlySyntheticMonitorV2Flag, OnlySyntheticLocationV2Flag} {
			err := newMonaco(t).download("--url http://some.url --oauth-client-id id --oauth-client-secret secret --" + flag)
			assert.ErrorContains(t, err, "unknown flag: --"+flag)
		}
	})

	t.Run("flags set the only-options if the FF is on", func(t *testing.T) {
		t.Setenv(featureflags.SyntheticV2.EnvName(), "true")

		m := newMonaco(t)
		m.EXPECT().DownloadConfigs(gomock.Any(), gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, _ afero.Fs, opts downloadCmdOptions) error {
				assert.True(t, opts.onlyOptions[OnlySyntheticMonitorV2Flag])
				assert.True(t, opts.onlyOptions[OnlySyntheticLocationV2Flag])
				return nil
			})

		err := m.download("--url http://some.url --oauth-client-id id --oauth-client-secret secret --only-synthetic-monitor-v2 --only-synthetic-location-v2")
		assert.NoError(t, err)
	})
}

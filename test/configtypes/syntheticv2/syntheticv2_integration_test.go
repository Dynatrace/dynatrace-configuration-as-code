//go:build integration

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

package syntheticv2

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/synthetic"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/internal/featureflags"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/client"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/test/internal/monaco"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/test/internal/runner"
)

const (
	configFolder = "testdata/"
	manifestPath = configFolder + "manifest.yaml"
	environment  = "platform_env"
)

func TestSyntheticV2(t *testing.T) {
	t.Setenv(featureflags.SyntheticV2.EnvName(), "true")
	t.Setenv(featureflags.CredentialVaultV2.EnvName(), "true")

	t.Run("Deploying a private location twice creates it once and updates it in place", func(t *testing.T) {
		runner.Run(t, configFolder, runnerOptions(), func(fs afero.Fs, testContext runner.TestContext) {
			clients := createClients(t, fs)
			// synthetic v2 configs can't be deleted by monaco yet, so the test removes them itself before the runner's cleanup
			defer deleteSyntheticObjects(t, clients, testContext.Suffix)
			locationName := "Private Location_" + testContext.Suffix
			waitToExist := func() {
				require.EventuallyWithT(t, func(c *assert.CollectT) {
					createdIDs := locationIDsByName(t, clients, locationName)
					assert.Len(c, createdIDs, 1)
				}, 5*time.Second, time.Second)
			}

			deploy(t, fs, "location")
			waitToExist()
			// additional sleep. GET may return it but PUT may still return 404
			time.Sleep(10 * time.Second)

			deploy(t, fs, "location")
			time.Sleep(5 * time.Second)

			waitToExist()
		})
	})

	t.Run("Deploying a monitor twice creates it once and updates it in place", func(t *testing.T) {
		runner.Run(t, configFolder, runnerOptions(), func(fs afero.Fs, testContext runner.TestContext) {
			clients := createClients(t, fs)
			defer deleteSyntheticObjects(t, clients, testContext.Suffix)
			monitorName := "Single HTTP Monitor_" + testContext.Suffix
			// List monitors may not return the newly created monitor yet
			waitToExist := func() {
				require.EventuallyWithT(t, func(c *assert.CollectT) {
					createdIDs := monitorIDsByName(t, clients, monitorName)
					assert.Len(c, createdIDs, 1)
				}, 5*time.Second, time.Second)
			}

			deploy(t, fs, "monitor")
			waitToExist()
			time.Sleep(10 * time.Second)
			// the second deployment must find the monitor via its externalId and update it instead of creating a new one
			deploy(t, fs, "monitor")
			time.Sleep(5 * time.Second)

			waitToExist()
		})
	})

	t.Run("Monitors referencing a new location, a credential and an application are created once", func(t *testing.T) {
		runner.Run(t, configFolder, runnerOptions(), func(fs afero.Fs, testContext runner.TestContext) {
			clients := createClients(t, fs)
			defer deleteSyntheticObjects(t, clients, testContext.Suffix)
			waitToExist := func() {
				require.EventuallyWithT(t, func(c *assert.CollectT) {
					assert.Len(c, locationIDsByName(t, clients, "Monitor Location_"+testContext.Suffix), 1)
					assert.Len(c, monitorIDsByName(t, clients, "HTTP Monitor_"+testContext.Suffix), 1)
					assert.Len(c, monitorIDsByName(t, clients, "Network Monitor_"+testContext.Suffix), 1)
				}, 5*time.Second, time.Second)
			}

			// the first deployment creates the location right before the monitors that reference it
			deploy(t, fs, "monitors")
			waitToExist()
			time.Sleep(10 * time.Second)
			deploy(t, fs, "monitors")
			time.Sleep(5 * time.Second)

			waitToExist()
		})
	})

	t.Run("With a disabled FF the deploy fails", func(t *testing.T) {
		t.Setenv(featureflags.SyntheticV2.EnvName(), "false")

		runner.Run(t, configFolder,
			runner.Options{
				runner.WithManifestPath(manifestPath),
				runner.WithSuffix("SyntheticV2"),
				runner.WithEnvironment(environment),
				// cleanup loads the configs, which fails while the FF is disabled; nothing is deployed anyway
				runner.WithoutCleanup(),
			},
			func(fs afero.Fs, testContext runner.TestContext) {
				err := monaco.Run(t, fs, fmt.Sprintf("monaco deploy %s --project=location --verbose", manifestPath))
				assert.Error(t, err)
				time.Sleep(5 * time.Second)

				assert.Empty(t, locationIDsByName(t, createClients(t, fs), "Private Location_"+testContext.Suffix))
			})
	})
}

func runnerOptions() runner.Options {
	return runner.Options{
		runner.WithManifestPath(manifestPath),
		runner.WithSuffix("SyntheticV2"),
		runner.WithEnvironment(environment),
	}
}

func deploy(t *testing.T, fs afero.Fs, project string) {
	t.Helper()
	err := monaco.Run(t, fs, fmt.Sprintf("monaco deploy %s --project=%s --verbose", manifestPath, project))
	require.NoError(t, err)
}

func createClients(t *testing.T, fs afero.Fs) *client.ClientSet {
	t.Helper()
	man := runner.LoadManifest(t, fs, manifestPath, environment)
	return runner.CreateDynatraceClients(t, man.Environments.SelectedEnvironments[environment])
}

type listedObject struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func monitorIDsByName(t *testing.T, clients *client.ClientSet, name string) []string {
	t.Helper()
	resp, err := clients.SyntheticMonitorClient.ListMonitors(t.Context(), synthetic.ListMonitorsOptions{})
	require.NoError(t, err)

	var ids []string
	for _, o := range parseObjects(t, resp.Objects) {
		if o.Name == name {
			ids = append(ids, o.ID)
		}
	}
	return ids
}

func locationIDsByName(t *testing.T, clients *client.ClientSet, name string) []string {
	t.Helper()
	resp, err := clients.SyntheticLocationClient.ListLocations(t.Context(), synthetic.ListLocationsOptions{})
	require.NoError(t, err)

	var ids []string
	for _, o := range parseObjects(t, resp.Objects) {
		if o.Name == name {
			ids = append(ids, o.ID)
		}
	}
	return ids
}

func parseObjects(t *testing.T, raw [][]byte) []listedObject {
	t.Helper()
	objects := make([]listedObject, 0, len(raw))
	for _, r := range raw {
		var o listedObject
		require.NoError(t, json.Unmarshal(r, &o))
		objects = append(objects, o)
	}
	return objects
}

// deleteSyntheticObjects deletes all monitors and then all locations whose name ends with the test suffix.
func deleteSyntheticObjects(t *testing.T, clients *client.ClientSet, suffix string) {
	// static sleep just to be sure that the objects are returned by the API
	time.Sleep(10 * time.Second)

	monitors, err := clients.SyntheticMonitorClient.ListMonitors(t.Context(), synthetic.ListMonitorsOptions{})
	require.NoError(t, err)
	for _, m := range parseObjects(t, monitors.Objects) {
		if strings.HasSuffix(m.Name, suffix) {
			assert.NoError(t, clients.SyntheticMonitorClient.DeleteMonitor(t.Context(), m.ID))
		}
	}

	locations, err := clients.SyntheticLocationClient.ListLocations(t.Context(), synthetic.ListLocationsOptions{})
	require.NoError(t, err)
	for _, l := range parseObjects(t, locations.Objects) {
		if strings.HasSuffix(l.Name, suffix) {
			assert.NoError(t, clients.SyntheticLocationClient.DeleteLocation(t.Context(), l.ID))
		}
	}
}

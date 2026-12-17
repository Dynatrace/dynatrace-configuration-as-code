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
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v2"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/synthetic"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/internal/featureflags"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/client"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config/parameter/value"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/test/internal/monaco"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/test/internal/runner"
)

const (
	configFolder = "testdata/"
	manifestPath = configFolder + "manifest.yaml"
	environment  = "platform_env"
)

// GET may return a location but PUT may still return 404
var locationEventualConsistencyTime = 20 * time.Second

func TestSyntheticV2(t *testing.T) {
	t.Setenv(featureflags.SyntheticV2.EnvName(), "true")
	t.Setenv(featureflags.CredentialVaultV2.EnvName(), "true")

	t.Run("Deploying a private location twice creates it once and updates it in place", func(t *testing.T) {
		runner.Run(t, configFolder, runnerOptions(), func(fs afero.Fs, testContext runner.TestContext) {
			clients := createClients(t, fs)
			locationName := "Private Location_" + testContext.Suffix
			waitToExist := func() {
				require.EventuallyWithT(t, func(c *assert.CollectT) {
					createdIDs := locationIDsByName(t, clients, locationName)
					assert.Len(c, createdIDs, 1)
				}, 5*time.Second, time.Second)
			}

			deploy(t, fs, "location")
			waitToExist()
			time.Sleep(locationEventualConsistencyTime)

			deploy(t, fs, "location")
			time.Sleep(locationEventualConsistencyTime)

			waitToExist()
		})
	})

	t.Run("Deploying a monitor twice creates it once and updates it in place", func(t *testing.T) {
		runner.Run(t, configFolder, runnerOptions(), func(fs afero.Fs, testContext runner.TestContext) {
			clients := createClients(t, fs)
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
			time.Sleep(locationEventualConsistencyTime)
			// the second deployment must find the monitor via its externalId and update it instead of creating a new one
			deploy(t, fs, "monitor")
			time.Sleep(5 * time.Second)

			waitToExist()
		})
	})

	t.Run("Monitors referencing a new location, a credential and an application are created once", func(t *testing.T) {
		runner.Run(t, configFolder, runnerOptions(), func(fs afero.Fs, testContext runner.TestContext) {
			clients := createClients(t, fs)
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
			time.Sleep(locationEventualConsistencyTime)
			deploy(t, fs, "monitors")
			time.Sleep(5 * time.Second)

			waitToExist()
		})
	})

	t.Run("Deleting via a generated delete file removes the monitor and its location", func(t *testing.T) {
		runner.Run(t, configFolder, runnerOptions(), func(fs afero.Fs, testContext runner.TestContext) {
			clients := createClients(t, fs)
			monitorName := "Single HTTP Monitor_" + testContext.Suffix
			locationName := "Single Monitor Location_" + testContext.Suffix

			deploy(t, fs, "monitor")
			require.EventuallyWithT(t, func(c *assert.CollectT) {
				assert.Len(c, locationIDsByName(t, clients, locationName), 1)
				assert.Len(c, monitorIDsByName(t, clients, monitorName), 1)
			}, 5*time.Second, time.Second)

			// the delete file identifies the monitor by its coordinate (externalId) and the location by its name
			deleteViaGeneratedDeleteFile(t, fs, manifestPath, environment, "monitor", testContext.Suffix)

			require.EventuallyWithT(t, func(c *assert.CollectT) {
				assert.Empty(c, monitorIDsByName(t, clients, monitorName))
				assert.Empty(c, locationIDsByName(t, clients, locationName))
			}, 10*time.Second, time.Second)
		})
	})

	t.Run("Downloaded monitors and locations reference each other and can be deployed again", func(t *testing.T) {
		runner.Run(t, configFolder, runnerOptions(), func(fs afero.Fs, testContext runner.TestContext) {
			clients := createClients(t, fs)
			monitorName := "Single HTTP Monitor_" + testContext.Suffix
			locationName := "Single Monitor Location_" + testContext.Suffix

			deploy(t, fs, "monitor")
			var monitorID, locationID string
			require.EventuallyWithT(t, func(c *assert.CollectT) {
				monitorIDs := monitorIDsByName(t, clients, monitorName)
				locationIDs := locationIDsByName(t, clients, locationName)
				require.Len(c, monitorIDs, 1)
				require.Len(c, locationIDs, 1)
				monitorID, locationID = monitorIDs[0], locationIDs[0]
			}, 10*time.Second, time.Second)
			time.Sleep(10 * time.Second)

			downloadedManifest := downloadSyntheticV2(t, fs, testContext.Suffix)
			downloaded := downloadedConfigsByOriginObjectID(t, fs, downloadedManifest)
			require.Contains(t, downloaded, monitorID)
			require.Contains(t, downloaded, locationID)
			monitor, location := downloaded[monitorID], downloaded[locationID]

			assert.Equal(t, monitorName, templateName(t, monitor))
			assert.Equal(t, &value.ValueParameter{Value: locationName}, location.Parameters[config.NameParameter])
			assert.Contains(t, monitor.References(), location.Coordinate, "the monitor must reference the downloaded location")

			// The environment is shared, so only the configs of this test are deployed again.
			keepOnlyDownloadedConfigs(t, fs, filepath.Join(filepath.Dir(downloadedManifest.path), downloadedManifest.project), monitorID, locationID)
			// Deploying the downloaded monitor changes its externalId, as it is derived from the new coordinate.
			// The runner's cleanup uses the original coordinate, so the downloaded project must be deleted explicitly.
			defer deleteViaGeneratedDeleteFile(t, fs, downloadedManifest.path, downloadedManifest.environment, downloadedManifest.project, "downloaded-"+testContext.Suffix)

			require.NoError(t, monaco.Run(t, fs, fmt.Sprintf("monaco deploy %s --environment=%s --project=%s --verbose", downloadedManifest.path, downloadedManifest.environment, downloadedManifest.project)))
			time.Sleep(5 * time.Second)

			// both objects are updated in place via their originObjectId, no duplicates are created
			assert.Equal(t, []string{monitorID}, monitorIDsByName(t, clients, monitorName))
			assert.Equal(t, []string{locationID}, locationIDsByName(t, clients, locationName))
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

func deleteViaGeneratedDeleteFile(t *testing.T, fs afero.Fs, manifest, env, project, suffix string) {
	t.Helper()
	deleteFile := "delete-" + suffix + ".yaml"
	absManifestPath, err := filepath.Abs(manifest)
	require.NoError(t, err)

	err = monaco.Run(t, fs, fmt.Sprintf("monaco generate deletefile %s --file %s --project %s --environment %s", absManifestPath, deleteFile, project, env))
	require.NoError(t, err)

	err = monaco.Run(t, fs, fmt.Sprintf("monaco delete --manifest %s --file %s --environment %s --verbose", manifest, deleteFile, env))
	require.NoError(t, err)
}

type downloadedManifest struct {
	path, environment, project string
}

// downloadSyntheticV2 downloads only Synthetic V2 configs. The downloaded manifest names both its environment and its project "<project>_<environment>".
func downloadSyntheticV2(t *testing.T, fs afero.Fs, suffix string) downloadedManifest {
	t.Helper()
	outputFolder, err := filepath.Abs("download-" + suffix)
	require.NoError(t, err)

	err = monaco.Run(t, fs, fmt.Sprintf("monaco download --manifest=%s --environment=%s --project=synthetic --only-synthetic-v2 --output-folder=%s --verbose", manifestPath, environment, outputFolder))
	require.NoError(t, err)

	name := "synthetic_" + environment
	return downloadedManifest{path: filepath.Join(outputFolder, "manifest.yaml"), environment: name, project: name}
}

func templateName(t *testing.T, c config.Config) string {
	t.Helper()
	content, err := c.Template.Content()
	require.NoError(t, err)

	var payload struct {
		Name string `json:"name"`
	}
	require.NoError(t, json.Unmarshal([]byte(content), &payload))
	return payload.Name
}

func downloadedConfigsByOriginObjectID(t *testing.T, fs afero.Fs, downloaded downloadedManifest) map[string]config.Config {
	t.Helper()
	man := runner.LoadManifest(t, fs, downloaded.path, downloaded.environment)
	configs := map[string]config.Config{}
	for _, p := range runner.LoadProjects(t, fs, downloaded.path, man) {
		p.ForEveryConfigInEnvironmentDo(downloaded.environment, func(c config.Config) {
			configs[c.OriginObjectId] = c
		})
	}
	return configs
}

// keepOnlyDownloadedConfigs removes all downloaded configs except the ones with the given originObjectIds from the project.
func keepOnlyDownloadedConfigs(t *testing.T, fs afero.Fs, projectFolder string, originObjectIDs ...string) {
	t.Helper()
	for _, typeFolder := range []string{string(config.SyntheticMonitor), string(config.SyntheticLocation)} {
		configFile := filepath.Join(projectFolder, typeFolder, "config.yaml")
		content, err := afero.ReadFile(fs, configFile)
		require.NoError(t, err)

		var parsed struct {
			Configs []map[string]any `yaml:"configs"`
		}
		require.NoError(t, yaml.Unmarshal(content, &parsed))

		parsed.Configs = slices.DeleteFunc(parsed.Configs, func(c map[string]any) bool {
			// originObjectId is nested in the "config" block of each entry.
			definition, _ := c["config"].(map[any]any)
			originObjectID, _ := definition["originObjectId"].(string)
			return !slices.Contains(originObjectIDs, originObjectID)
		})
		require.NotEmpty(t, parsed.Configs, "no config with the given originObjectIds found in %s", configFile)

		filtered, err := yaml.Marshal(parsed)
		require.NoError(t, err)
		require.NoError(t, afero.WriteFile(fs, configFile, filtered, 0644))
	}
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

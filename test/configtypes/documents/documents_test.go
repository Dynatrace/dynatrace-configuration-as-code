//go:build integration

/*
 * @license
 * Copyright 2025 Dynatrace LLC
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

package documents

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	manifestloader "github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/manifest/loader"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/test/internal/monaco"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/test/internal/runner"
)

// TestDocuments verifies that document config definition fields in the config.yaml file
// have an effect and reach the environment correctly.
//  1. documents are deployed (with private = false, and labels on the notebook)
//  2. the notebook's labels are read back from the environment
//  3. private is set to true for one of the documents
//  4. documents are deployed again
//  5. check whether the document is private
func TestDocuments(t *testing.T) {

	configFolder := "testdata/"
	manifestPath := configFolder + "manifest.yaml"
	environment := "platform_env"

	runner.Run(t, configFolder,
		runner.Options{
			runner.WithEnvironment(environment),
		},
		func(fs afero.Fs, testContext runner.TestContext) {
			// deploy
			err := monaco.Run(t, fs, fmt.Sprintf("monaco deploy %s --project=project --verbose", manifestPath))
			assert.NoError(t, err)

			man, errs := manifestloader.Load(&manifestloader.Context{
				Fs:           fs,
				ManifestPath: manifestPath,
				Opts:         manifestloader.Options{RequireEnvironmentGroups: true},
			})
			assert.Empty(t, errs)

			// check isPrivate == false
			clientSet := runner.CreateDynatraceClients(t, man.Environments.SelectedEnvironments[environment])
			result, err := clientSet.DocumentClient.List(t.Context(), fmt.Sprintf("name='my-notebook_%s'", testContext.Suffix))
			assert.NoError(t, err)
			assert.Len(t, result.Responses, 1)
			assert.False(t, result.Responses[0].IsPrivate)

			// check that the labels defined in the config reached the environment
			assert.ElementsMatch(t, []string{"monaco-label-1", "monaco-label-2"}, result.Responses[0].Labels)

			// check isPrivate == true
			result, err = clientSet.DocumentClient.List(t.Context(), fmt.Sprintf("name='my-dashboard_%s'", testContext.Suffix))
			assert.NoError(t, err)
			assert.Len(t, result.Responses, 1)
			assert.True(t, result.Responses[0].IsPrivate)

			// change private field to true
			abFilePath, err := filepath.Abs(configFolder + "/project/document-notebook/config.yaml") // in monaco we are expecting files in absolute coordinates
			assert.NoError(t, err)
			file, err := fs.Open(abFilePath)
			assert.NoError(t, err)
			content, err := afero.ReadFile(fs, file.Name())
			assert.NoError(t, err)
			content = []byte(strings.ReplaceAll(string(content), "private: false", "private: true"))
			err = afero.WriteFile(fs, abFilePath, content, 0644)
			assert.NoError(t, err)

			// change private field to false
			abFilePath, err = filepath.Abs(configFolder + "/project/document-dashboard/config.yaml") // in monaco we are expecting files in absolute coordinates
			assert.NoError(t, err)
			file, err = fs.Open(abFilePath)
			assert.NoError(t, err)
			content, err = afero.ReadFile(fs, file.Name())
			assert.NoError(t, err)
			content = []byte(strings.ReplaceAll(string(content), "private: true", "private: false"))
			err = afero.WriteFile(fs, abFilePath, content, 0644)
			assert.NoError(t, err)

			// deploy again
			err = monaco.Run(t, fs, fmt.Sprintf("monaco deploy %s --project=project --verbose", manifestPath))
			assert.NoError(t, err)

			// check if isPrivate was changed to true
			result, err = clientSet.DocumentClient.List(t.Context(), fmt.Sprintf("name='my-notebook_%s'", testContext.Suffix))
			assert.NoError(t, err)
			assert.Len(t, result.Responses, 1)
			assert.True(t, result.Responses[0].IsPrivate)

			// check if isPrivate was changed to false
			result, err = clientSet.DocumentClient.List(t.Context(), fmt.Sprintf("name='my-dashboard_%s'", testContext.Suffix))
			assert.NoError(t, err)
			assert.Len(t, result.Responses, 1)
			assert.False(t, result.Responses[0].IsPrivate)

			// check if both launchpads were created successfully
			result, err = clientSet.DocumentClient.List(t.Context(), fmt.Sprintf("(name='my_empty_launchpad_%s' and type='launchpad') or (name='my_monaco_launchpad_%s' and type='launchpad')", testContext.Suffix, testContext.Suffix))
			assert.NoError(t, err)
			assert.Len(t, result.Responses, 2)

			// check that documents of the newer types were created with the right type
			for _, kind := range []string{"markdown", "page", "investigation", "onion-logs-dashboard", "ai-agent-definition", "ai-agent-resource"} {
				result, err = clientSet.DocumentClient.List(t.Context(), fmt.Sprintf("name='my-%s_%s' and type='%s'", kind, testContext.Suffix, kind))
				assert.NoError(t, err)
				assert.Len(t, result.Responses, 1, "expected one document of type %s", kind)
			}

			// check that the investigation's item points to the id the notebook got on deploy
			notebooks, err := clientSet.DocumentClient.List(t.Context(), fmt.Sprintf("name='my-notebook_%s'", testContext.Suffix))
			require.NoError(t, err)
			require.Len(t, notebooks.Responses, 1)
			investigations, err := clientSet.DocumentClient.List(t.Context(), fmt.Sprintf("name='my-investigation_%s' and type='investigation'", testContext.Suffix))
			require.NoError(t, err)
			require.Len(t, investigations.Responses, 1)
			investigation, err := clientSet.DocumentClient.Get(t.Context(), investigations.Responses[0].ID)
			require.NoError(t, err)
			assert.Contains(t, string(investigation.Data), fmt.Sprintf("%q", notebooks.Responses[0].ID))
		})
}

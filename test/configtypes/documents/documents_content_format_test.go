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

package documents

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v2"

	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/client"
	manifestloader "github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/manifest/loader"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/test/internal/monaco"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/test/internal/runner"
)

// TestDocumentsMarkdownAndJSONSideBySide verifies that a Markdown document (ai-agent-resource) and a JSON document
// (dashboard) both survive a full round trip:
//  1. both documents are deployed; the Markdown arrives unchanged, the dashboard as the same JSON
//  2. both are downloaded; the Markdown is written as an unchanged .md file, the dashboard as a .json file
//  3. the downloaded content is edited and put back into the project, then deployed again
//  4. the edits reached the environment, no duplicate documents were created
//  5. both are downloaded again and contain the edits
func TestDocumentsMarkdownAndJSONSideBySide(t *testing.T) {
	configFolder := "testdata/content-formats"
	manifestPath := filepath.Join(configFolder, "manifest.yaml")
	environment := "platform_env"

	runner.Run(t, configFolder,
		runner.Options{
			runner.WithManifestPath(manifestPath),
			runner.WithEnvironment(environment),
		},
		func(fs afero.Fs, testContext runner.TestContext) {
			markdownTemplatePath := absPath(t, configFolder, "project/document-ai-agent-resource/markdown-resource.md")
			dashboardTemplatePath := absPath(t, configFolder, "project/document-dashboard/json-dashboard.json")
			deployCmd := fmt.Sprintf("monaco deploy %s --environment=%s --project=project --verbose", manifestPath, environment)

			// 1. deploy
			require.NoError(t, monaco.Run(t, fs, deployCmd))

			man, errs := manifestloader.Load(&manifestloader.Context{
				Fs:           fs,
				ManifestPath: manifestPath,
				Opts:         manifestloader.Options{RequireEnvironmentGroups: true},
			})
			require.Empty(t, errs)
			clientSet := runner.CreateDynatraceClients(t, man.Environments.SelectedEnvironments[environment])

			markdownID := findSingleDocumentID(t, clientSet, "markdown-resource_"+testContext.Suffix, "ai-agent-resource")
			dashboardID := findSingleDocumentID(t, clientSet, "json-dashboard_"+testContext.Suffix, "dashboard")

			originalMarkdown := readFile(t, fs, markdownTemplatePath)
			assert.Equal(t, originalMarkdown, getDocumentContent(t, clientSet, markdownID), "Markdown must reach the environment unchanged")
			assert.JSONEq(t, readFile(t, fs, dashboardTemplatePath), getDocumentContent(t, clientSet, dashboardID))

			// 2. download
			firstDownload := download(t, fs, manifestPath, environment, "download-1")
			downloadedMarkdownPath := downloadedTemplatePath(t, fs, firstDownload, "document-ai-agent-resource", markdownID)
			downloadedDashboardPath := downloadedTemplatePath(t, fs, firstDownload, "document-dashboard", dashboardID)
			assert.Equal(t, ".md", filepath.Ext(downloadedMarkdownPath), "Markdown must be downloaded into a .md file")
			assert.Equal(t, ".json", filepath.Ext(downloadedDashboardPath), "dashboard must be downloaded into a .json file")

			assert.Equal(t, originalMarkdown, readFile(t, fs, downloadedMarkdownPath), "Markdown must be downloaded unchanged")
			assert.JSONEq(t, readFile(t, fs, dashboardTemplatePath), readFile(t, fs, downloadedDashboardPath))

			// 3. edit the downloaded content, put it back into the project and deploy again
			editedMarkdown := readFile(t, fs, downloadedMarkdownPath) +
				"\n## Edited after download\n\nChanged by the integration test: \"quotes\" and a \\ backslash.\n"
			writeFile(t, fs, markdownTemplatePath, editedMarkdown)

			editedDashboard := editDashboardTile(t, readFile(t, fs, downloadedDashboardPath),
				"\n\n## Edited after download\n\nChanged by the integration test: \"quotes\" and a \\ backslash.")
			writeFile(t, fs, dashboardTemplatePath, editedDashboard)

			require.NoError(t, monaco.Run(t, fs, deployCmd))

			// 4. the edits reached the environment, and the existing documents were updated
			assert.Equal(t, markdownID, findSingleDocumentID(t, clientSet, "markdown-resource_"+testContext.Suffix, "ai-agent-resource"))
			assert.Equal(t, dashboardID, findSingleDocumentID(t, clientSet, "json-dashboard_"+testContext.Suffix, "dashboard"))
			assert.Equal(t, editedMarkdown, getDocumentContent(t, clientSet, markdownID))
			assert.JSONEq(t, editedDashboard, getDocumentContent(t, clientSet, dashboardID))

			// 5. download again
			secondDownload := download(t, fs, manifestPath, environment, "download-2")
			assert.Equal(t, editedMarkdown, readFile(t, fs, downloadedTemplatePath(t, fs, secondDownload, "document-ai-agent-resource", markdownID)))
			assert.JSONEq(t, editedDashboard, readFile(t, fs, downloadedTemplatePath(t, fs, secondDownload, "document-dashboard", dashboardID)))
		})
}

// download runs a documents-only download into the given output folder and returns the folder of the downloaded project.
func download(t *testing.T, fs afero.Fs, manifestPath string, environment string, outputFolder string) string {
	t.Helper()
	outputFolder, err := filepath.Abs(outputFolder)
	require.NoError(t, err)

	err = monaco.Run(t, fs, fmt.Sprintf("monaco download --manifest=%s --environment=%s --project=proj --only-documents --output-folder=%s --verbose", manifestPath, environment, outputFolder))
	require.NoError(t, err)

	return filepath.Join(outputFolder, "proj_"+environment) // for manifest downloads: <download project>_<env>
}

// downloadedTemplatePath reads the downloaded config.yaml of the given document folder and returns the path of the
// template that belongs to the document with the given ID. The file name is taken from config.yaml rather than
// derived from the ID, because the writer adds a counter to the name when the same name was already used in the process.
func downloadedTemplatePath(t *testing.T, fs afero.Fs, projectFolder string, documentFolder string, documentID string) string {
	t.Helper()
	var configFile struct {
		Configs []struct {
			Config struct {
				Template       string `yaml:"template"`
				OriginObjectID string `yaml:"originObjectId"`
			} `yaml:"config"`
		} `yaml:"configs"`
	}
	require.NoError(t, yaml.Unmarshal([]byte(readFile(t, fs, filepath.Join(projectFolder, documentFolder, "config.yaml"))), &configFile))

	for _, c := range configFile.Configs {
		if c.Config.OriginObjectID == documentID {
			return filepath.Join(projectFolder, documentFolder, c.Config.Template)
		}
	}
	require.Failf(t, "downloaded config not found", "no config for document %q in %s", documentID, documentFolder)
	return ""
}

func findSingleDocumentID(t *testing.T, clientSet *client.ClientSet, name string, documentType string) string {
	t.Helper()
	result, err := clientSet.DocumentClient.List(t.Context(), fmt.Sprintf("name='%s' and type='%s'", name, documentType))
	require.NoError(t, err)
	require.Len(t, result.Responses, 1, "expected exactly one %s document named %q", documentType, name)
	return result.Responses[0].ID
}

func getDocumentContent(t *testing.T, clientSet *client.ClientSet, id string) string {
	t.Helper()
	document, err := clientSet.DocumentClient.Get(t.Context(), id)
	require.NoError(t, err)
	return string(document.Data)
}

// editDashboardTile appends text to the content of the dashboard's first tile and returns the changed dashboard JSON.
func editDashboardTile(t *testing.T, dashboard string, textToAppend string) string {
	t.Helper()
	var parsed map[string]any
	require.NoError(t, json.Unmarshal([]byte(dashboard), &parsed))

	tile := parsed["tiles"].(map[string]any)["0"].(map[string]any)
	tile["content"] = tile["content"].(string) + textToAppend

	edited, err := json.MarshalIndent(parsed, "", "  ")
	require.NoError(t, err)
	return string(edited)
}

func absPath(t *testing.T, elem ...string) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join(elem...))
	require.NoError(t, err)
	return p
}

func readFile(t *testing.T, fs afero.Fs, path string) string {
	t.Helper()
	content, err := afero.ReadFile(fs, path)
	require.NoError(t, err)
	return string(content)
}

func writeFile(t *testing.T, fs afero.Fs, path string, content string) {
	t.Helper()
	require.NoError(t, afero.WriteFile(fs, path, []byte(content), 0644))
}

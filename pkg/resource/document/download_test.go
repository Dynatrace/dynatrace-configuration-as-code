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

package document_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/api/rest"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/documents"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/testutils"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config/coordinate"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config/parameter/value"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config/template"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/resource/document"
)

func TestDownloader_Download(t *testing.T) {
	templateComparer := cmp.Comparer(func(a, b template.Template) bool {
		cA, _ := a.Content()
		cB, _ := b.Content()
		return assert.Empty(t, cmp.Diff(cA, cB))
	})

	expectedDashboardConfig := config.Config{
		Coordinate: coordinate.Coordinate{
			Project:  "project",
			Type:     "document",
			ConfigId: "12345678-1234-1234-1234-0123456789ab",
		},
		OriginObjectId: "12345678-1234-1234-1234-0123456789ab",
		Type:           config.DocumentType{Kind: config.DashboardKind, Labels: []string{"team:foo", "env:prod"}, Description: new("A getting started dashboard")},
		Template:       template.NewInMemoryTemplate("12345678-1234-1234-1234-0123456789ab", "{}"),
		Parameters: config.Parameters{
			config.NameParameter: &value.ValueParameter{Value: "Getting started"},
		},
		Skip:        false,
		Environment: "",
		Group:       "",
	}

	expectedNotebookConfig1 := config.Config{
		Coordinate: coordinate.Coordinate{
			Project:  "project",
			Type:     "document",
			ConfigId: "23456781-1234-1234-1234-0123456789ab",
		},
		OriginObjectId: "23456781-1234-1234-1234-0123456789ab",
		Type:           config.DocumentType{Kind: config.NotebookKind, Private: true},
		Template:       template.NewInMemoryTemplate("23456781-1234-1234-1234-0123456789ab", "{}"),
		Parameters: config.Parameters{
			config.NameParameter: &value.ValueParameter{Value: "Getting started"},
		},
		Skip:        false,
		Environment: "",
		Group:       "",
	}

	expectedNotebookConfig2 := config.Config{
		Coordinate: coordinate.Coordinate{
			Project:  "project",
			Type:     "document",
			ConfigId: "my-custom-id",
		},
		OriginObjectId: "my-custom-id",
		Type:           config.DocumentType{Kind: config.NotebookKind, Private: true, CustomID: "my-custom-id"},
		Template:       template.NewInMemoryTemplate("my-custom-id", "{}"),
		Parameters: config.Parameters{
			config.NameParameter: &value.ValueParameter{Value: "Getting started"},
		},
		Skip:        false,
		Environment: "",
		Group:       "",
	}

	expectedLaunchpad1Config := config.Config{
		Coordinate: coordinate.Coordinate{
			Project:  "project",
			Type:     "document",
			ConfigId: "1d10690f-7e21-4757-a8bd-bf3a723efc4a",
		},
		OriginObjectId: "1d10690f-7e21-4757-a8bd-bf3a723efc4a",
		Type:           config.DocumentType{Kind: config.LaunchpadKind, Private: true},
		Template:       template.NewInMemoryTemplate("1d10690f-7e21-4757-a8bd-bf3a723efc4a", "{}"),
		Parameters: config.Parameters{
			config.NameParameter: &value.ValueParameter{Value: "My super awesome launchpad"},
		},
		Skip:        false,
		Environment: "",
		Group:       "",
	}
	expectedLaunchpad2Config := config.Config{
		Coordinate: coordinate.Coordinate{
			Project:  "project",
			Type:     "document",
			ConfigId: "801b0ef7-6d87-4107-9bba-b2f75b5ec290",
		},
		OriginObjectId: "801b0ef7-6d87-4107-9bba-b2f75b5ec290",
		Type:           config.DocumentType{Kind: config.LaunchpadKind, Private: true},
		Template:       template.NewInMemoryTemplate("801b0ef7-6d87-4107-9bba-b2f75b5ec290", "{}"),
		Parameters: config.Parameters{
			config.NameParameter: &value.ValueParameter{Value: "Another super cool Launchpad document"},
		},
		Skip:        false,
		Environment: "",
		Group:       "",
	}

	expectedMarkdownConfig := config.Config{
		Coordinate: coordinate.Coordinate{
			Project:  "project",
			Type:     "document",
			ConfigId: "81234567-1234-1234-1234-0123456789ab",
		},
		OriginObjectId: "81234567-1234-1234-1234-0123456789ab",
		Type:           config.DocumentType{Kind: config.MarkdownKind, Private: true},
		Template:       template.NewInMemoryTemplate("81234567-1234-1234-1234-0123456789ab", "# My markdown\n\nSome \"quoted\" text."),
		Parameters: config.Parameters{
			config.NameParameter: &value.ValueParameter{Value: "My markdown"},
		},
	}
	expectedPageConfig := config.Config{
		Coordinate: coordinate.Coordinate{
			Project:  "project",
			Type:     "document",
			ConfigId: "67812345-1234-1234-1234-0123456789ab",
		},
		OriginObjectId: "67812345-1234-1234-1234-0123456789ab",
		Type:           config.DocumentType{Kind: config.PageKind, Private: true},
		Template:       template.NewInMemoryTemplate("67812345-1234-1234-1234-0123456789ab", "{\n  \"html\": \"\\u003cp\\u003eHello, page\\u003c/p\\u003e\",\n  \"version\": 1\n}"),
		Parameters: config.Parameters{
			config.NameParameter: &value.ValueParameter{Value: "My page"},
		},
	}
	expectedInvestigationConfig := config.Config{
		Coordinate: coordinate.Coordinate{
			Project:  "project",
			Type:     "document",
			ConfigId: "78123456-1234-1234-1234-0123456789ab",
		},
		OriginObjectId: "78123456-1234-1234-1234-0123456789ab",
		Type:           config.DocumentType{Kind: config.InvestigationKind, Private: true},
		Template:       template.NewInMemoryTemplate("78123456-1234-1234-1234-0123456789ab", "{\n  \"items\": {\n    \"78123456-aaaa-4bbb-8ccc-0123456789ab\": {\n      \"documentId\": \"23456781-1234-1234-1234-0123456789ab\",\n      \"documentType\": \"notebook\",\n      \"id\": \"78123456-aaaa-4bbb-8ccc-0123456789ab\",\n      \"metadata\": {\n        \"addedAt\": \"2025-01-14T14:52:39.780Z\",\n        \"addedBy\": {\n          \"userId\": \"01234567-0123-0123-0123-0123456789ab\"\n        },\n        \"rev\": 0\n      },\n      \"parentId\": null,\n      \"title\": \"My notebook\",\n      \"type\": \"document\"\n    }\n  },\n  \"schemaVersion\": 1\n}"),
		Parameters: config.Parameters{
			config.NameParameter: &value.ValueParameter{Value: "My investigation"},
		},
	}
	expectedOnionLogsDashboardConfig := config.Config{
		Coordinate: coordinate.Coordinate{
			Project:  "project",
			Type:     "document",
			ConfigId: "34567812-1234-1234-1234-0123456789ab",
		},
		OriginObjectId: "34567812-1234-1234-1234-0123456789ab",
		Type:           config.DocumentType{Kind: config.OnionLogsDashboardKind, Private: true},
		Template:       template.NewInMemoryTemplate("34567812-1234-1234-1234-0123456789ab", "{}"),
		Parameters: config.Parameters{
			config.NameParameter: &value.ValueParameter{Value: "Onion logs dashboard"},
		},
	}
	expectedAIAgentDefinitionConfig := config.Config{
		Coordinate: coordinate.Coordinate{
			Project:  "project",
			Type:     "document",
			ConfigId: "45678123-1234-1234-1234-0123456789ab",
		},
		OriginObjectId: "45678123-1234-1234-1234-0123456789ab",
		Type:           config.DocumentType{Kind: config.AIAgentDefinitionKind, Private: true},
		Template:       template.NewInMemoryTemplate("45678123-1234-1234-1234-0123456789ab", "# My AI agent definition\n\nYou are a \"helpful\" agent."),
		Parameters: config.Parameters{
			config.NameParameter: &value.ValueParameter{Value: "My AI agent definition"},
		},
	}
	expectedAIAgentResourceConfig := config.Config{
		Coordinate: coordinate.Coordinate{
			Project:  "project",
			Type:     "document",
			ConfigId: "56781234-1234-1234-1234-0123456789ab",
		},
		OriginObjectId: "56781234-1234-1234-1234-0123456789ab",
		Type:           config.DocumentType{Kind: config.AIAgentResourceKind, Private: true},
		Template:       template.NewInMemoryTemplate("56781234-1234-1234-1234-0123456789ab", "---\nname: my-resource\n---\n\n# My AI agent resource\n\nSome \"quoted\" text."),
		Parameters: config.Parameters{
			config.NameParameter: &value.ValueParameter{Value: "My AI agent resource"},
		},
	}

	t.Run("download of all document kinds in one go works", func(t *testing.T) {

		serverURL, client := newDocumentsTestServer(t,
			map[string]listResponse{
				"dashboard":            {statusCode: http.StatusOK, file: "./testdata/listDashboardDocuments.json"},
				"notebook":             {statusCode: http.StatusOK, file: "./testdata/listNotebookDocuments.json"},
				"launchpad":            {statusCode: http.StatusOK, file: "./testdata/listLaunchpadDocuments.json"},
				"markdown":             {statusCode: http.StatusOK, file: "./testdata/listMarkdownDocuments.json"},
				"page":                 {statusCode: http.StatusOK, file: "./testdata/listPageDocuments.json"},
				"investigation":        {statusCode: http.StatusOK, file: "./testdata/listInvestigationDocuments.json"},
				"onion-logs-dashboard": {statusCode: http.StatusOK, file: "./testdata/listOnionLogsDashboardDocuments.json"},
				"ai-agent-definition":  {statusCode: http.StatusOK, file: "./testdata/listAIAgentDefinitionDocuments.json"},
				"ai-agent-resource":    {statusCode: http.StatusOK, file: "./testdata/listAIAgentResourceDocuments.json"},
			},
			map[string]documentResponse{
				"12345678-1234-1234-1234-0123456789ab": {"./testdata/getDashboardDocument.txt", "LGaFEwDyfzC3cW23idF7YWRXxPuNGk"},
				"23456781-1234-1234-1234-0123456789ab": {"./testdata/getNotebookDocument-1.txt", "LGaFEwDyfzC3cW23idF7YWRXxPuNGk"},
				"my-custom-id":                         {"./testdata/getNotebookWithCustomID.txt", "LGaFEwDyfzC3cW23idF7YWRXxPuNGk"},
				"1d10690f-7e21-4757-a8bd-bf3a723efc4a": {"./testdata/getLaunchpadDocument-1.txt", "WYwl3-IPtOFH1PoqAJPJK8NCSfoAmaYvjfxD"},
				"801b0ef7-6d87-4107-9bba-b2f75b5ec290": {"./testdata/getLaunchpadDocument-2.txt", "7JMn-qLHCElqdRsKLhKfTjCYZPd7oJaWx4tu52bd"},
				"81234567-1234-1234-1234-0123456789ab": {"./testdata/getMarkdownDocument.txt", "MarkdownbndryFFFFFFFFFFFFFFFFFFFFFFF"},
				"67812345-1234-1234-1234-0123456789ab": {"./testdata/getPageDocument.txt", "PagebndryDDDDDDDDDDDDDDDDDDDDDDDDDDD"},
				"78123456-1234-1234-1234-0123456789ab": {"./testdata/getInvestigationDocument.txt", "InvestigationbndryEEEEEEEEEEEEEEEEEEEE"},
				"34567812-1234-1234-1234-0123456789ab": {"./testdata/getOnionLogsDashboardDocument.txt", "Onion1bndryAAAAAAAAAAAAAAAAAAAAAAAA"},
				"45678123-1234-1234-1234-0123456789ab": {"./testdata/getAIAgentDefinitionDocument.txt", "AgentDefbndryBBBBBBBBBBBBBBBBBBBBBBB"},
				"56781234-1234-1234-1234-0123456789ab": {"./testdata/getAIAgentResourceDocument.txt", "AgentResbndryCCCCCCCCCCCCCCCCCCCCCCC"},
			})

		documentClient := documents.NewClient(rest.NewClient(serverURL, client))
		documentApi := document.NewDownloadAPI(documentClient)
		result, err := documentApi.Download(t.Context(), "project")
		assert.NoError(t, err)
		assert.Len(t, result, 1)

		// expect one dashboard, two notebooks, two launchpads and one of each remaining kind
		require.Len(t, result["document"], 11)

		dashboardConfig := result["document"][0]
		assert.Empty(t, cmp.Diff(expectedDashboardConfig, dashboardConfig, templateComparer))

		notebookConfig1 := result["document"][1]
		assert.Empty(t, cmp.Diff(expectedNotebookConfig1, notebookConfig1, templateComparer))

		notebookConfig2 := result["document"][2]
		assert.Empty(t, cmp.Diff(expectedNotebookConfig2, notebookConfig2, templateComparer))

		launchpad1 := result["document"][3]
		assert.Empty(t, cmp.Diff(expectedLaunchpad1Config, launchpad1, templateComparer))

		launchpad2 := result["document"][4]
		assert.Empty(t, cmp.Diff(expectedLaunchpad2Config, launchpad2, templateComparer))

		assert.Empty(t, cmp.Diff(expectedMarkdownConfig, result["document"][5], templateComparer))

		assert.Empty(t, cmp.Diff(expectedPageConfig, result["document"][6], templateComparer))

		assert.Empty(t, cmp.Diff(expectedInvestigationConfig, result["document"][7], templateComparer))

		assert.Empty(t, cmp.Diff(expectedOnionLogsDashboardConfig, result["document"][8], templateComparer))

		assert.Empty(t, cmp.Diff(expectedAIAgentDefinitionConfig, result["document"][9], templateComparer))

		assert.Empty(t, cmp.Diff(expectedAIAgentResourceConfig, result["document"][10], templateComparer))
	})

	t.Run("no error downloading documents with faulty client", func(t *testing.T) {
		server := httptest.NewServer(testutils.NoCallsMux(t))
		defer server.Close()
		serverURL, err := url.Parse(server.URL)
		require.NoError(t, err)

		documentClient := documents.NewClient(rest.NewClient(serverURL, &http.Client{Transport: &testutils.ErrorTransport{}}))
		documentApi := document.NewDownloadAPI(documentClient)
		result, err := documentApi.Download(t.Context(), "project")
		assert.NoError(t, err)
		assert.Len(t, result, 1)
		assert.True(t, true)

		// expect no dashboards or notebooks
		require.Len(t, result["document"], 0)
	})

	t.Run("other documents are written even if one fails", func(t *testing.T) {

		emptyList := `{"documents": [], "nextPageKey": null, "totalCount": 0}`
		serverURL, client := newDocumentsTestServer(t,
			map[string]listResponse{
				"dashboard":            {statusCode: http.StatusBadRequest, body: "{}"},
				"notebook":             {statusCode: http.StatusOK, file: "./testdata/listNotebookDocuments.json"},
				"launchpad":            {statusCode: http.StatusOK, file: "./testdata/listLaunchpadDocuments.json"},
				"markdown":             {statusCode: http.StatusOK, body: emptyList},
				"page":                 {statusCode: http.StatusOK, body: emptyList},
				"investigation":        {statusCode: http.StatusOK, body: emptyList},
				"onion-logs-dashboard": {statusCode: http.StatusOK, body: emptyList},
				"ai-agent-definition":  {statusCode: http.StatusOK, body: emptyList},
				"ai-agent-resource":    {statusCode: http.StatusOK, body: emptyList},
			},
			map[string]documentResponse{
				"23456781-1234-1234-1234-0123456789ab": {"./testdata/getNotebookDocument-1.txt", "LGaFEwDyfzC3cW23idF7YWRXxPuNGk"},
				"my-custom-id":                         {"./testdata/getNotebookWithCustomID.txt", "LGaFEwDyfzC3cW23idF7YWRXxPuNGk"},
				"1d10690f-7e21-4757-a8bd-bf3a723efc4a": {"./testdata/getLaunchpadDocument-1.txt", "WYwl3-IPtOFH1PoqAJPJK8NCSfoAmaYvjfxD"},
				"801b0ef7-6d87-4107-9bba-b2f75b5ec290": {"./testdata/getLaunchpadDocument-2.txt", "7JMn-qLHCElqdRsKLhKfTjCYZPd7oJaWx4tu52bd"},
			})

		documentClient := documents.NewClient(rest.NewClient(serverURL, client))
		documentApi := document.NewDownloadAPI(documentClient)
		result, err := documentApi.Download(t.Context(), "project")
		assert.NoError(t, err)
		assert.Len(t, result, 1)

		// expect two notebooks and two launchpads (no dashboard)
		require.Len(t, result["document"], 4)
		notebookConfig1 := result["document"][0]
		assert.Empty(t, cmp.Diff(expectedNotebookConfig1, notebookConfig1, templateComparer))

		notebookConfig2 := result["document"][1]
		assert.Empty(t, cmp.Diff(expectedNotebookConfig2, notebookConfig2, templateComparer))

		launchpad1 := result["document"][2]
		assert.Empty(t, cmp.Diff(expectedLaunchpad1Config, launchpad1, templateComparer))

		launchpad2 := result["document"][3]
		assert.Empty(t, cmp.Diff(expectedLaunchpad2Config, launchpad2, templateComparer))
	})

}

// listResponse is served for a document list request; the body is read from file if set.
type listResponse struct {
	statusCode int
	file       string
	body       string
}

type documentResponse struct {
	file     string
	boundary string
}

// newDocumentsTestServer serves document lists by type filter and individual documents by ID.
func newDocumentsTestServer(t *testing.T, lists map[string]listResponse, docs map[string]documentResponse) (*url.URL, *http.Client) {
	t.Helper()
	mux := testutils.NoCallsMux(t)
	mux.HandleFunc("GET /platform/document/v1/documents", func(w http.ResponseWriter, r *http.Request) {
		filter := r.URL.Query().Get("filter")
		for docType, resp := range lists {
			if filter != "type=='"+docType+"'" {
				continue
			}
			body := resp.body
			if resp.file != "" {
				data, err := os.ReadFile(resp.file)
				assert.NoError(t, err)
				body = string(data)
			}
			testutils.WriteJSON(w, resp.statusCode, body)
			return
		}
		t.Errorf("unexpected list filter: %q", filter)
	})
	for id, resp := range docs {
		mux.HandleFunc("GET /platform/document/v1/documents/"+id, func(w http.ResponseWriter, r *http.Request) {
			data, err := os.ReadFile(resp.file)
			assert.NoError(t, err)
			w.Header().Set("Content-Type", "multipart/form-data;boundary="+resp.boundary)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data)
		})
	}
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	serverURL, err := url.Parse(server.URL)
	require.NoError(t, err)
	return serverURL, server.Client()
}

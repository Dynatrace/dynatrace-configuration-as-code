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

package document

import (
	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/documents"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config"
)

// Document types that the core library's documents client does not name yet. The client accepts any type string.
const (
	markdownDocumentType      documents.DocumentType = "markdown"
	pageDocumentType          documents.DocumentType = "page"
	investigationDocumentType documents.DocumentType = "investigation"
)

// supportedDocumentTypes are all document types supported by Monaco.
// due to the current test setup, the types must be downloaded in order. This should be changed eventually.
var supportedDocumentTypes = []documents.DocumentType{
	documents.Dashboard,
	documents.Notebook,
	documents.Launchpad,
	markdownDocumentType,
	pageDocumentType,
	investigationDocumentType,
	documents.OnionLogsDashboard,
	documents.AIAgentDefinition,
	documents.AIAgentResource,
}

// documentTypeToKind maps document types to config document kinds
var documentTypeToKind = map[string]config.DocumentKind{
	documents.Dashboard:          config.DashboardKind,
	documents.Notebook:           config.NotebookKind,
	documents.Launchpad:          config.LaunchpadKind,
	markdownDocumentType:         config.MarkdownKind,
	pageDocumentType:             config.PageKind,
	investigationDocumentType:    config.InvestigationKind,
	documents.OnionLogsDashboard: config.OnionLogsDashboardKind,
	documents.AIAgentDefinition:  config.AIAgentDefinitionKind,
	documents.AIAgentResource:    config.AIAgentResourceKind,
}

// documentKindToType maps config document kinds to document types
var documentKindToType = map[config.DocumentKind]documents.DocumentType{
	config.DashboardKind:          documents.Dashboard,
	config.NotebookKind:           documents.Notebook,
	config.LaunchpadKind:          documents.Launchpad,
	config.MarkdownKind:           markdownDocumentType,
	config.PageKind:               pageDocumentType,
	config.InvestigationKind:      investigationDocumentType,
	config.OnionLogsDashboardKind: documents.OnionLogsDashboard,
	config.AIAgentDefinitionKind:  documents.AIAgentDefinition,
	config.AIAgentResourceKind:    documents.AIAgentResource,
}

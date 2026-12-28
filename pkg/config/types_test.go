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

package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDocumentKind_ContentFormatAndFileExtension(t *testing.T) {
	tests := []struct {
		kind              DocumentKind
		expectedFormat    DocumentContentFormat
		expectedExtension string
	}{
		{DashboardKind, DocumentContentFormatJSON, ".json"},
		{NotebookKind, DocumentContentFormatJSON, ".json"},
		{LaunchpadKind, DocumentContentFormatJSON, ".json"},
		{MarkdownKind, DocumentContentFormatMarkdown, ".md"},
		{PageKind, DocumentContentFormatJSON, ".json"},
		{InvestigationKind, DocumentContentFormatJSON, ".json"},
		{OnionLogsDashboardKind, DocumentContentFormatJSON, ".json"},
		{AIAgentDefinitionKind, DocumentContentFormatMarkdown, ".md"},
		{AIAgentResourceKind, DocumentContentFormatMarkdown, ".md"},
	}
	for _, tt := range tests {
		t.Run(string(tt.kind), func(t *testing.T) {
			format, err := tt.kind.ContentFormat()

			require.NoError(t, err)
			assert.Equal(t, tt.expectedFormat, format)
			assert.Equal(t, tt.expectedExtension, format.FileExtension())
		})
	}
}

func TestDocumentKind_ContentFormat_ErrorsOnUnknownKind(t *testing.T) {
	_, err := DocumentKind("unknown-kind").ContentFormat()

	assert.EqualError(t, err, `unknown document kind "unknown-kind"`)
}

func TestTemplateFormat(t *testing.T) {
	tests := []struct {
		name           string
		configType     Type
		expectedFormat DocumentContentFormat
	}{
		{"markdown document", DocumentType{Kind: AIAgentResourceKind}, DocumentContentFormatMarkdown},
		{"json document", DocumentType{Kind: DashboardKind}, DocumentContentFormatJSON},
		{"classic config", ClassicApiType{Api: "alerting-profile"}, DocumentContentFormatJSON},
		{"settings config", SettingsType{SchemaId: "builtin:alerting.profile"}, DocumentContentFormatJSON},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			format, err := TemplateFormat(tt.configType)

			require.NoError(t, err)
			assert.Equal(t, tt.expectedFormat, format)
		})
	}
}

func TestTemplateFormat_ErrorsOnUnknownDocumentKind(t *testing.T) {
	_, err := TemplateFormat(DocumentType{Kind: "unknown-kind"})

	assert.Error(t, err)
}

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
		{OnionLogsDashboardKind, DocumentContentFormatJSON, ".json"},
		{AIAgentDefinitionKind, DocumentContentFormatMarkdown, ".md"},
		{AIAgentResourceKind, DocumentContentFormatMarkdown, ".md"},
		{"unknown-kind", DocumentContentFormatJSON, ".json"},
	}
	for _, tt := range tests {
		t.Run(string(tt.kind), func(t *testing.T) {
			assert.Equal(t, tt.expectedFormat, tt.kind.ContentFormat())
			assert.Equal(t, tt.expectedExtension, tt.kind.ContentFormat().FileExtension())
		})
	}
}

func TestTemplateFormat(t *testing.T) {
	assert.Equal(t, DocumentContentFormatMarkdown, TemplateFormat(DocumentType{Kind: AIAgentResourceKind}))
	assert.Equal(t, DocumentContentFormatJSON, TemplateFormat(DocumentType{Kind: DashboardKind}))
	assert.Equal(t, DocumentContentFormatJSON, TemplateFormat(ClassicApiType{Api: "alerting-profile"}))
	assert.Equal(t, DocumentContentFormatJSON, TemplateFormat(SettingsType{SchemaId: "builtin:alerting.profile"}))
}

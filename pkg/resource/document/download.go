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
	"context"
	"encoding/json"
	"fmt"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/documents"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/internal/idutils"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/internal/log"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config/coordinate"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config/parameter"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config/parameter/value"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config/template"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/project"
)

type DownloadSource interface {
	List(ctx context.Context, filter string) (documents.ListResponse, error)
	Get(ctx context.Context, id string) (documents.Response, error)
}

type DownloadAPI struct {
	documentSource DownloadSource
}

func NewDownloadAPI(documentSource DownloadSource) *DownloadAPI {
	return &DownloadAPI{documentSource}
}

func (a DownloadAPI) Download(ctx context.Context, projectName string) (project.ConfigsPerType, error) {
	log.InfoContext(ctx, "Downloading documents")

	var allConfigs []config.Config
	for _, docKind := range supportedDocumentTypes {
		configs := downloadDocumentsOfType(ctx, a.documentSource, projectName, docKind)
		allConfigs = append(allConfigs, configs...)
	}

	return project.ConfigsPerType{
		string(config.DocumentTypeID): allConfigs,
	}, nil
}

func downloadDocumentsOfType(ctx context.Context, documentSource DownloadSource, projectName string, documentType string) []config.Config {
	log.With(log.TypeAttr("document")).DebugContext(ctx, "Downloading documents of type '%s'", documentType)

	listResponse, err := documentSource.List(ctx, fmt.Sprintf("type=='%s'", documentType))
	if err != nil {
		log.With(log.TypeAttr("document"), log.ErrorAttr(err)).ErrorContext(ctx, "Failed to list all documents of type '%s': %v", documentType, err)
		return nil
	}

	var configs []config.Config

	for _, response := range listResponse.Responses {
		// skip downloading ready-made documents - these are presets that cannot be redeployed
		if isReadyMadeByAnAppOrExtension(response.Metadata) {
			continue
		}

		cfg, err := convertDocumentResponse(ctx, documentSource, projectName, response)
		if err != nil {
			log.With(log.TypeAttr("document"), log.ErrorAttr(err)).ErrorContext(ctx, "Failed to convert document '%s' of type '%s': %v", response.ID, documentType, err)
			continue
		}
		configs = append(configs, cfg)
	}

	log.With(log.TypeAttr("document")).DebugContext(ctx, "Downloaded %d documents of type '%s'", len(configs), documentType)

	return configs
}

func isReadyMadeByAnAppOrExtension(metadata documents.Metadata) bool {
	return ((metadata.OriginAppID != nil) && (len(*metadata.OriginAppID) > 0)) || (metadata.OriginExtensionID != nil) && (len(*metadata.OriginExtensionID) > 0)
}

func convertDocumentResponse(ctx context.Context, documentSource DownloadSource, projectName string, response documents.Response) (config.Config, error) {
	documentType, err := getDocumentTypeFromResponse(response)
	if err != nil {
		return config.Config{}, err
	}

	documentResponse, err := documentSource.Get(ctx, response.ID)
	if err != nil {
		return config.Config{}, fmt.Errorf("failed to get document: %w", err)
	}

	params := map[string]parameter.Parameter{
		config.NameParameter: &value.ValueParameter{Value: documentResponse.Name},
	}

	templateFromResponse, err := createTemplateFromResponse(documentResponse, documentType.Kind)
	if err != nil {
		return config.Config{}, fmt.Errorf("failed to create template: %w", err)
	}

	return config.Config{
		Template: templateFromResponse,
		Coordinate: coordinate.Coordinate{
			Project:  projectName,
			Type:     string(config.DocumentTypeID),
			ConfigId: documentResponse.ID,
		},
		Type:           documentType,
		Parameters:     params,
		OriginObjectId: documentResponse.ID,
	}, nil
}

func createTemplateFromResponse(response documents.Response, kind config.DocumentKind) (template.Template, error) {
	contentFormat, err := kind.ContentFormat()
	if err != nil {
		return nil, err
	}

	content := string(response.Data)
	if contentFormat == config.DocumentContentFormatJSON {
		prettyJSON, err := prettyPrintJSON(response.Data)
		if err != nil {
			return nil, err
		}
		content = prettyJSON
	}

	return template.NewInMemoryTemplate(response.ID, content), nil
}

func prettyPrintJSON(data []byte) (string, error) {
	var parsed map[string]any
	if err := json.Unmarshal(data, &parsed); err != nil {
		return "", fmt.Errorf("failed to unmarshal JSON: %w", err)
	}

	prettyJSON, err := json.MarshalIndent(parsed, "", "  ")
	if err != nil {
		return "", fmt.Errorf("failed to marshal JSON: %w", err)
	}

	return string(prettyJSON), nil
}

func getDocumentTypeFromResponse(response documents.Response) (config.DocumentType, error) {
	kind, f := documentTypeToKind[response.Type]
	if !f {
		return config.DocumentType{}, fmt.Errorf("unsupported document type: %s", response.Type)
	}

	if idutils.IsUUID(response.ID) {
		return config.DocumentType{Kind: kind, Private: response.IsPrivate, Labels: response.Labels, Description: response.Description}, nil
	}

	// if the ID is not a UUID, it is a custom ID
	return config.DocumentType{Kind: kind, Private: response.IsPrivate, CustomID: response.ID, Labels: response.Labels, Description: response.Description}, nil
}

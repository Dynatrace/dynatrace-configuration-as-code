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

package syntheticlocation

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/api"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/synthetic"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/internal/log"
	escTemplate "github.com/dynatrace/dynatrace-configuration-as-code/v2/internal/template"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/internal/templatetools"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config/coordinate"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config/parameter/value"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config/template"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/project"
)

type DownloadSource interface {
	ListLocations(ctx context.Context, opts synthetic.ListLocationsOptions) (api.ListResponse, error)
	GetLocation(ctx context.Context, id string) (api.Response, error)
}

type DownloadAPI struct {
	source DownloadSource
}

func NewDownloadAPI(source DownloadSource) *DownloadAPI {
	return &DownloadAPI{source: source}
}

func (a DownloadAPI) Download(ctx context.Context, projectName string) (project.ConfigsPerType, error) {
	log.InfoContext(ctx, "Downloading %s", config.SyntheticLocationID)
	logger := log.With(log.TypeAttr(config.SyntheticLocationID))

	locations, err := listPrivateLocations(ctx, a.source)
	if err != nil {
		logger.With(log.ErrorAttr(err)).ErrorContext(ctx, "Failed to fetch the list of existing %s configs: %v", config.SyntheticLocationID, err)
		return nil, nil
	}

	configs := make([]config.Config, 0, len(locations))
	for _, l := range locations {
		c, err := a.downloadLocation(ctx, projectName, l.ID)
		if err != nil {
			logger.With(log.ErrorAttr(err)).ErrorContext(ctx, "Failed to download synthetic location with id %q: %v", l.ID, err)
			continue
		}
		configs = append(configs, c)
	}

	return project.ConfigsPerType{string(config.SyntheticLocationID): configs}, nil
}

func (a DownloadAPI) downloadLocation(ctx context.Context, projectName, id string) (config.Config, error) {
	resp, err := a.source.GetLocation(ctx, id)
	if err != nil {
		return config.Config{}, err
	}
	return createConfig(projectName, id, resp.Data)
}

func createConfig(projectName, id string, data []byte) (config.Config, error) {
	name, err := extractName(data)
	if err != nil {
		return config.Config{}, err
	}

	jsonObj, err := templatetools.NewJSONObject(escTemplate.UseGoTemplatesForDoubleCurlyBraces(data))
	if err != nil {
		return config.Config{}, fmt.Errorf("failed to unmarshal payload: %w", err)
	}

	jsonObj.Delete("id")
	jsonObj.Parameterize(config.NameParameter)

	jsonRaw, err := jsonObj.ToJSON(true)
	if err != nil {
		return config.Config{}, fmt.Errorf("failed to marshal payload: %w", err)
	}

	return config.Config{
		Template: template.NewInMemoryTemplate(id, string(jsonRaw)),
		Coordinate: coordinate.Coordinate{
			Project:  projectName,
			Type:     string(config.SyntheticLocationID),
			ConfigId: id,
		},
		OriginObjectId: id,
		Type:           config.SyntheticLocation{},
		Parameters:     config.Parameters{config.NameParameter: &value.ValueParameter{Value: name}},
	}, nil
}

func extractName(data []byte) (string, error) {
	var payload struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return "", fmt.Errorf("failed to unmarshal payload: %w", err)
	}
	if payload.Name == "" {
		return "", fmt.Errorf("API payload is missing '%s'", config.NameParameter)
	}
	return payload.Name, nil
}

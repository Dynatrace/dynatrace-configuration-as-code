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

package syntheticmonitor

import (
	"context"
	"fmt"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/api"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/synthetic"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/internal/log"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/internal/templatetools"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config/coordinate"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config/template"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/project"
)

type DownloadSource interface {
	ListMonitors(ctx context.Context, opts synthetic.ListMonitorsOptions) (api.ListResponse, error)
	GetMonitor(ctx context.Context, id string) (api.Response, error)
}

type DownloadAPI struct {
	source DownloadSource
}

func NewDownloadAPI(source DownloadSource) *DownloadAPI {
	return &DownloadAPI{source: source}
}

func (a DownloadAPI) Download(ctx context.Context, projectName string) (project.ConfigsPerType, error) {
	log.InfoContext(ctx, "Downloading %s", config.SyntheticMonitorID)
	logger := log.With(log.TypeAttr(config.SyntheticMonitorID))

	ids, err := listMonitorIDs(ctx, a.source, synthetic.ListMonitorsOptions{})
	if err != nil {
		logger.With(log.ErrorAttr(err)).ErrorContext(ctx, "Failed to fetch the list of existing %s configs: %v", config.SyntheticMonitorID, err)
		return nil, nil
	}

	configs := make([]config.Config, 0, len(ids))
	for _, id := range ids {
		c, err := a.downloadMonitor(ctx, projectName, id)
		if err != nil {
			logger.With(log.ErrorAttr(err)).ErrorContext(ctx, "Failed to download synthetic monitor with id %q: %v", id, err)
			continue
		}
		configs = append(configs, c)
	}

	return project.ConfigsPerType{string(config.SyntheticMonitorID): configs}, nil
}

func (a DownloadAPI) downloadMonitor(ctx context.Context, projectName, id string) (config.Config, error) {
	resp, err := a.source.GetMonitor(ctx, id)
	if err != nil {
		return config.Config{}, err
	}
	return createConfig(projectName, id, resp.Data)
}

func createConfig(projectName, id string, data []byte) (config.Config, error) {
	jsonObj, err := templatetools.NewJSONObject(data)
	if err != nil {
		return config.Config{}, fmt.Errorf("failed to unmarshal payload: %w", err)
	}

	jsonObj.Delete("id", "externalId")

	jsonRaw, err := jsonObj.ToJSON(true)
	if err != nil {
		return config.Config{}, fmt.Errorf("failed to marshal payload: %w", err)
	}

	return config.Config{
		Template: template.NewInMemoryTemplate(id, string(jsonRaw)),
		Coordinate: coordinate.Coordinate{
			Project:  projectName,
			Type:     string(config.SyntheticMonitorID),
			ConfigId: id,
		},
		OriginObjectId: id,
		Type:           config.SyntheticMonitor{},
		Parameters:     make(config.Parameters),
	}, nil
}

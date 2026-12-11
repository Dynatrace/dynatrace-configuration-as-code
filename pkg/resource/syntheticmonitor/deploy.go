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
	"encoding/json"
	"fmt"
	"time"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/api"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/synthetic"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/internal/idutils"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config/entities"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config/parameter"
	deployErrors "github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/deploy/errors"
)

type DeploySource interface {
	ListMonitors(ctx context.Context, opts synthetic.ListMonitorsOptions) (api.ListResponse, error)
	CreateMonitor(ctx context.Context, body []byte) (api.Response, error)
	UpdateMonitor(ctx context.Context, id string, body []byte) (api.Response, error)
}

type DeployAPI struct {
	source DeploySource
}

func NewDeployAPI(source DeploySource) *DeployAPI {
	return &DeployAPI{source}
}

type monitorResponse struct {
	ID string `json:"id"`
}

func (d DeployAPI) Deploy(ctx context.Context, properties parameter.Properties, renderedConfig string, c *config.Config) (entities.ResolvedEntity, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	externalID := idutils.GenerateExternalID(c.Coordinate)
	payload, err := addExternalID(externalID, renderedConfig)
	if err != nil {
		return entities.ResolvedEntity{}, deployErrors.NewConfigDeployErr(c, "failed to add externalId to synthetic monitor payload").WithError(err)
	}

	id, err := d.upsert(ctx, c, externalID, payload)
	if err != nil {
		return entities.ResolvedEntity{}, err
	}
	return createResolvedEntity(id, properties, c), nil
}

func (d DeployAPI) upsert(ctx context.Context, c *config.Config, externalID string, payload []byte) (string, error) {
	//Strategy 1 when OriginObjectId is set we update the object
	if c.OriginObjectId != "" {
		updated, err := d.updateIfExists(ctx, c.OriginObjectId, payload)
		if err != nil {
			return "", deployErrors.NewConfigDeployErr(c, fmt.Sprintf("failed to update synthetic monitor with id %q", c.OriginObjectId)).WithError(err)
		}
		if updated {
			return c.OriginObjectId, nil
		}
	}

	//Strategy 2 is to try to find a match via external ID and update it
	matchID, err := findMonitorIDByExternalID(ctx, d.source, externalID)
	if err != nil {
		return "", deployErrors.NewConfigDeployErr(c, fmt.Sprintf("failed to find synthetic monitor with externalId %q", externalID)).WithError(err)
	}

	if matchID != "" {
		if _, err := d.source.UpdateMonitor(ctx, matchID, payload); err != nil {
			return "", deployErrors.NewConfigDeployErr(c, fmt.Sprintf("failed to update synthetic monitor with externalId %q", externalID)).WithError(err)
		}
		return matchID, nil
	}

	//Strategy 3 is to create a new object
	id, err := d.create(ctx, payload)
	if err != nil {
		return "", deployErrors.NewConfigDeployErr(c, fmt.Sprintf("failed to create synthetic monitor with externalId %q", externalID)).WithError(err)
	}
	return id, nil
}

// updateIfExists returns false without an error if no monitor with the given id exists.
func (d DeployAPI) updateIfExists(ctx context.Context, id string, payload []byte) (bool, error) {
	_, err := d.source.UpdateMonitor(ctx, id, payload)
	if api.IsNotFoundError(err) {
		return false, nil
	}
	return err == nil, err
}

func (d DeployAPI) create(ctx context.Context, payload []byte) (string, error) {
	resp, err := d.source.CreateMonitor(ctx, payload)
	if err != nil {
		return "", err
	}

	var m monitorResponse
	if err := json.Unmarshal(resp.Data, &m); err != nil {
		return "", fmt.Errorf("failed to unmarshal create response: %w", err)
	}
	return m.ID, nil
}

func addExternalID(externalID, renderedConfig string) ([]byte, error) {
	var payload map[string]any
	if err := json.Unmarshal([]byte(renderedConfig), &payload); err != nil {
		return nil, fmt.Errorf("failed to parse synthetic monitor payload: %w", err)
	}
	payload["externalId"] = externalID
	return json.Marshal(payload)
}

func createResolvedEntity(id string, properties parameter.Properties, c *config.Config) entities.ResolvedEntity {
	properties[config.IdParameter] = id
	return entities.ResolvedEntity{
		Coordinate: c.Coordinate,
		Properties: properties,
	}
}

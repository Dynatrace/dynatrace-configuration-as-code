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
	"time"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/api"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/synthetic"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config/entities"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config/parameter"
	deployErrors "github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/deploy/errors"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/resource/extract"
)

type DeploySource interface {
	ListLocations(ctx context.Context, opts synthetic.ListLocationsOptions) (api.ListResponse, error)
	CreateLocation(ctx context.Context, body []byte) (api.Response, error)
	UpdateLocation(ctx context.Context, id string, body []byte) (api.Response, error)
}

type DeployAPI struct {
	source DeploySource
}

func NewDeployAPI(source DeploySource) *DeployAPI {
	return &DeployAPI{source: source}
}

type location struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (d DeployAPI) Deploy(ctx context.Context, properties parameter.Properties, renderedConfig string, c *config.Config) (entities.ResolvedEntity, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	name, err := extract.ConfigName(c, properties)
	if err != nil {
		return entities.ResolvedEntity{}, err
	}

	id, err := d.upsert(ctx, c, name, []byte(renderedConfig))
	if err != nil {
		return entities.ResolvedEntity{}, err
	}
	return createResolvedEntity(id, properties, c), nil
}

func (d DeployAPI) upsert(ctx context.Context, c *config.Config, name string, payload []byte) (string, error) {
	//Strategy 1 when OriginObjectId is set we update the object
	if c.OriginObjectId != "" {
		updated, err := d.updateIfExists(ctx, c.OriginObjectId, payload)
		if err != nil {
			return "", deployErrors.NewConfigDeployErr(c, fmt.Sprintf("failed to update synthetic location with id %q", c.OriginObjectId)).WithError(err)
		}
		if updated {
			return c.OriginObjectId, nil
		}
	}

	//Strategy 2 is to try to find a match with name and update it
	matchID, err := d.findIDByName(ctx, name)
	if err != nil {
		return "", deployErrors.NewConfigDeployErr(c, fmt.Sprintf("failed to find synthetic location with name %q", name)).WithError(err)
	}

	if matchID != "" {
		if _, err = d.source.UpdateLocation(ctx, matchID, payload); err != nil {
			return "", deployErrors.NewConfigDeployErr(c, fmt.Sprintf("failed to update synthetic location with id %q", matchID)).WithError(err)
		}
		return matchID, nil
	}

	//Strategy 3 is to create a new object
	id, err := d.create(ctx, payload)
	if err != nil {
		return "", deployErrors.NewConfigDeployErr(c, fmt.Sprintf("failed to create synthetic location with name %q", name)).WithError(err)
	}
	return id, nil
}

func (d DeployAPI) findIDByName(ctx context.Context, name string) (string, error) {
	resp, err := d.source.ListLocations(ctx, synthetic.ListLocationsOptions{Type: "PRIVATE"})
	if err != nil {
		return "", err
	}

	var found []location
	for _, o := range resp.Objects {
		var l location
		if err := json.Unmarshal(o, &l); err != nil {
			return "", fmt.Errorf("failed to unmarshal synthetic location: %w", err)
		}
		if l.Name == name {
			found = append(found, l)
		}
	}

	switch {
	case len(found) == 0:
		return "", nil
	case len(found) > 1:
		return "", fmt.Errorf("found more than one synthetic location with name %q; matching IDs: %v", name, locationIDs(found))
	default:
		return found[0].ID, nil
	}
}

// updateIfExists returns false without an error if no location with the given id exists.
func (d DeployAPI) updateIfExists(ctx context.Context, id string, payload []byte) (bool, error) {
	_, err := d.source.UpdateLocation(ctx, id, payload)
	if api.IsNotFoundError(err) {
		return false, nil
	}
	return err == nil, err
}

func locationIDs(locations []location) []string {
	ids := make([]string, 0, len(locations))
	for _, l := range locations {
		ids = append(ids, l.ID)
	}
	return ids
}

func (d DeployAPI) create(ctx context.Context, payload []byte) (string, error) {
	resp, err := d.source.CreateLocation(ctx, payload)
	if err != nil {
		return "", err
	}

	var l location
	if err := json.Unmarshal(resp.Data, &l); err != nil {
		return "", fmt.Errorf("failed to unmarshal create response: %w", err)
	}

	return l.ID, nil
}

func createResolvedEntity(id string, properties parameter.Properties, c *config.Config) entities.ResolvedEntity {
	properties[config.IdParameter] = id
	return entities.ResolvedEntity{
		Coordinate: c.Coordinate,
		Properties: properties,
	}
}

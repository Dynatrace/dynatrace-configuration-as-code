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

package synthetic

import (
	"context"
	"fmt"

	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config/entities"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config/parameter"
	deployErrors "github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/deploy/errors"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/resource"
)

// DeployAPI deploys a synthetic config with the Deployable of its resource.
type DeployAPI struct {
	deployables map[config.SyntheticResource]resource.Deployable
}

func NewDeployAPI(monitor, location resource.Deployable) *DeployAPI {
	return &DeployAPI{deployables: map[config.SyntheticResource]resource.Deployable{
		config.SyntheticMonitor:  monitor,
		config.SyntheticLocation: location,
	}}
}

func (d DeployAPI) Deploy(ctx context.Context, properties parameter.Properties, renderedConfig string, c *config.Config) (entities.ResolvedEntity, error) {
	t, ok := c.Type.(config.SyntheticType)
	if !ok {
		return entities.ResolvedEntity{}, deployErrors.NewConfigDeployErr(c, fmt.Sprintf("config was not of expected type %q, but %q", config.SyntheticTypeID, c.Type.ID()))
	}

	deployable, ok := d.deployables[t.Resource]
	if !ok {
		return entities.ResolvedEntity{}, deployErrors.NewConfigDeployErr(c, fmt.Sprintf("unknown synthetic resource %q", t.Resource))
	}
	return deployable.Deploy(ctx, properties, renderedConfig, c)
}

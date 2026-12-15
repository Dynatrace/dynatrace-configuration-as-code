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

package synthetic_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config/entities"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config/parameter"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/resource/synthetic"
)

type namedDeployable string

func (n namedDeployable) Deploy(_ context.Context, _ parameter.Properties, _ string, _ *config.Config) (entities.ResolvedEntity, error) {
	return entities.ResolvedEntity{Properties: parameter.Properties{"deployedBy": string(n)}}, nil
}

func TestDeploy_DispatchesByResource(t *testing.T) {
	api := synthetic.NewDeployAPI(namedDeployable(string(config.SyntheticMonitor)), namedDeployable(string(config.SyntheticLocation)))

	for _, r := range []config.SyntheticResource{config.SyntheticMonitor, config.SyntheticLocation} {
		t.Run(string(r), func(t *testing.T) {
			c := &config.Config{Type: config.SyntheticType{Resource: r}}

			resolved, err := api.Deploy(t.Context(), nil, "{}", c)

			require.NoError(t, err)
			assert.Equal(t, string(r), resolved.Properties["deployedBy"])
		})
	}
}

func TestDeploy_UnknownResource_Errors(t *testing.T) {
	api := synthetic.NewDeployAPI(namedDeployable(string(config.SyntheticMonitor)), namedDeployable(string(config.SyntheticLocation)))
	c := &config.Config{Type: config.SyntheticType{Resource: "unknown"}}

	_, err := api.Deploy(t.Context(), nil, "{}", c)

	assert.ErrorContains(t, err, `unknown synthetic resource "unknown"`)
}

func TestDeploy_WrongType_Errors(t *testing.T) {
	api := synthetic.NewDeployAPI(namedDeployable(string(config.SyntheticMonitor)), namedDeployable(string(config.SyntheticLocation)))
	c := &config.Config{Type: config.Segment{}}

	_, err := api.Deploy(t.Context(), nil, "{}", c)

	assert.ErrorContains(t, err, `config was not of expected type "synthetic-v2"`)
}

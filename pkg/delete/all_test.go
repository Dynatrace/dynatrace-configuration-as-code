//go:build unit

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

package delete_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/dynatrace/dynatrace-configuration-as-code/v2/internal/featureflags"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/api"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/client"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/delete"
)

func TestDeleteAll_Segments(t *testing.T) {
	c := client.TestSegmentsClient{}

	err := delete.All(t.Context(), client.ClientSet{SegmentClient: &c}, api.APIs{})
	assert.Error(t, err, "unimplemented")
}

func TestDeleteAll_SLOv2(t *testing.T) {
	c := client.TestServiceLevelObjectiveClient{}

	err := delete.All(t.Context(), client.ClientSet{ServiceLevelObjectiveClient: &c}, api.APIs{})
	assert.Error(t, err, "unimplemented")
}

func TestDeleteAll_CredentialVaultV2(t *testing.T) {
	// the test client returns an "unimplemented" error on every call, so an error means the purger was invoked
	c := client.TestCredentialVaultClient{}

	t.Run("With enabled FF", func(t *testing.T) {
		t.Setenv(featureflags.CredentialVaultV2.EnvName(), "true")

		err := delete.All(t.Context(), client.ClientSet{CredentialVaultClient: &c}, api.APIs{})
		assert.Error(t, err)
	})

	t.Run("With disabled FF", func(t *testing.T) {
		t.Setenv(featureflags.CredentialVaultV2.EnvName(), "false")

		err := delete.All(t.Context(), client.ClientSet{CredentialVaultClient: &c}, api.APIs{})
		assert.NoError(t, err)
	})
}

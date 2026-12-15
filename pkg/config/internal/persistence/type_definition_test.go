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

package persistence

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v2"

	"github.com/dynatrace/dynatrace-configuration-as-code/v2/internal/featureflags"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config"
)

func unmarshalTypeDefinition(t *testing.T, input string) (TypeDefinition, error) {
	t.Helper()
	var td TypeDefinition
	err := yaml.Unmarshal([]byte(input), &td)
	return td, err
}

func TestTypeDefinition_UnmarshalYAML_Shorthand(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected config.Type
	}{
		{name: "classic api", input: "alerting-profile", expected: config.ClassicApiType{Api: "alerting-profile"}},
		{name: "bucket", input: BucketType, expected: config.BucketType{}},
		{name: "segment", input: SegmentType, expected: config.Segment{}},
		{name: "slo-v2", input: ServiceLevelObjectiveType, expected: config.ServiceLevelObjective{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			td, err := unmarshalTypeDefinition(t, tt.input)

			require.NoError(t, err)
			assert.Equal(t, TypeDefinition{Type: tt.expected}, td)
		})
	}
}

func TestTypeDefinition_UnmarshalYAML_CredentialVaultShorthand(t *testing.T) {
	t.Run("feature flag enabled", func(t *testing.T) {
		t.Setenv(featureflags.CredentialVaultV2.EnvName(), "true")

		td, err := unmarshalTypeDefinition(t, CredentialVaultType)

		require.NoError(t, err)
		assert.Equal(t, TypeDefinition{Type: config.CredentialVault{}}, td)
	})

	t.Run("feature flag disabled", func(t *testing.T) {
		t.Setenv(featureflags.CredentialVaultV2.EnvName(), "false")

		_, err := unmarshalTypeDefinition(t, CredentialVaultType)

		assert.ErrorContains(t, err, `unknown config-type "credential-vault-v2"`)
	})
}

func TestTypeDefinition_UnmarshalYAML_SyntheticV2(t *testing.T) {
	tests := []struct {
		input    string
		expected config.Type
	}{
		{input: "synthetic-v2:\n  resource: synthetic-v2-monitor", expected: config.SyntheticType{Resource: config.SyntheticMonitor}},
		{input: "synthetic-v2:\n  resource: synthetic-v2-location", expected: config.SyntheticType{Resource: config.SyntheticLocation}},
	}

	for _, tt := range tests {
		t.Run(tt.input+" with feature flag enabled", func(t *testing.T) {
			t.Setenv(featureflags.SyntheticV2.EnvName(), "true")

			td, err := unmarshalTypeDefinition(t, tt.input)

			require.NoError(t, err)
			assert.Equal(t, TypeDefinition{Type: tt.expected}, td)
		})

		t.Run(tt.input+" with feature flag disabled", func(t *testing.T) {
			t.Setenv(featureflags.SyntheticV2.EnvName(), "false")

			_, err := unmarshalTypeDefinition(t, tt.input)

			assert.ErrorContains(t, err, `unknown config-type "synthetic-v2"`)
		})
	}
}

func TestTypeDefinition_UnmarshalYAML_Api(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected TypeDefinition
	}{
		{
			name:     "api shorthand",
			input:    "api: alerting-profile",
			expected: TypeDefinition{Type: config.ClassicApiType{Api: "alerting-profile"}},
		},
		{
			name:     "api with name only",
			input:    "api:\n  name: alerting-profile",
			expected: TypeDefinition{Type: config.ClassicApiType{Api: "alerting-profile"}},
		},
		{
			name:     "api with name and scope",
			input:    "api:\n  name: key-user-actions-web\n  scope: APPLICATION-1234",
			expected: TypeDefinition{Type: config.ClassicApiType{Api: "key-user-actions-web"}, Scope: "APPLICATION-1234"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			td, err := unmarshalTypeDefinition(t, tt.input)

			require.NoError(t, err)
			assert.Equal(t, tt.expected, td)
		})
	}
}

func TestTypeDefinition_UnmarshalYAML_Settings(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected TypeDefinition
	}{
		{
			name: "schema, version, scope and insertAfter",
			input: `
settings:
  schema: builtin:tags.auto-tagging
  schemaVersion: "1.2.3"
  scope: environment
  insertAfter: some-id`,
			expected: TypeDefinition{
				Type:        config.SettingsType{SchemaId: "builtin:tags.auto-tagging", SchemaVersion: "1.2.3"},
				Scope:       "environment",
				InsertAfter: "some-id",
			},
		},
		{
			name: "allUsers permission is taken over",
			input: `
settings:
  schema: builtin:tags.auto-tagging
  scope: environment
  permissions:
    allUsers: read`,
			expected: TypeDefinition{
				Type:  config.SettingsType{SchemaId: "builtin:tags.auto-tagging", AllUserPermission: new(config.ReadPermission)},
				Scope: "environment",
			},
		},
		{
			// permissions block present without allUsers defaults to "none"
			name: "empty permissions default to none",
			input: `
settings:
  schema: builtin:tags.auto-tagging
  scope: environment
  permissions: {}`,
			expected: TypeDefinition{
				Type:  config.SettingsType{SchemaId: "builtin:tags.auto-tagging", AllUserPermission: new(config.NonePermission)},
				Scope: "environment",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			td, err := unmarshalTypeDefinition(t, tt.input)

			require.NoError(t, err)
			assert.Equal(t, tt.expected, td)
		})
	}
}

func TestTypeDefinition_UnmarshalYAML_Automation(t *testing.T) {
	td, err := unmarshalTypeDefinition(t, "automation:\n  resource: workflow")

	require.NoError(t, err)
	assert.Equal(t, TypeDefinition{Type: config.AutomationType{Resource: config.Workflow}}, td)
}

func TestTypeDefinition_UnmarshalYAML_Document(t *testing.T) {
	input := `
document:
  kind: notebook
  id: my-id
  private: true
  labels: [a, b]
  description: my description`

	td, err := unmarshalTypeDefinition(t, input)

	require.NoError(t, err)
	expected := config.DocumentType{
		Kind:        config.NotebookKind,
		CustomID:    "my-id",
		Private:     true,
		Labels:      []string{"a", "b"},
		Description: new("my description"),
	}
	assert.Equal(t, TypeDefinition{Type: expected}, td)
}

func TestTypeDefinition_UnmarshalYAML_Errors(t *testing.T) {
	tests := []struct {
		name          string
		input         string
		expectedError string
	}{
		{name: "multiple types", input: "api: a\nsettings:\n  schema: b", expectedError: "only one config type is allowed at once"},
		{name: "no type", input: "{}", expectedError: "no type is defined"},
		{name: "unknown type key", input: "unknown: x", expectedError: `unknown config-type "unknown"`},
		{name: "neither string nor map", input: "[a, b]", expectedError: "failed to unmarshal type definition"},
		{name: "invalid api definition", input: "api: [a, b]", expectedError: "failed to unmarshal api-type"},
		{name: "invalid settings definition", input: "settings: x", expectedError: "failed to unmarshal settings-type"},
		{name: "invalid automation definition", input: "automation: x", expectedError: "failed to unmarshal automation-type"},
		{name: "invalid document definition", input: "document: x", expectedError: "failed to unmarshal document-type"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := unmarshalTypeDefinition(t, tt.input)

			assert.ErrorContains(t, err, tt.expectedError)
		})
	}
}

func TestTypeDefinition_Validate(t *testing.T) {
	knownApis := map[string]struct{}{"alerting-profile": {}}
	unknownPermission := config.AllUserPermissionKind("unknown")

	tests := []struct {
		name          string
		definition    TypeDefinition
		expectedError string
	}{
		{name: "known api", definition: TypeDefinition{Type: config.ClassicApiType{Api: "alerting-profile"}}},
		{name: "unknown api", definition: TypeDefinition{Type: config.ClassicApiType{Api: "nope"}}, expectedError: "unknown API: nope"},
		{name: "valid settings", definition: TypeDefinition{Type: config.SettingsType{SchemaId: "s", AllUserPermission: new(config.WritePermission)}, Scope: "environment"}},
		{name: "settings without schema", definition: TypeDefinition{Type: config.SettingsType{}, Scope: "environment"}, expectedError: "missing settings schemaId"},
		{name: "settings without scope", definition: TypeDefinition{Type: config.SettingsType{SchemaId: "s"}}, expectedError: "missing settings scope"},
		{name: "settings with unknown permission", definition: TypeDefinition{Type: config.SettingsType{SchemaId: "s", AllUserPermission: &unknownPermission}, Scope: "environment"}, expectedError: "unknown allUsers value: 'unknown'"},
		{name: "automation workflow", definition: TypeDefinition{Type: config.AutomationType{Resource: config.Workflow}}},
		{name: "automation business calendar", definition: TypeDefinition{Type: config.AutomationType{Resource: config.BusinessCalendar}}},
		{name: "automation scheduling rule", definition: TypeDefinition{Type: config.AutomationType{Resource: config.SchedulingRule}}},
		{name: "automation without resource", definition: TypeDefinition{Type: config.AutomationType{}}, expectedError: "missing automation resource property"},
		{name: "automation with unknown resource", definition: TypeDefinition{Type: config.AutomationType{Resource: "x"}}, expectedError: `unknown automation resource "x"`},
		{name: "synthetic monitor", definition: TypeDefinition{Type: config.SyntheticType{Resource: config.SyntheticMonitor}}},
		{name: "synthetic location", definition: TypeDefinition{Type: config.SyntheticType{Resource: config.SyntheticLocation}}},
		{name: "synthetic without resource", definition: TypeDefinition{Type: config.SyntheticType{}}, expectedError: "missing synthetic resource property"},
		{name: "synthetic with unknown resource", definition: TypeDefinition{Type: config.SyntheticType{Resource: "x"}}, expectedError: `unknown synthetic resource "x"`},
		{name: "known document kind", definition: TypeDefinition{Type: config.DocumentType{Kind: config.DashboardKind}}},
		{name: "document without kind", definition: TypeDefinition{Type: config.DocumentType{}}, expectedError: "missing document kind property"},
		{name: "document with unknown kind", definition: TypeDefinition{Type: config.DocumentType{Kind: "x"}}, expectedError: `unknown document kind "x"`},
		{name: "type without validation", definition: TypeDefinition{Type: config.BucketType{}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.definition.Validate(knownApis)

			if tt.expectedError == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, tt.expectedError)
		})
	}
}

func TestTypeDefinition_GetApiType(t *testing.T) {
	tests := []struct {
		name     string
		typ      config.Type
		expected string
	}{
		{name: "classic api", typ: config.ClassicApiType{Api: "alerting-profile"}, expected: "alerting-profile"},
		{name: "settings", typ: config.SettingsType{SchemaId: "builtin:x"}, expected: "builtin:x"},
		{name: "automation", typ: config.AutomationType{Resource: config.Workflow}, expected: string(config.Workflow)},
		{name: "bucket", typ: config.BucketType{}, expected: string(config.BucketTypeID)},
		{name: "document", typ: config.DocumentType{}, expected: string(config.DocumentTypeID)},
		{name: "segment", typ: config.Segment{}, expected: string(config.SegmentID)},
		{name: "slo-v2", typ: config.ServiceLevelObjective{}, expected: string(config.ServiceLevelObjectiveID)},
		{name: "credential vault", typ: config.CredentialVault{}, expected: string(config.CredentialVaultID)},
		{name: "synthetic monitor", typ: config.SyntheticType{Resource: config.SyntheticMonitor}, expected: string(config.SyntheticMonitor)},
		{name: "synthetic location", typ: config.SyntheticType{Resource: config.SyntheticLocation}, expected: string(config.SyntheticLocation)},
		{name: "unhandled type", typ: nil, expected: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			td := TypeDefinition{Type: tt.typ}

			assert.Equal(t, tt.expected, td.GetApiType())
		})
	}
}

func TestTypeDefinition_MarshalYAML(t *testing.T) {
	tests := []struct {
		name       string
		definition TypeDefinition
		expected   any
	}{
		{
			name:       "classic api without scope",
			definition: TypeDefinition{Type: config.ClassicApiType{Api: "alerting-profile"}},
			expected:   map[string]string{"api": "alerting-profile"},
		},
		{
			name:       "classic api with scope",
			definition: TypeDefinition{Type: config.ClassicApiType{Api: "key-user-actions-web"}, Scope: "APPLICATION-1"},
			expected:   map[string]any{"api": ComplexApiDefinition{Name: "key-user-actions-web", Scope: "APPLICATION-1"}},
		},
		{
			name:       "settings without permission",
			definition: TypeDefinition{Type: config.SettingsType{SchemaId: "s", SchemaVersion: "1"}, Scope: "environment", InsertAfter: "id"},
			expected:   map[string]any{"settings": SettingsDefinition{Schema: "s", SchemaVersion: "1", Scope: "environment", InsertAfter: "id"}},
		},
		{
			name:       "settings with permission",
			definition: TypeDefinition{Type: config.SettingsType{SchemaId: "s", AllUserPermission: new(config.ReadPermission)}, Scope: "environment"},
			expected: map[string]any{"settings": SettingsDefinition{
				Schema:      "s",
				Scope:       "environment",
				Permissions: &PermissionDefinition{AllUsers: new(config.ReadPermission)},
			}},
		},
		{
			name:       "automation",
			definition: TypeDefinition{Type: config.AutomationType{Resource: config.Workflow}},
			expected:   map[string]any{"automation": AutomationDefinition{Resource: config.Workflow}},
		},
		{
			name: "document",
			definition: TypeDefinition{Type: config.DocumentType{
				Kind: config.DashboardKind, Private: true, CustomID: "id", Labels: []string{"a"}, Description: new("d"),
			}},
			expected: map[string]any{"document": DocumentDefinition{
				Kind: config.DashboardKind, Private: true, ID: "id", Labels: []string{"a"}, Description: new("d"),
			}},
		},
		{name: "bucket", definition: TypeDefinition{Type: config.BucketType{}}, expected: BucketType},
		{name: "segment", definition: TypeDefinition{Type: config.Segment{}}, expected: SegmentType},
		{name: "slo-v2", definition: TypeDefinition{Type: config.ServiceLevelObjective{}}, expected: ServiceLevelObjectiveType},
		{name: "synthetic monitor", definition: TypeDefinition{Type: config.SyntheticType{Resource: config.SyntheticMonitor}}, expected: map[string]any{"synthetic-v2": SyntheticDefinition{Resource: config.SyntheticMonitor}}},
		{name: "synthetic location", definition: TypeDefinition{Type: config.SyntheticType{Resource: config.SyntheticLocation}}, expected: map[string]any{"synthetic-v2": SyntheticDefinition{Resource: config.SyntheticLocation}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			actual, err := tt.definition.MarshalYAML()

			require.NoError(t, err)
			assert.Equal(t, tt.expected, actual)
		})
	}
}

func TestTypeDefinition_MarshalYAML_UnsupportedTypes(t *testing.T) {
	// credential vault is not downloadable, so it is intentionally not marshalled
	tests := []struct {
		name string
		typ  config.Type
	}{
		{name: "credential vault", typ: config.CredentialVault{}},
		{name: "nil type", typ: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := TypeDefinition{Type: tt.typ}.MarshalYAML()

			assert.ErrorContains(t, err, "unknown type")
		})
	}
}

func TestTypeDefinition_MarshalUnmarshalRoundTrip(t *testing.T) {
	tests := []struct {
		name       string
		definition TypeDefinition
	}{
		{name: "classic api", definition: TypeDefinition{Type: config.ClassicApiType{Api: "alerting-profile"}}},
		{name: "classic api with scope", definition: TypeDefinition{Type: config.ClassicApiType{Api: "key-user-actions-web"}, Scope: "APPLICATION-1"}},
		{name: "settings", definition: TypeDefinition{Type: config.SettingsType{SchemaId: "s", SchemaVersion: "1", AllUserPermission: new(config.WritePermission)}, Scope: "environment", InsertAfter: "id"}},
		{name: "automation", definition: TypeDefinition{Type: config.AutomationType{Resource: config.SchedulingRule}}},
		{name: "document", definition: TypeDefinition{Type: config.DocumentType{Kind: config.LaunchpadKind, CustomID: "id", Labels: []string{"a"}, Description: new("d")}}},
		{name: "bucket", definition: TypeDefinition{Type: config.BucketType{}}},
		{name: "segment", definition: TypeDefinition{Type: config.Segment{}}},
		{name: "slo-v2", definition: TypeDefinition{Type: config.ServiceLevelObjective{}}},
		{name: "synthetic monitor", definition: TypeDefinition{Type: config.SyntheticType{Resource: config.SyntheticMonitor}}},
		{name: "synthetic location", definition: TypeDefinition{Type: config.SyntheticType{Resource: config.SyntheticLocation}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(featureflags.SyntheticV2.EnvName(), "true")
			out, err := yaml.Marshal(tt.definition)
			require.NoError(t, err)

			actual, err := unmarshalTypeDefinition(t, string(out))

			require.NoError(t, err)
			assert.Equal(t, tt.definition, actual)
		})
	}
}

func TestGetAllUserPermission(t *testing.T) {
	t.Run("nil permissions return nil", func(t *testing.T) {
		assert.Nil(t, getAllUserPermission(nil))
	})

	t.Run("missing allUsers defaults to none", func(t *testing.T) {
		assert.Equal(t, new(config.NonePermission), getAllUserPermission(&PermissionDefinition{}))
	})

	t.Run("allUsers is returned as is", func(t *testing.T) {
		assert.Equal(t, new(config.ReadPermission), getAllUserPermission(&PermissionDefinition{AllUsers: new(config.ReadPermission)}))
	})
}

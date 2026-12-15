//go:build unit

// @license
// Copyright 2022 Dynatrace LLC
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package deploy

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"

	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/api"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config/coordinate"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config/template"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/manifest"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/project"
)

func Test_DoDeploy_InvalidManifest(t *testing.T) {
	t.Setenv("ENV_TOKEN", "mock env token")
	t.Setenv("ENV_URL", "https://example.com")

	manifestYaml := `manifestVersion: "1.0"`

	configYaml := `configs:
- id: profile
  config:
    name: alerting-profile
    template: profile.json
    skip: false
  type:
    api: alerting-profile
`
	testFs := afero.NewMemMapFs()
	// Create v1 configuration
	configPath, _ := filepath.Abs("project/alerting-profile/profile.yaml")
	_ = afero.WriteFile(testFs, configPath, []byte(configYaml), 0644)
	templatePath, _ := filepath.Abs("project/alerting-profile/profile.json")
	_ = afero.WriteFile(testFs, templatePath, []byte("{}"), 0644)
	manifestPath, _ := filepath.Abs("manifest.yaml")
	_ = afero.WriteFile(testFs, manifestPath, []byte(manifestYaml), 0644)

	err := deployConfigs(t.Context(), testFs, manifestPath, []string{}, []string{}, []string{}, true, true)
	assert.Error(t, err)
}

func Test_DoDeploy(t *testing.T) {
	t.Setenv("ENV_TOKEN", "mock env token")

	manifestYaml := `manifestVersion: "1.0"
projects:
- name: project
environmentGroups:
- name: default
  environments:
  - name: project
    url:
      value: https://abcde.dev.dynatracelabs.com
    auth:
      token:
        type: environment
        name: ENV_TOKEN
`
	configYaml := `configs:
- id: profile
  config:
    name: alerting-profile
    template: profile.json
    skip: false
  type:
    api: alerting-profile
`
	testFs := afero.NewMemMapFs()
	// Create v1 configuration
	configPath, _ := filepath.Abs("project/alerting-profile/profile.yaml")
	_ = afero.WriteFile(testFs, configPath, []byte(configYaml), 0644)
	templatePath, _ := filepath.Abs("project/alerting-profile/profile.json")
	_ = afero.WriteFile(testFs, templatePath, []byte("{}"), 0644)

	manifestPath, _ := filepath.Abs("manifest.yaml")
	_ = afero.WriteFile(testFs, manifestPath, []byte(manifestYaml), 0644)

	t.Run("Wrong environment group", func(t *testing.T) {
		err := deployConfigs(t.Context(), testFs, manifestPath, []string{"NOT_EXISTING_GROUP"}, []string{}, []string{}, true, true)
		assert.Error(t, err)
	})
	t.Run("Wrong environment name", func(t *testing.T) {
		err := deployConfigs(t.Context(), testFs, manifestPath, []string{"default"}, []string{"NOT_EXISTING_ENV"}, []string{}, true, true)
		assert.Error(t, err)
	})

	t.Run("Wrong project name", func(t *testing.T) {
		err := deployConfigs(t.Context(), testFs, manifestPath, []string{"default"}, []string{"project"}, []string{"NON_EXISTING_PROJECT"}, true, true)
		assert.Error(t, err)
	})

	t.Run("no parameters", func(t *testing.T) {
		err := deployConfigs(t.Context(), testFs, manifestPath, []string{}, []string{}, []string{}, true, true)
		assert.NoError(t, err)
	})

	t.Run("correct parameters", func(t *testing.T) {
		err := deployConfigs(t.Context(), testFs, manifestPath, []string{"default"}, []string{"project"}, []string{"project"}, true, true)
		assert.NoError(t, err)
	})

}

func Test_checkEnvironments(t *testing.T) {

	env1Id := "env1"
	env1Definition :=
		manifest.EnvironmentDefinition{
			Name: env1Id,
			Auth: manifest.Auth{OAuth: &manifest.OAuth{ClientID: manifest.AuthSecret{Name: "id", Value: "value"}, ClientSecret: manifest.AuthSecret{Name: "id", Value: "value"}}},
		}

	env1DefinitionWithoutPlatform :=
		manifest.EnvironmentDefinition{
			Name: env1Id,
		}
	project1Id := "project1"

	t.Run("defined environment in project succeeds", func(t *testing.T) {
		err := validateProjectsWithEnvironments(
			t.Context(),
			[]project.Project{
				{
					Id: project1Id,
					Configs: project.ConfigsPerTypePerEnvironments{
						env1Id: project.ConfigsPerType{},
					},
				},
			},
			manifest.EnvironmentDefinitionsByName{
				env1Id: env1Definition,
			})
		assert.NoError(t, err)
	})

	t.Run("undefined environment in project fails", func(t *testing.T) {
		err := validateProjectsWithEnvironments(
			t.Context(),
			[]project.Project{
				{
					Id: project1Id,
					Configs: project.ConfigsPerTypePerEnvironments{
						"unknown_env": project.ConfigsPerType{},
					},
				},
			},
			manifest.EnvironmentDefinitionsByName{
				env1Id: env1Definition,
			})
		assert.ErrorContains(t, err, "undefined environment")
	})

	t.Run("platform config with platform environment succeeds", func(t *testing.T) {
		err := validateProjectsWithEnvironments(
			t.Context(),
			[]project.Project{
				{
					Id: project1Id,
					Configs: project.ConfigsPerTypePerEnvironments{
						env1Id: project.ConfigsPerType{
							string(config.ServiceLevelObjectiveID): []config.Config{createSLOConfigForTest("slo-1", project1Id)},
						},
					},
				},
			},
			manifest.EnvironmentDefinitionsByName{
				env1Id: env1Definition,
			})
		assert.NoError(t, err)
	})

	t.Run("platform config without platform environment fails", func(t *testing.T) {
		err := validateProjectsWithEnvironments(
			t.Context(),
			[]project.Project{
				{
					Id: project1Id,
					Configs: project.ConfigsPerTypePerEnvironments{
						env1Id: project.ConfigsPerType{
							string(config.ServiceLevelObjectiveID): []config.Config{createSLOConfigForTest("slo-1", project1Id)},
						},
					},
				},
			},
			manifest.EnvironmentDefinitionsByName{
				env1Id: env1DefinitionWithoutPlatform,
			})
		assert.ErrorContains(t, err, "environment \"env1\" is not configured to access platform")
	})
}

func Test_checkEnvironments_ClassicAlternativeHint(t *testing.T) {
	envID := "env1"
	projectID := "project1"
	envWithoutPlatform := manifest.EnvironmentDefinitionsByName{envID: {Name: envID}}

	tests := []struct {
		name            string
		configType      config.Type
		coordinateType  string
		wantDescription string
		classicType     string
	}{
		{
			name:            "synthetic monitor v2",
			configType:      config.SyntheticType{Resource: config.SyntheticMonitor},
			coordinateType:  string(config.SyntheticMonitor),
			wantDescription: `"synthetic-v2" with resource "synthetic-v2-monitor"`,
			classicType:     api.SyntheticMonitor,
		},
		{
			name:            "synthetic location v2",
			configType:      config.SyntheticType{Resource: config.SyntheticLocation},
			coordinateType:  string(config.SyntheticLocation),
			wantDescription: `"synthetic-v2" with resource "synthetic-v2-location"`,
			classicType:     api.SyntheticLocation,
		},
		{
			name:            "credential vault v2",
			configType:      config.CredentialVault{},
			coordinateType:  string(config.CredentialVaultID),
			wantDescription: `"credential-vault-v2"`,
			classicType:     api.CredentialVault,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name+" without platform credentials points to the classic type", func(t *testing.T) {
			// two configs of the same type must only produce a single hint
			configs := []config.Config{
				createConfigWithCoordinateTypeForTest("cfg-1", projectID, tt.coordinateType, tt.configType),
				createConfigWithCoordinateTypeForTest("cfg-2", projectID, tt.coordinateType, tt.configType),
			}
			projects := []project.Project{{
				Id:      projectID,
				Configs: project.ConfigsPerTypePerEnvironments{envID: project.ConfigsPerType{tt.coordinateType: configs}},
			}}

			err := validateProjectsWithEnvironments(t.Context(), projects, envWithoutPlatform)

			assert.ErrorContains(t, err, `environment "env1" is not configured to access platform`)
			assert.ErrorContains(t, err, fmt.Sprintf(`Type %s isn't supported on Dynatrace Managed, use "api: %s" instead`, tt.wantDescription, tt.classicType))
			assert.Equal(t, 1, strings.Count(err.Error(), "Dynatrace Managed"))
		})
	}
}

func Test_collectClassicAlternativeErrors_IgnoresTypesWithoutClassicAlternative(t *testing.T) {
	configs := []config.Config{
		createConfigForTest("slo", "p", config.ServiceLevelObjective{}),
		createConfigForTest("dashboard", "p", config.DocumentType{Kind: config.DashboardKind, Labels: []string{"a"}}),
	}

	assert.Empty(t, collectClassicAlternativeErrors("env1", configs))
}

func Test_collectClassicAlternativeErrors_OneHintPerSyntheticResource(t *testing.T) {
	configs := []config.Config{
		createConfigWithCoordinateTypeForTest("monitor", "p", string(config.SyntheticMonitor), config.SyntheticType{Resource: config.SyntheticMonitor}),
		createConfigWithCoordinateTypeForTest("location", "p", string(config.SyntheticLocation), config.SyntheticType{Resource: config.SyntheticLocation}),
	}

	assert.Len(t, collectClassicAlternativeErrors("env1", configs), 2)
}

func createConfigForTest(configId, project string, configType config.Type) config.Config {
	return createConfigWithCoordinateTypeForTest(configId, project, string(configType.ID()), configType)
}

func createConfigWithCoordinateTypeForTest(configId, project, coordinateType string, configType config.Type) config.Config {
	return config.Config{
		Template: template.NewInMemoryTemplate("a.json", ""),
		Coordinate: coordinate.Coordinate{
			Project:  project,
			Type:     coordinateType,
			ConfigId: configId,
		},
		Type: configType,
	}
}

func createSLOConfigForTest(configId, project string) config.Config {
	return config.Config{
		Template: template.NewInMemoryTemplate("a.json", ""),
		Coordinate: coordinate.Coordinate{
			Project:  project,
			Type:     string(config.ServiceLevelObjectiveID),
			ConfigId: configId,
		},
		Type: config.ServiceLevelObjective{},
	}
}
func Test_ValidateAuthenticationWithProjectConfigs(t *testing.T) {
	envId := "environmentId"
	token := manifest.AuthSecret{Name: "token", Value: "value"}
	oAuth := manifest.OAuth{
		ClientID:     manifest.AuthSecret{Name: "id", Value: "value"},
		ClientSecret: manifest.AuthSecret{Name: "id", Value: "value"}}
	documentConf := config.Config{
		Type: config.DocumentType{},
		Skip: false,
	}
	classicConf := config.Config{
		Type: config.ClassicApiType{},
		Skip: false,
	}
	settingsConf := config.Config{
		Type: config.SettingsType{},
		Skip: false,
	}
	settingsConfWithPermission := config.Config{
		Type: config.SettingsType{AllUserPermission: new(config.ReadPermission)},
		Skip: false,
	}
	classicConfSkip := classicConf
	classicConfSkip.Skip = true
	documentConfSkip := documentConf
	documentConfSkip.Skip = true

	success_tests := []struct {
		name                 string
		environments         manifest.EnvironmentDefinitionsByName
		configs              project.ConfigsPerType
		expectedErrorMessage string
	}{
		{
			"oAuth manifest with document api",
			manifest.EnvironmentDefinitionsByName{
				envId: manifest.EnvironmentDefinition{
					Name: envId,
					Auth: manifest.Auth{
						OAuth: &oAuth},
				}},
			project.ConfigsPerType{
				string(config.DocumentTypeID): []config.Config{documentConf}},
			"",
		},
		{
			"token manifest with classic api",
			manifest.EnvironmentDefinitionsByName{
				envId: manifest.EnvironmentDefinition{
					Name: envId,
					Auth: manifest.Auth{AccessToken: &token},
				}},
			project.ConfigsPerType{
				string(config.ClassicApiTypeID): []config.Config{classicConf}},
			"",
		},
		{
			"token and oAuth manifest with classic and document api",
			manifest.EnvironmentDefinitionsByName{
				envId: manifest.EnvironmentDefinition{
					Name: envId,
					Auth: manifest.Auth{
						AccessToken: &token,
						OAuth:       &oAuth,
					},
				}},
			project.ConfigsPerType{
				string(config.DocumentTypeID):   []config.Config{documentConf},
				string(config.ClassicApiTypeID): []config.Config{classicConf, classicConfSkip},
			},
			"",
		},
		{
			"token manifest with document api expect validation error",
			manifest.EnvironmentDefinitionsByName{
				envId: manifest.EnvironmentDefinition{
					Name: envId,
					Auth: manifest.Auth{AccessToken: &token},
				}},
			project.ConfigsPerType{
				string(config.DocumentTypeID): []config.Config{documentConf}},
			"requires platform credentials for environment",
		},
		{
			"oAuth manifest with document and classic api expect validation error",
			manifest.EnvironmentDefinitionsByName{
				envId: manifest.EnvironmentDefinition{
					Name: envId,
					Auth: manifest.Auth{
						OAuth: &oAuth},
				}},
			project.ConfigsPerType{
				string(config.DocumentTypeID):   []config.Config{documentConf},
				string(config.ClassicApiTypeID): []config.Config{classicConf},
			},
			"requires an access token for environment",
		},
		{
			"oAuth manifest with document and classic api classic api with skip true, expect no error",
			manifest.EnvironmentDefinitionsByName{
				envId: manifest.EnvironmentDefinition{
					Name: envId,
					Auth: manifest.Auth{
						OAuth: &oAuth},
				}},
			project.ConfigsPerType{
				"dashboard": []config.Config{classicConfSkip, documentConf}},
			"",
		},
		{
			"token manifest with document and classic api document api with skip true, expect no error",
			manifest.EnvironmentDefinitionsByName{
				envId: manifest.EnvironmentDefinition{
					Name: envId,
					Auth: manifest.Auth{AccessToken: &token},
				}},
			project.ConfigsPerType{
				string(config.DocumentTypeID):   []config.Config{documentConfSkip},
				string(config.ClassicApiTypeID): []config.Config{classicConf},
			},
			"",
		},
		{
			"OAuth manifest with settings api",
			manifest.EnvironmentDefinitionsByName{
				envId: manifest.EnvironmentDefinition{
					Name: envId,
					Auth: manifest.Auth{
						OAuth: &oAuth},
				}},
			project.ConfigsPerType{
				string(config.SettingsTypeID): []config.Config{settingsConf},
			},
			"",
		},
		{
			"OAuth manifest with settings api and permissions",
			manifest.EnvironmentDefinitionsByName{
				envId: manifest.EnvironmentDefinition{
					Name: envId,
					Auth: manifest.Auth{
						OAuth: &oAuth},
				}},
			project.ConfigsPerType{
				string(config.SettingsTypeID): []config.Config{settingsConfWithPermission},
			},
			"",
		},
		{
			"token manifest with settings api and permissions",
			manifest.EnvironmentDefinitionsByName{
				envId: manifest.EnvironmentDefinition{
					Name: envId,
					Auth: manifest.Auth{AccessToken: &token},
				}},
			project.ConfigsPerType{
				string(config.SettingsTypeID): []config.Config{settingsConfWithPermission},
			},
			"using permission property on settings API requires platform credentials",
		},
	}

	for _, tc := range success_tests {
		t.Run(tc.name, func(t *testing.T) {
			err := validateAuthenticationWithProjectConfigs(
				[]project.Project{
					{
						Id: "some id",
						Configs: project.ConfigsPerTypePerEnvironments{
							envId: tc.configs,
						},
					},
				},
				tc.environments)
			if tc.expectedErrorMessage != "" {
				assert.ErrorContains(t, err, tc.expectedErrorMessage)
				return
			}
			assert.NoError(t, err)
		})
	}
}

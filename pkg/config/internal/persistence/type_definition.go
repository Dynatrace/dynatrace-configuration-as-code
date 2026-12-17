/*
 * @license
 * Copyright 2023 Dynatrace LLC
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
	"errors"
	"fmt"
	"slices"

	"github.com/mitchellh/mapstructure"
	"golang.org/x/exp/maps"

	"github.com/dynatrace/dynatrace-configuration-as-code/v2/internal/featureflags"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config"
)

const (
	BucketType                = "bucket"
	SegmentType               = "segment"
	ServiceLevelObjectiveType = "slo-v2"
	CredentialVaultType       = "credential-vault-v2" //nolint:gosec
)

type TypeDefinition struct {
	Type        config.Type
	Scope       ConfigParameter
	InsertAfter ConfigParameter
}

type ComplexApiDefinition struct {
	Name  string          `yaml:"name" json:"name" mapstructure:"name"`
	Scope ConfigParameter `yaml:"scope,omitempty" json:"scope"  mapstructure:"scope"`
}

type SettingsDefinition struct {
	Schema        string                `yaml:"schema,omitempty" json:"schema,omitempty"`
	SchemaVersion string                `yaml:"schemaVersion,omitempty" json:"schemaVersion,omitempty"`
	Scope         ConfigParameter       `yaml:"scope,omitempty" json:"scope,omitempty" `
	InsertAfter   ConfigParameter       `yaml:"insertAfter,omitempty" json:"insertAfter,omitempty"`
	Permissions   *PermissionDefinition `yaml:"permissions,omitempty" json:"permissions,omitempty"`
}

type PermissionDefinition struct {
	AllUsers *string `yaml:"allUsers,omitempty" json:"allUsers" mapstructure:"allUsers"`
}

type AutomationDefinition struct {
	Resource config.AutomationResource `yaml:"resource" json:"resource" mapstructure:"resource"`
}

type SyntheticDefinition struct {
	Resource config.SyntheticResource `yaml:"resource" json:"resource" mapstructure:"resource"`
}

type DocumentDefinition struct {
	Kind        config.DocumentKind `yaml:"kind" json:"kind" mapstructure:"kind"`
	ID          string              `yaml:"id,omitempty" json:"id,omitempty"  mapstructure:"id"`
	Private     bool                `yaml:"private,omitempty" json:"private,omitempty"  mapstructure:"private"`
	Labels      []string            `yaml:"labels,omitempty" json:"labels,omitempty" mapstructure:"labels"`
	Description *string             `yaml:"description,omitempty" json:"description,omitempty" mapstructure:"description"`
}

// UnmarshalYAML Custom unmarshaler that knows how to handle TypeDefinition.
// 'type' section can come as string or as struct as it is defind in `TypeDefinition`
// function parameter more than once if necessary.
func (c *TypeDefinition) UnmarshalYAML(unmarshal func(any) error) error {

	// The TypeDefinition allows for the shorthand syntax of `api: my-api`.
	// To catch that, let's try to unmarshal directly into a string. If it works, we know the shorthand is used.
	var str string
	if err := unmarshal(&str); err == nil {
		switch str {
		case BucketType:
			c.Type = config.BucketType{}
		case SegmentType:
			c.Type = config.Segment{}
		case ServiceLevelObjectiveType:
			c.Type = config.ServiceLevelObjective{}
		case CredentialVaultType:
			if !featureflags.CredentialVaultV2.Enabled() {
				return fmt.Errorf("unknown config-type %q", str)
			}
			c.Type = config.CredentialVault{}
		default:
			c.Type = config.ClassicApiType{Api: str}
		}
		return nil
	}

	// If the shorthand is not used, we need to unmarshal into the more complex map and unmarshal it later into the specific types.
	var data map[string]any
	if err := unmarshal(&data); err != nil {
		return fmt.Errorf("failed to unmarshal type definition: %w", err)
	}

	// Exactly one type must be set, and only from an allowed pool of keys.
	types := maps.Keys(data)
	if len(types) >= 2 {
		return errors.New("only one config type is allowed at once")
	}
	if len(types) == 0 {
		return errors.New("no type is defined")
	}

	ttype := types[0]

	// Now we know the one type and can call the unmarshalers.
	// The unmarshalers write to the type directly to update it, which is a design choice, not a requirement.
	unmarshalers := map[string]func(data any) error{
		"api":        c.parseApiType,
		"settings":   c.parseSettingsType,
		"automation": c.parseAutomation,
		"document":   c.parseDocumentType,
	}
	if featureflags.SyntheticV2.Enabled() {
		unmarshalers[string(config.SyntheticTypeID)] = c.parseSyntheticType
	}

	if unm, f := unmarshalers[ttype]; !f {
		return fmt.Errorf("unknown config-type %q", ttype)
	} else {
		return unm(data[ttype])
	}
}

func (c *TypeDefinition) parseApiType(a any) error {
	// shorthand
	if str, ok := a.(string); ok {
		c.Type = config.ClassicApiType{Api: str}
		return nil
	}

	// full definition
	var r ComplexApiDefinition
	err := mapstructure.Decode(a, &r)
	if err != nil {
		return fmt.Errorf("failed to unmarshal api-type: %w", err)
	}

	c.Type = config.ClassicApiType{Api: r.Name}
	c.Scope = r.Scope
	return nil
}

func (c *TypeDefinition) parseSettingsType(a any) error {
	var r SettingsDefinition
	err := mapstructure.Decode(a, &r)
	if err != nil {
		return fmt.Errorf("failed to unmarshal settings-type: %w", err)
	}

	allUserPermission := getAllUserPermission(r.Permissions)

	c.Type = config.SettingsType{
		SchemaId:          r.Schema,
		SchemaVersion:     r.SchemaVersion,
		AllUserPermission: allUserPermission,
	}
	c.Scope = r.Scope
	c.InsertAfter = r.InsertAfter
	return nil
}

func (c *TypeDefinition) parseAutomation(a any) error {
	var r AutomationDefinition
	err := mapstructure.Decode(a, &r)
	if err != nil {
		return fmt.Errorf("failed to unmarshal automation-type: %w", err)
	}

	c.Type = config.AutomationType{Resource: r.Resource}

	return nil
}

func (c *TypeDefinition) parseSyntheticType(a any) error {
	var r SyntheticDefinition
	if err := mapstructure.Decode(a, &r); err != nil {
		return fmt.Errorf("failed to unmarshal synthetic-type: %w", err)
	}

	c.Type = config.SyntheticType{Resource: r.Resource}
	return nil
}

func (c *TypeDefinition) parseDocumentType(a any) error {
	var r DocumentDefinition
	err := mapstructure.Decode(a, &r)
	if err != nil {
		return fmt.Errorf("failed to unmarshal document-type: %w", err)
	}

	c.Type = config.DocumentType{
		Kind:        r.Kind,
		Private:     r.Private,
		CustomID:    r.ID,
		Labels:      r.Labels,
		Description: r.Description,
	}

	return nil
}

// Validate verifies whether the given type definition is valid (correct APIs, fields set, etc)
func (c *TypeDefinition) Validate(apis map[string]struct{}) error {
	switch t := c.Type.(type) {
	case config.ClassicApiType:
		if _, f := apis[t.Api]; !f {
			return fmt.Errorf("unknown API: %s", t.Api)
		}

	case config.SettingsType:
		if t.SchemaId == "" {
			return errors.New("missing settings schemaId")
		}

		if c.Scope == nil {
			return errors.New("missing settings scope")
		}

		if t.AllUserPermission != nil && !slices.Contains(config.KnownAllUserPermissionKind, *t.AllUserPermission) {
			return fmt.Errorf("unknown allUsers value: '%s', allowed: %v", *t.AllUserPermission, config.KnownAllUserPermissionKind)
		}

	case config.AutomationType:
		switch t.Resource {
		case "":
			return errors.New("missing automation resource property")

		case config.Workflow, config.BusinessCalendar, config.SchedulingRule:
			return nil

		default:
			return fmt.Errorf("unknown automation resource %q", t.Resource)
		}

	case config.SyntheticType:
		return validateSyntheticResource(t.Resource)

	case config.DocumentType:

		if t.Kind == "" {
			return errors.New("missing document kind property")
		}

		if slices.Contains(config.KnownDocumentKinds, t.Kind) {
			return nil
		}

		return fmt.Errorf("unknown document kind %q", t.Kind)
	}

	return nil
}

func validateSyntheticResource(r config.SyntheticResource) error {
	switch r {
	case "":
		return errors.New("missing synthetic resource property")
	case config.SyntheticMonitor, config.SyntheticLocation:
		return nil
	default:
		return fmt.Errorf("unknown synthetic resource %q", r)
	}
}

func (c *TypeDefinition) GetApiType() string {
	switch t := c.Type.(type) {
	case config.ClassicApiType:
		return t.Api
	case config.SettingsType:
		return t.SchemaId
	case config.AutomationType:
		return string(t.Resource)
	case config.BucketType:
		return string(t.ID())
	case config.DocumentType:
		return string(t.ID())
	case config.Segment:
		return string(t.ID())
	case config.ServiceLevelObjective:
		return string(t.ID())
	case config.CredentialVault:
		return string(t.ID())
	case config.SyntheticType:
		return string(t.Resource)
	}

	return ""
}

func (c TypeDefinition) MarshalYAML() (any, error) {
	switch t := c.Type.(type) {

	case config.ClassicApiType:
		// if the scope is empty we can return the simple object.
		if c.Scope == nil {
			return map[string]string{
				"api": t.Api,
			}, nil
		}

		return map[string]any{
			"api": ComplexApiDefinition{
				Name:  t.Api,
				Scope: c.Scope,
			},
		}, nil

	case config.SettingsType:
		setDefinition := SettingsDefinition{
			Schema:        t.SchemaId,
			SchemaVersion: t.SchemaVersion,
			Scope:         c.Scope,
			InsertAfter:   c.InsertAfter,
		}
		if t.AllUserPermission != nil {
			setDefinition.Permissions = &PermissionDefinition{
				AllUsers: t.AllUserPermission,
			}
		}

		return map[string]any{"settings": setDefinition}, nil

	case config.AutomationType:
		return map[string]any{
			"automation": AutomationDefinition{
				Resource: t.Resource,
			},
		}, nil

	case config.BucketType:
		return BucketType, nil

	case config.DocumentType:
		return map[string]any{
			"document": DocumentDefinition{
				Kind:        t.Kind,
				Private:     t.Private,
				ID:          t.CustomID,
				Labels:      t.Labels,
				Description: t.Description,
			},
		}, nil

	case config.Segment:
		return SegmentType, nil

	case config.ServiceLevelObjective:
		return ServiceLevelObjectiveType, nil

	case config.SyntheticType:
		return map[string]any{
			string(config.SyntheticTypeID): SyntheticDefinition{
				Resource: t.Resource,
			},
		}, nil
	}
	// credential vault is excluded here because download isn't supported

	return nil, fmt.Errorf("unknown type: %T", c.Type)
}

// getAllUserPermission returns the allUsers permission and falls back to "none" if permission are set but allUsers is missing
func getAllUserPermission(p *PermissionDefinition) *config.AllUserPermissionKind {
	if p == nil {
		return nil
	}

	if p.AllUsers == nil {
		return new(config.NonePermission)
	}

	return p.AllUsers
}

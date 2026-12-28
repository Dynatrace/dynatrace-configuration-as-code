/*
 * @license
 * Copyright 2024 Dynatrace LLC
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

package config

import "fmt"

const (
	SettingsTypeID          TypeID = "settings"
	ClassicApiTypeID        TypeID = "classic"
	EntityTypeID            TypeID = "entity"
	AutomationTypeID        TypeID = "automation"
	BucketTypeID            TypeID = "bucket"
	DocumentTypeID          TypeID = "document"
	SegmentID               TypeID = "segment"
	ServiceLevelObjectiveID TypeID = "slo-v2"
	CredentialVaultID       TypeID = "credential-vault-v2" //nolint:gosec
	SyntheticTypeID         TypeID = "synthetic-v2"
)

// ConfigsIdentifiedByName contains the coordinate types of configs that are identified by their name.
var ConfigsIdentifiedByName = map[string]bool{
	// The credential vault API doesn't support externalIDs.
	// Therefore, we go with the name, which is actually not unique but aligned with V1
	string(CredentialVaultID): true,
	// Synthetic locations don't support externalIDs.
	string(SyntheticLocation): true,
}

var _ Type = SettingsType{}

type AllUserPermissionKind = string

const (
	ReadPermission  AllUserPermissionKind = "read"
	WritePermission AllUserPermissionKind = "write"
	NonePermission  AllUserPermissionKind = "none"
)

var KnownAllUserPermissionKind = []AllUserPermissionKind{ReadPermission, WritePermission, NonePermission}

type SettingsType struct {
	SchemaId, SchemaVersion string
	AllUserPermission       *AllUserPermissionKind
}

func (SettingsType) ID() TypeID {
	return SettingsTypeID
}

var _ Type = ClassicApiType{}

type ClassicApiType struct {
	Api string
}

func (ClassicApiType) ID() TypeID {
	return ClassicApiTypeID
}

var _ Type = EntityType{}

type EntityType struct {
	EntitiesType string
}

func (EntityType) ID() TypeID {
	return EntityTypeID
}

var _ Type = AutomationType{}

// AutomationType represents any Dynatrace Platform automation-resource
type AutomationType struct {
	// Resource identifies which Automation resource is used in this config.
	// Currently, this can be Workflow, BusinessCalendar, or SchedulingRule.
	Resource AutomationResource
}

// AutomationResource defines which resource is an AutomationType
type AutomationResource string

const (
	Workflow         AutomationResource = "workflow"
	BusinessCalendar AutomationResource = "business-calendar"
	SchedulingRule   AutomationResource = "scheduling-rule"
)

func (AutomationType) ID() TypeID {
	return AutomationTypeID
}

var _ Type = BucketType{}

type BucketType struct{}

func (BucketType) ID() TypeID {
	return BucketTypeID
}

var _ Type = DocumentType{}

// DocumentType represents a Dynatrace platform document.
type DocumentType struct {
	// Kind indicates the type of document.
	Kind DocumentKind

	// Private indicates if a document is private, otherwise by default it is visible to other users.
	Private bool

	// CustomID is an optional custom identifier for the document. If not provided, Dynatrace will generate one.
	CustomID string

	// Labels allow the user to organize and search their documents.
	// Labels are optional, a document may have zero or more. The maximum number of labels per document is 25 and the maximum length of each label is 80 characters.
	Labels []string

	// Description is an optional human-readable description of the document.
	Description *string
}

// DocumentKind defines the type of document. KnownDocumentKinds lists the kinds Monaco supports.
type DocumentKind string

const (
	DashboardKind     DocumentKind = "dashboard"
	NotebookKind      DocumentKind = "notebook"
	LaunchpadKind     DocumentKind = "launchpad"
	MarkdownKind      DocumentKind = "markdown"
	PageKind          DocumentKind = "page"
	InvestigationKind DocumentKind = "investigation"

	OnionLogsDashboardKind DocumentKind = "onion-logs-dashboard"
	AIAgentDefinitionKind  DocumentKind = "ai-agent-definition"
	AIAgentResourceKind    DocumentKind = "ai-agent-resource"
)

var KnownDocumentKinds = []DocumentKind{
	DashboardKind,
	NotebookKind,
	LaunchpadKind,
	MarkdownKind,
	PageKind,
	InvestigationKind,
	OnionLogsDashboardKind,
	AIAgentDefinitionKind,
	AIAgentResourceKind,
}

// DocumentContentFormat defines the format of a document's content.
type DocumentContentFormat string

const (
	// DocumentContentFormatJSON is JSON content. It is validated and pretty-printed.
	DocumentContentFormatJSON DocumentContentFormat = "json"
	// DocumentContentFormatMarkdown is Markdown content. It is kept as-is.
	DocumentContentFormatMarkdown DocumentContentFormat = "markdown"
)

const (
	JSONFileExtension     = ".json"
	MarkdownFileExtension = ".md"
)

// ContentFormat returns the content format of the document kind, or an error if the kind is unknown.
func (k DocumentKind) ContentFormat() (DocumentContentFormat, error) {
	switch k {
	case MarkdownKind, AIAgentDefinitionKind, AIAgentResourceKind:
		return DocumentContentFormatMarkdown, nil
	case DashboardKind, NotebookKind, LaunchpadKind, PageKind, InvestigationKind, OnionLogsDashboardKind:
		return DocumentContentFormatJSON, nil
	default:
		return "", fmt.Errorf("unknown document kind %q", k)
	}
}

// FileExtension returns the file extension, including the leading dot, used for templates of the content format.
func (f DocumentContentFormat) FileExtension() string {
	if f == DocumentContentFormatMarkdown {
		return MarkdownFileExtension
	}
	return JSONFileExtension
}

// TemplateFormat returns the format of a config's template. Only some document kinds are not JSON.
func TemplateFormat(t Type) (DocumentContentFormat, error) {
	if documentType, ok := t.(DocumentType); ok {
		return documentType.Kind.ContentFormat()
	}
	return DocumentContentFormatJSON, nil
}

func (DocumentType) ID() TypeID {
	return DocumentTypeID
}

var _ Type = Segment{}

type Segment struct{}

func (Segment) ID() TypeID {
	return SegmentID
}

type ServiceLevelObjective struct{}

func (ServiceLevelObjective) ID() TypeID {
	return ServiceLevelObjectiveID
}

type CredentialVault struct{}

func (CredentialVault) ID() TypeID {
	return CredentialVaultID
}

var _ Type = SyntheticType{}

// SyntheticType represents any Dynatrace Platform synthetic resource.
type SyntheticType struct {
	Resource SyntheticResource
}

// SyntheticResource defines which resource a SyntheticType is.
type SyntheticResource string

const (
	SyntheticMonitor  SyntheticResource = "synthetic-v2-monitor"
	SyntheticLocation SyntheticResource = "synthetic-v2-location"
)

func (SyntheticType) ID() TypeID {
	return SyntheticTypeID
}

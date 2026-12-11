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

package client

import (
	"context"
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/api"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/automation"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/credentialvault"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/documents"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/synthetic"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/client/dtclient"
)

var DummyClientSet = ClientSet{
	ConfigClient:                &dtclient.DummyConfigClient{},
	SettingsClient:              &dtclient.DummySettingsClient{},
	AutClient:                   &DummyAutomationClient{},
	BucketClient:                &DummyBucketClient{},
	DocumentClient:              &DummyDocumentClient{},
	SegmentClient:               &DummySegmentClient{},
	ServiceLevelObjectiveClient: &DummyServiceLevelObjectClient{},
	CredentialVaultClient:       &DummyCredentialVaultClient{},
	SyntheticMonitorClient:      &DummySyntheticMonitorClient{},
	SyntheticLocationClient:     &DummySyntheticLocationClient{},
}

var _ AutomationClient = (*DummyAutomationClient)(nil)

type DummyAutomationClient struct {
}

// Create implements AutomationClient.
func (d *DummyAutomationClient) Create(ctx context.Context, resourceType automation.ResourceType, data []byte) (result api.Response, err error) {
	panic("unimplemented")
}

// Delete implements AutomationClient.
func (d *DummyAutomationClient) Delete(ctx context.Context, resourceType automation.ResourceType, id string) (api.Response, error) {
	panic("unimplemented")
}

// Get implements AutomationClient.
func (d *DummyAutomationClient) Get(ctx context.Context, resourceType automation.ResourceType, id string) (api.Response, error) {
	panic("unimplemented")
}

// List implements AutomationClient.
func (d *DummyAutomationClient) List(ctx context.Context, resourceType automation.ResourceType) (api.PagedListResponse, error) {
	panic("unimplemented")
}

// Update implements AutomationClient.
func (d *DummyAutomationClient) Update(ctx context.Context, resourceType automation.ResourceType, id string, data []byte) (api.Response, error) {
	return api.Response{
		StatusCode: 200,
		Data:       fmt.Appendf(nil, `{"id" : "%s"}`, id),
	}, nil
}

var _ BucketClient = (*DummyBucketClient)(nil)

type DummyBucketClient struct{}

// Create implements BucketClient.
func (d *DummyBucketClient) Create(ctx context.Context, bucketName string, data []byte) (api.Response, error) {
	return api.Response{
		StatusCode: http.StatusOK,
		Data:       data,
	}, nil
}

// Delete implements BucketClient.
func (d *DummyBucketClient) Delete(ctx context.Context, bucketName string) (api.Response, error) {
	panic("unimplemented")
}

// Get implements BucketClient.
func (d *DummyBucketClient) Get(ctx context.Context, bucketName string) (api.Response, error) {
	return api.Response{}, api.APIError{StatusCode: http.StatusNotFound}
}

// List implements BucketClient.
func (d *DummyBucketClient) List(ctx context.Context) (api.PagedListResponse, error) {
	panic("unimplemented")
}

// Update implements BucketClient.
func (d *DummyBucketClient) Update(ctx context.Context, bucketName string, data []byte) (api.Response, error) {
	panic("unimplemented")
}

var _ DocumentClient = (*DummyDocumentClient)(nil)

type DummyDocumentClient struct{}

// Create implements Client.
func (c *DummyDocumentClient) Create(ctx context.Context, metadata documents.Metadata, content []byte) (api.Response, error) {
	return api.Response{Data: []byte(`{}`)}, nil
}

// Get implements Client.
func (c *DummyDocumentClient) Get(ctx context.Context, id string) (documents.Response, error) {
	return documents.Response{}, nil
}

// List implements Client.
func (c *DummyDocumentClient) List(ctx context.Context, filter string) (documents.ListResponse, error) {
	return documents.ListResponse{}, nil
}

// Update implements Client.
func (c *DummyDocumentClient) Update(ctx context.Context, metadata documents.Metadata, content []byte) (api.Response, error) {
	return api.Response{Data: []byte(`{}`)}, nil
}

// Delete implements DocumentClient.
func (c *DummyDocumentClient) Delete(ctx context.Context, id string) (api.Response, error) {
	panic("unimplemented")
}

type DummySegmentClient struct{}

func (c *DummySegmentClient) List(_ context.Context) (api.Response, error) {
	return api.Response{Data: []byte(`[]`)}, nil
}

func (c *DummySegmentClient) GetAll(_ context.Context) ([]api.Response, error) {
	return []api.Response{}, nil
}

func (c *DummySegmentClient) Delete(_ context.Context, _ string) (api.Response, error) {
	return api.Response{}, nil
}

func (c *DummySegmentClient) Create(_ context.Context, _ []byte) (api.Response, error) {
	return api.Response{Data: []byte(`{}`)}, nil
}

func (c *DummySegmentClient) Update(_ context.Context, _ string, _ []byte) (api.Response, error) {
	return api.Response{}, nil
}

func (c *DummySegmentClient) Get(_ context.Context, _ string) (api.Response, error) {
	return api.Response{}, nil
}

type dummyBasicPaginatedClient struct{}

func (c *dummyBasicPaginatedClient) List(_ context.Context) (api.PagedListResponse, error) {
	return api.PagedListResponse{}, nil
}

func (c *dummyBasicPaginatedClient) Update(_ context.Context, _ string, _ []byte) (api.Response, error) {
	return api.Response{}, nil
}

func (c *dummyBasicPaginatedClient) Create(_ context.Context, _ []byte) (api.Response, error) {
	return api.Response{Data: []byte(`{}`)}, nil
}

func (c *dummyBasicPaginatedClient) Delete(_ context.Context, _ string) (api.Response, error) {
	return api.Response{}, nil
}

type DummyServiceLevelObjectClient struct{}

func (c *DummyServiceLevelObjectClient) List(_ context.Context) (api.PagedListResponse, error) {
	return api.PagedListResponse{}, nil
}

func (c *DummyServiceLevelObjectClient) Update(_ context.Context, _ string, _ []byte) (api.Response, error) {
	return api.Response{}, nil
}

func (c *DummyServiceLevelObjectClient) Create(_ context.Context, _ []byte) (api.Response, error) {
	return api.Response{Data: []byte(`{}`)}, nil
}

func (c *DummyServiceLevelObjectClient) Delete(_ context.Context, _ string) (api.Response, error) {
	return api.Response{}, nil
}

type DummyCredentialVaultClient struct{}

func (c *DummyCredentialVaultClient) List(_ context.Context, _ credentialvault.ListOptions) (api.PagedListResponse, error) {
	return api.PagedListResponse{}, nil
}

func (c *DummyCredentialVaultClient) Update(_ context.Context, _ string, _ []byte) (api.Response, error) {
	return api.Response{}, nil
}

func (c *DummyCredentialVaultClient) Create(_ context.Context, _ []byte) (api.Response, error) {
	return api.Response{Data: []byte(`{}`)}, nil
}

func (c *DummyCredentialVaultClient) Delete(_ context.Context, _ string) (api.Response, error) {
	return api.Response{}, nil
}

var _ SyntheticMonitorClient = (*DummySyntheticMonitorClient)(nil)

type DummySyntheticMonitorClient struct{}

func (c *DummySyntheticMonitorClient) ListMonitors(_ context.Context, _ synthetic.ListMonitorsOptions) (api.ListResponse, error) {
	return api.ListResponse{}, nil
}

func (c *DummySyntheticMonitorClient) GetMonitor(_ context.Context, _ string) (api.Response, error) {
	return api.Response{}, nil
}

func (c *DummySyntheticMonitorClient) CreateMonitor(_ context.Context, _ []byte) (api.Response, error) {
	return api.Response{Data: []byte(fmt.Sprintf(`{"id":"%s"}`, uuid.NewString()))}, nil
}

func (c *DummySyntheticMonitorClient) UpdateMonitor(_ context.Context, _ string, _ []byte) (api.Response, error) {
	return api.Response{}, nil
}

func (c *DummySyntheticMonitorClient) DeleteMonitor(_ context.Context, _ string) error {
	return nil
}

var _ SyntheticLocationClient = (*DummySyntheticLocationClient)(nil)

type DummySyntheticLocationClient struct{}

func (c *DummySyntheticLocationClient) ListLocations(_ context.Context, _ synthetic.ListLocationsOptions) (api.ListResponse, error) {
	return api.ListResponse{}, nil
}

func (c *DummySyntheticLocationClient) GetLocation(_ context.Context, _ string) (api.Response, error) {
	return api.Response{}, nil
}

func (c *DummySyntheticLocationClient) CreateLocation(_ context.Context, _ []byte) (api.Response, error) {
	return api.Response{Data: []byte(fmt.Sprintf(`{"id":"%s"}`, uuid.NewString()))}, nil
}

func (c *DummySyntheticLocationClient) UpdateLocation(_ context.Context, _ string, _ []byte) (api.Response, error) {
	return api.Response{}, nil
}

func (c *DummySyntheticLocationClient) DeleteLocation(_ context.Context, _ string) error {
	return nil
}

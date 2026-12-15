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
	"maps"

	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/project"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/resource"
)

// DownloadAPI downloads the configs of all synthetic resources.
type DownloadAPI struct {
	downloadables []resource.Downloadable
}

func NewDownloadAPI(monitor, location resource.Downloadable) *DownloadAPI {
	return &DownloadAPI{downloadables: []resource.Downloadable{monitor, location}}
}

func (a DownloadAPI) Download(ctx context.Context, projectName string) (project.ConfigsPerType, error) {
	result := project.ConfigsPerType{}
	for _, d := range a.downloadables {
		configs, err := d.Download(ctx, projectName)
		if err != nil {
			return nil, err
		}
		maps.Copy(result, configs)
	}
	return result, nil
}

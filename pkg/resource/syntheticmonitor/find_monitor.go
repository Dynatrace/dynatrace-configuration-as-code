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

package syntheticmonitor

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/api"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/synthetic"
)

type monitorLister interface {
	ListMonitors(ctx context.Context, opts synthetic.ListMonitorsOptions) (api.ListResponse, error)
}

func listMonitorIDs(ctx context.Context, lister monitorLister, opts synthetic.ListMonitorsOptions) ([]string, error) {
	resp, err := lister.ListMonitors(ctx, opts)
	if err != nil {
		return nil, err
	}
	return extractIDs(resp.Objects)
}

// findMonitorIDByExternalID returns an empty id if no monitor with the given externalID exists.
func findMonitorIDByExternalID(ctx context.Context, lister monitorLister, externalID string) (string, error) {
	ids, err := listMonitorIDs(ctx, lister, synthetic.ListMonitorsOptions{MonitorSelector: fmt.Sprintf("externalId(%s)", externalID)})
	if err != nil {
		return "", err
	}

	switch len(ids) {
	case 0:
		return "", nil
	case 1:
		return ids[0], nil
	default:
		return "", fmt.Errorf("found more than one synthetic monitor with externalId %q; matching IDs: %v", externalID, ids)
	}
}

func extractIDs(objects [][]byte) ([]string, error) {
	ids := make([]string, 0, len(objects))
	for _, o := range objects {
		var m monitorResponse
		if err := json.Unmarshal(o, &m); err != nil {
			return nil, fmt.Errorf("failed to unmarshal synthetic monitor: %w", err)
		}
		ids = append(ids, m.ID)
	}
	return ids, nil
}

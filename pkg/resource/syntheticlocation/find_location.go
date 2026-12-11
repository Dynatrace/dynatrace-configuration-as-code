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

package syntheticlocation

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/api"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/synthetic"
)

type locationLister interface {
	ListLocations(ctx context.Context, opts synthetic.ListLocationsOptions) (api.ListResponse, error)
}

type location struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// listPrivateLocations returns only private locations, as public locations are not managed by monaco.
func listPrivateLocations(ctx context.Context, lister locationLister) ([]location, error) {
	resp, err := lister.ListLocations(ctx, synthetic.ListLocationsOptions{Type: "PRIVATE"})
	if err != nil {
		return nil, err
	}

	locations := make([]location, 0, len(resp.Objects))
	for _, o := range resp.Objects {
		var l location
		if err := json.Unmarshal(o, &l); err != nil {
			return nil, fmt.Errorf("failed to unmarshal synthetic location: %w", err)
		}
		locations = append(locations, l)
	}
	return locations, nil
}

// findPrivateLocationIDByName returns an empty id if no private location with the given name exists.
func findPrivateLocationIDByName(ctx context.Context, lister locationLister, name string) (string, error) {
	locations, err := listPrivateLocations(ctx, lister)
	if err != nil {
		return "", err
	}

	var found []location
	for _, l := range locations {
		if l.Name == name {
			found = append(found, l)
		}
	}

	switch {
	case len(found) == 0:
		return "", nil
	case len(found) > 1:
		return "", fmt.Errorf("found more than one synthetic location with name %q; matching IDs: %v", name, locationIDs(found))
	default:
		return found[0].ID, nil
	}
}

func locationIDs(locations []location) []string {
	ids := make([]string, 0, len(locations))
	for _, l := range locations {
		ids = append(ids, l.ID)
	}
	return ids
}

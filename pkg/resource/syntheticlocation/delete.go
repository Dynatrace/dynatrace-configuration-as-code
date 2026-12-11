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
	"fmt"
	"log/slog"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/api"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/synthetic"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/internal/log"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/delete/pointer"
)

type DeleteSource interface {
	ListLocations(ctx context.Context, opts synthetic.ListLocationsOptions) (api.ListResponse, error)
	DeleteLocation(ctx context.Context, id string) error
}

type Deleter struct {
	source DeleteSource
}

func NewDeleter(source DeleteSource) *Deleter {
	return &Deleter{source}
}

func (d Deleter) Delete(ctx context.Context, dps []pointer.DeletePointer) error {
	if len(dps) == 0 {
		return nil
	}
	slog.InfoContext(ctx, "Deleting synthetic locations", log.TypeAttr(config.SyntheticLocationID), slog.Int("count", len(dps)))

	errCount := 0
	for _, dp := range dps {
		if err := d.deleteSingle(ctx, dp); err != nil {
			errCount++
		}
	}
	if errCount > 0 {
		return fmt.Errorf("failed to delete %d synthetic location(s)", errCount)
	}
	return nil
}

func (d Deleter) deleteSingle(ctx context.Context, dp pointer.DeletePointer) error {
	logger := slog.With(log.TypeAttr(dp.Type), slog.String("id", dp.OriginObjectId))
	id := dp.OriginObjectId

	if id == "" {
		name := dp.Identifier
		logger = slog.With(log.TypeAttr(dp.Type), slog.String("name", name))

		var err error
		id, err = findPrivateLocationIDByName(ctx, d.source, name)
		if err != nil {
			logger.ErrorContext(ctx, "Failed to get synthetic location by name", log.ErrorAttr(err))
			return err
		}

		if id == "" {
			logger.DebugContext(ctx, "No synthetic location found with name")
			return nil
		}

		logger = logger.With(slog.String("id", id))
	}

	return d.deleteByID(ctx, logger, id)
}

func (d Deleter) deleteByID(ctx context.Context, logger *slog.Logger, id string) error {
	err := d.source.DeleteLocation(ctx, id)
	if err != nil && !api.IsNotFoundError(err) {
		logger.ErrorContext(ctx, "Failed to delete synthetic location", log.ErrorAttr(err))
		return fmt.Errorf("failed to delete synthetic location with id %q: %w", id, err)
	}

	logger.DebugContext(ctx, "Synthetic location deleted successfully")
	return nil
}

// DeleteAll deletes all private locations. Public locations are never deleted.
func (d Deleter) DeleteAll(ctx context.Context) error {
	slog.InfoContext(ctx, "Deleting all synthetic locations", log.TypeAttr(config.SyntheticLocationID))

	locations, err := listPrivateLocations(ctx, d.source)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to list synthetic locations", log.TypeAttr(config.SyntheticLocationID), log.ErrorAttr(err))
		return err
	}

	errCount := 0
	for _, l := range locations {
		logger := slog.With(log.TypeAttr(config.SyntheticLocationID), slog.String("id", l.ID))
		if err := d.deleteByID(ctx, logger, l.ID); err != nil {
			errCount++
		}
	}

	if errCount > 0 {
		slog.ErrorContext(ctx, "Failed to delete some synthetic locations", slog.Int("count", errCount))
		return fmt.Errorf("failed to delete %d synthetic location(s)", errCount)
	}
	return nil
}

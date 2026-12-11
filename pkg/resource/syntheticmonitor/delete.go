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
	"fmt"
	"log/slog"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/api"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/synthetic"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/internal/idutils"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/internal/log"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/config"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/delete/pointer"
)

type DeleteSource interface {
	ListMonitors(ctx context.Context, opts synthetic.ListMonitorsOptions) (api.ListResponse, error)
	DeleteMonitor(ctx context.Context, id string) error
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
	slog.InfoContext(ctx, "Deleting synthetic monitors", log.TypeAttr(config.SyntheticMonitorID), slog.Int("count", len(dps)))

	errCount := 0
	for _, dp := range dps {
		if err := d.deleteSingle(ctx, dp); err != nil {
			errCount++
		}
	}
	if errCount > 0 {
		return fmt.Errorf("failed to delete %d synthetic monitor(s)", errCount)
	}
	return nil
}

func (d Deleter) deleteSingle(ctx context.Context, dp pointer.DeletePointer) error {
	logger := slog.With(log.TypeAttr(dp.Type), slog.String("id", dp.OriginObjectId))
	id := dp.OriginObjectId

	if id == "" {
		coordinate := dp.AsCoordinate()
		logger = slog.With(log.CoordinateAttr(coordinate))
		externalID := idutils.GenerateExternalID(coordinate)

		var err error
		id, err = findMonitorIDByExternalID(ctx, d.source, externalID)
		if err != nil {
			logger.ErrorContext(ctx, "Failed to get synthetic monitor by external ID", slog.String("externalId", externalID), log.ErrorAttr(err))
			return err
		}

		if id == "" {
			logger.DebugContext(ctx, "No synthetic monitor found with external ID", slog.String("externalId", externalID))
			return nil
		}

		logger = logger.With(slog.String("id", id))
	}

	return d.deleteByID(ctx, logger, id)
}

func (d Deleter) deleteByID(ctx context.Context, logger *slog.Logger, id string) error {
	err := d.source.DeleteMonitor(ctx, id)
	if err != nil && !api.IsNotFoundError(err) {
		logger.ErrorContext(ctx, "Failed to delete synthetic monitor", log.ErrorAttr(err))
		return fmt.Errorf("failed to delete synthetic monitor with id %q: %w", id, err)
	}

	logger.DebugContext(ctx, "Synthetic monitor deleted successfully")
	return nil
}

func (d Deleter) DeleteAll(ctx context.Context) error {
	slog.InfoContext(ctx, "Deleting all synthetic monitors", log.TypeAttr(config.SyntheticMonitorID))

	ids, err := listMonitorIDs(ctx, d.source, synthetic.ListMonitorsOptions{})
	if err != nil {
		slog.ErrorContext(ctx, "Failed to list synthetic monitors", log.TypeAttr(config.SyntheticMonitorID), log.ErrorAttr(err))
		return err
	}

	errCount := 0
	for _, id := range ids {
		logger := slog.With(log.TypeAttr(config.SyntheticMonitorID), slog.String("id", id))
		if err := d.deleteByID(ctx, logger, id); err != nil {
			errCount++
		}
	}

	if errCount > 0 {
		slog.ErrorContext(ctx, "Failed to delete some synthetic monitors", slog.Int("count", errCount))
		return fmt.Errorf("failed to delete %d synthetic monitor(s)", errCount)
	}
	return nil
}

// Copyright (C) 2019-2026 Chrystian Huot <chrystian.huot@saubeo.solutions>
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program.  If not, see <http://www.gnu.org/licenses/>

package persistence

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"rdio-scanner/internal/domain"
)

// audioFetchLimitsKey is the options row the fetch limits are kept in.
const audioFetchLimitsKey = "audioFetchLimits"

// AudioFetchLimits keeps the limits on how many recordings one access code may take out of the
// call history. They are one row of the options table, beside the other settings that are not
// part of the configuration the administrator's sections save: the numbers an operator chose
// live in the deployment's own database and nowhere else.
type AudioFetchLimits struct {
	store store
}

// NewAudioFetchLimits builds the store over the server's database.
func NewAudioFetchLimits(db *sql.DB, dialect Dialect) *AudioFetchLimits {
	return &AudioFetchLimits{store: newStore(db, dialect)}
}

// Read answers the limits as they were last saved. A deployment that never saved any has none:
// every limit is zero, and zero refuses nothing.
func (limits *AudioFetchLimits) Read(ctx context.Context) (domain.AudioFetchLimits, error) {
	const query = `SELECT "value" FROM "options" WHERE "key" = ? ORDER BY "optionId" DESC`

	var raw string

	err := limits.store.queryRow(ctx, query, audioFetchLimitsKey).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.AudioFetchLimits{}, nil
	}

	if err != nil {
		return domain.AudioFetchLimits{}, statementError("audiofetches", "read", err, query)
	}

	saved := domain.AudioFetchLimits{}

	if err := json.Unmarshal([]byte(raw), &saved); err != nil {
		return domain.AudioFetchLimits{}, operationError("audiofetches", "read", fmt.Errorf("%s: %w", audioFetchLimitsKey, err))
	}

	return saved.Clamped(), nil
}

// Write saves the limits over the ones saved before.
func (limits *AudioFetchLimits) Write(ctx context.Context, next domain.AudioFetchLimits) error {
	b, err := json.Marshal(next.Clamped())
	if err != nil {
		return operationError("audiofetches", "write", err)
	}

	res, err := limits.store.exec(ctx, optionsUpdateQuery, string(b), audioFetchLimitsKey)
	if err != nil {
		return statementError("audiofetches", "write", err, optionsUpdateQuery)
	}

	if stored, err := res.RowsAffected(); err == nil && stored > 0 {
		return nil
	}

	if _, err := limits.store.exec(ctx, optionsInsertQuery, audioFetchLimitsKey, string(b)); err != nil {
		return statementError("audiofetches", "write", err, optionsInsertQuery)
	}

	return nil
}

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
	"testing"

	"rdio-scanner/internal/domain"
)

// The limits are one row of the options table: a deployment that never saved any has none, what
// is saved is what is read back, and saving again replaces the row instead of adding another.
func TestAudioFetchLimitsAreKeptInOneOptionsRow(t *testing.T) {
	db := openMigratedLegacyDatabase(t, "options")

	defer db.Close()

	limits := NewAudioFetchLimits(db, DialectSqlite)

	ctx := context.Background()

	got, err := limits.Read(ctx)
	if err != nil {
		t.Fatalf("Read on a deployment that saved no limits: %v", err)
	}

	if got != (domain.AudioFetchLimits{}) {
		t.Errorf("a deployment that saved no limits reads %+v, want none", got)
	}

	want := domain.AudioFetchLimits{PerMinute: 20, PerHour: 300, PerDay: 2000}

	if err := limits.Write(ctx, want); err != nil {
		t.Fatalf("Write: %v", err)
	}

	if got, err := limits.Read(ctx); err != nil || got != want {
		t.Errorf("Read after a save = %+v, %v; want %+v", got, err, want)
	}

	if err := limits.Write(ctx, domain.AudioFetchLimits{PerDay: 500}); err != nil {
		t.Fatalf("Write a second time: %v", err)
	}

	if got, err := limits.Read(ctx); err != nil || got != (domain.AudioFetchLimits{PerDay: 500}) {
		t.Errorf("Read after a second save = %+v, %v; want only the day limit of 500", got, err)
	}

	var rows int

	if err := db.QueryRow(`SELECT COUNT(*) FROM "options" WHERE "key" = 'audioFetchLimits'`).Scan(&rows); err != nil {
		t.Fatalf("counting the options rows: %v", err)
	}

	if rows != 1 {
		t.Errorf("the limits are kept in %d options rows, want one", rows)
	}
}

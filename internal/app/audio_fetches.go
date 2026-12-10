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

package app

import (
	"context"

	"rdio-scanner/internal/application/ports"
	"rdio-scanner/internal/domain"
	"rdio-scanner/internal/infrastructure/persistence"
	adminbackend "rdio-scanner/internal/presentation/admin/backend"
)

// adminAudioFetches is the fetch ledger as the administrator's endpoint uses it: the ledger the
// two ways to a recording count in, and the options row its limits are saved to.
type adminAudioFetches struct {
	ledger *domain.AudioFetchLedger
	saved  *persistence.AudioFetchLimits
	clock  ports.Clock
}

var _ adminbackend.AudioFetches = adminAudioFetches{}

func (a adminAudioFetches) Limits() domain.AudioFetchLimits {
	return a.ledger.Limits()
}

func (a adminAudioFetches) Stats() domain.AudioFetchStats {
	return a.ledger.Stats(a.clock.Now())
}

// SaveLimits saves the limits and then holds the ledger to them: limits that could not be saved
// are not applied, so what the page shows after a restart is what the server was refusing by.
func (a adminAudioFetches) SaveLimits(ctx context.Context, limits domain.AudioFetchLimits) error {
	limits = limits.Clamped()

	if err := a.saved.Write(ctx, limits); err != nil {
		return err
	}

	a.ledger.SetLimits(limits)

	return nil
}

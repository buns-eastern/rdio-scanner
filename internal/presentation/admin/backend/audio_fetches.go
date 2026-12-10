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

package backend

import (
	"context"
	"net/http"

	"rdio-scanner/internal/domain"
)

// AudioFetches is the ledger of recordings taken out of the call history, as the administrator's
// page sees it: the limits each access code is held to, and what has been taken.
type AudioFetches interface {
	Limits() domain.AudioFetchLimits
	Stats() domain.AudioFetchStats
	SaveLimits(ctx context.Context, limits domain.AudioFetchLimits) error
}

type audioFetchesReply struct {
	OK     bool                    `json:"ok"`
	Limits domain.AudioFetchLimits `json:"limits"`
	Stats  domain.AudioFetchStats  `json:"stats"`
}

func (admin *Admin) audioFetchesReply() audioFetchesReply {
	return audioFetchesReply{
		OK:     true,
		Limits: admin.audioFetches.Limits(),
		Stats:  admin.audioFetches.Stats(),
	}
}

// submittedAudioFetchLimits reads the three limits out of a submission. Each has to be there, and
// each has to be a whole number a limit can be: a submission that is not is refused whole, so a
// page never saves one limit and silently drops another.
func submittedAudioFetchLimits(submitted map[string]any) (domain.AudioFetchLimits, bool) {
	limit := func(key string) (uint, bool) {
		value, ok := submitted[key].(float64)
		if !ok || value < 0 || value > domain.MaxAudioFetchLimit || value != float64(uint(value)) {
			return 0, false
		}

		return uint(value), true
	}

	perMinute, okMinute := limit("perMinute")
	perHour, okHour := limit("perHour")
	perDay, okDay := limit("perDay")

	if !okMinute || !okHour || !okDay {
		return domain.AudioFetchLimits{}, false
	}

	return domain.AudioFetchLimits{PerMinute: perMinute, PerHour: perHour, PerDay: perDay}, true
}

// AudioFetchesEndpoint reads what has been taken out of the call history and the limits each
// access code is held to, and saves new limits.
func (admin *Admin) AudioFetchesEndpoint(w http.ResponseWriter, r *http.Request) {
	if !admin.sessionIsOpen(r) {
		w.WriteHeader(http.StatusUnauthorized)

		return
	}

	if admin.audioFetches == nil {
		w.WriteHeader(http.StatusNotFound)

		return
	}

	switch r.Method {
	case http.MethodGet:
		writeJSON(w, admin.audioFetchesReply())

	case http.MethodPut:
		submitted, err := decodeObject(r)
		if err != nil {
			admin.reportUnreadableRequest(r, err)

			w.WriteHeader(http.StatusBadRequest)

			return
		}

		next, ok := submittedAudioFetchLimits(submitted)
		if !ok {
			w.WriteHeader(http.StatusBadRequest)

			return
		}

		if err := admin.audioFetches.SaveLimits(r.Context(), next); err != nil {
			w.WriteHeader(http.StatusExpectationFailed)

			return
		}

		writeJSON(w, admin.audioFetchesReply())

	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

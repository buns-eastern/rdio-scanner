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
	"encoding/json"
	"net/http"
	"testing"

	"rdio-scanner/internal/domain"
)

type fakeAudioFetches struct {
	limits domain.AudioFetchLimits
	saved  []domain.AudioFetchLimits
}

func (f *fakeAudioFetches) Limits() domain.AudioFetchLimits { return f.limits }

func (f *fakeAudioFetches) Stats() domain.AudioFetchStats {
	return domain.AudioFetchStats{
		LastHour:       12,
		LastDay:        340,
		RefusedLastDay: 3,
		Busiest:        []domain.AudioFetchUsage{{Ident: "dispatch-desk", Fetches: 300, PeakHour: 120, Bytes: 4096}},
	}
}

func (f *fakeAudioFetches) SaveLimits(_ context.Context, limits domain.AudioFetchLimits) error {
	f.saved = append(f.saved, limits)
	f.limits = limits

	return nil
}

func audioFetchesFixture(fetches *fakeAudioFetches) *adminFixture {
	fixture := newAdminFixture()
	fixture.audioFetches = fetches
	fixture.routes = fixture.buildRoutes()

	return fixture
}

type audioFetchesAnswer struct {
	OK     bool
	Limits struct{ PerMinute, PerHour, PerDay uint }
	Stats  struct {
		LastHour, LastDay, RefusedLastDay uint
		Busiest                           []struct {
			Ident    string
			Fetches  uint
			PeakHour uint
			Bytes    int64
		}
	}
}

func TestAudioFetchesAnswerTheLimitsAndWhatWasTaken(t *testing.T) {
	fixture := audioFetchesFixture(&fakeAudioFetches{limits: domain.AudioFetchLimits{PerMinute: 20, PerHour: 300, PerDay: 2000}})

	rec := fixture.serve(adminRequest{method: http.MethodGet, path: "/api/admin/audio-fetches", token: captureToken})

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/admin/audio-fetches = %d: %s", rec.Code, rec.Body.String())
	}

	var reply audioFetchesAnswer

	if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil {
		t.Fatalf("the reply does not read: %v: %s", err, rec.Body.String())
	}

	if !reply.OK || reply.Limits.PerMinute != 20 || reply.Limits.PerHour != 300 || reply.Limits.PerDay != 2000 {
		t.Errorf("the limits read as %+v", reply)
	}

	if reply.Stats.LastHour != 12 || reply.Stats.LastDay != 340 || reply.Stats.RefusedLastDay != 3 || len(reply.Stats.Busiest) != 1 {
		t.Fatalf("what was taken reads as %+v", reply.Stats)
	}

	if got := reply.Stats.Busiest[0]; got.Ident != "dispatch-desk" || got.Fetches != 300 || got.PeakHour != 120 || got.Bytes != 4096 {
		t.Errorf("the busiest access code reads as %+v", got)
	}
}

func TestAudioFetchesRefuseAnOpenSessionMissing(t *testing.T) {
	fetches := &fakeAudioFetches{}
	fixture := audioFetchesFixture(fetches)

	for _, method := range []string{http.MethodGet, http.MethodPut} {
		rec := fixture.serve(adminRequest{method: method, path: "/api/admin/audio-fetches", body: `{"perMinute":1,"perHour":1,"perDay":1}`})

		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s without a session answered %d, want %d", method, rec.Code, http.StatusUnauthorized)
		}
	}

	if len(fetches.saved) != 0 {
		t.Errorf("a caller with no session saved limits: %+v", fetches.saved)
	}
}

func TestAudioFetchesSaveTheLimitsAnAdministratorSubmits(t *testing.T) {
	fetches := &fakeAudioFetches{}
	fixture := audioFetchesFixture(fetches)

	rec := fixture.serve(adminRequest{method: http.MethodPut, path: "/api/admin/audio-fetches", token: captureToken,
		body: `{"perMinute":20,"perHour":300,"perDay":0}`})

	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/admin/audio-fetches = %d: %s", rec.Code, rec.Body.String())
	}

	if want := (domain.AudioFetchLimits{PerMinute: 20, PerHour: 300}); len(fetches.saved) != 1 || fetches.saved[0] != want {
		t.Fatalf("saved %+v, want %+v once", fetches.saved, want)
	}

	var reply audioFetchesAnswer

	json.Unmarshal(rec.Body.Bytes(), &reply)

	if !reply.OK || reply.Limits.PerMinute != 20 || reply.Limits.PerHour != 300 || reply.Limits.PerDay != 0 {
		t.Errorf("the save was answered with %+v, want the limits as they now stand", reply)
	}
}

// A submission that is not three whole numbers a limit can be is refused whole: nothing is saved.
func TestAudioFetchesRefuseASubmissionThatIsNotThreeLimits(t *testing.T) {
	for _, body := range []string{
		`{"perMinute":20,"perHour":300}`,
		`{"perMinute":-1,"perHour":300,"perDay":0}`,
		`{"perMinute":1.5,"perHour":300,"perDay":0}`,
		`{"perMinute":"20","perHour":300,"perDay":0}`,
		`{"perMinute":20,"perHour":300,"perDay":1000001}`,
	} {
		fetches := &fakeAudioFetches{}
		fixture := audioFetchesFixture(fetches)

		rec := fixture.serve(adminRequest{method: http.MethodPut, path: "/api/admin/audio-fetches", token: captureToken, body: body})

		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s was answered %d, want %d", body, rec.Code, http.StatusBadRequest)
		}

		if len(fetches.saved) != 0 {
			t.Errorf("%s saved %+v, want nothing saved", body, fetches.saved)
		}
	}
}

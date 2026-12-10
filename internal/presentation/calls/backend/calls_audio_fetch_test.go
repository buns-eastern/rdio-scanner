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
	"net/http"
	"strings"
	"testing"

	"rdio-scanner/internal/domain"
)

// audioEntries are the sentences the fixture's log holds under the audio part of the log view.
func audioEntries(fixture *callsFixture) []string {
	out := []string{}

	for _, entry := range fixture.logs.Recorded() {
		if entry.Source == domain.LogSourceAudio {
			out = append(out, entry.Message)
		}
	}

	return out
}

// A recording that leaves through this surface is filed with the access code it left under, so a
// history being pulled in bulk is found by one filter and tied to one identity.
func TestAudioEndpointFilesTheFetchWithTheAccessCodeThatAsked(t *testing.T) {
	fixture := newCallsFixture(t)

	fixture.seedAccessList(t, wildcardScope())

	rec := fixture.serve(callsRequest{method: http.MethodGet, path: "/api/calls/1/audio", code: listenerCode})

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/calls/1/audio with the listener's code = %d, want the recording", rec.Code)
	}

	got := audioEntries(fixture)

	if len(got) != 1 {
		t.Fatalf("the fetch was filed %d times under audio, want once: %v", len(got), got)
	}

	const front = "call 1 fetched over the web API (1 KB) from "

	if !strings.HasPrefix(got[0], front) {
		t.Errorf("the fetch was filed as %q, want it to begin %q", got[0], front)
	}

	if back := " as " + listenerIdent; !strings.HasSuffix(got[0], back) {
		t.Errorf("the fetch was filed as %q, want it to end %q: the entry names the access code that asked", got[0], back)
	}
}

// The administrator presents no access code, so the entry names the address and stops there.
func TestAudioEndpointFilesAnAdministratorsFetchByAddressAlone(t *testing.T) {
	fixture := newCallsFixture(t)

	rec := fixture.serve(callsRequest{method: http.MethodGet, path: "/api/calls/1/audio", token: adminToken})

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/calls/1/audio = %d, want the recording", rec.Code)
	}

	got := audioEntries(fixture)

	if len(got) != 1 {
		t.Fatalf("the fetch was filed %d times under audio, want once: %v", len(got), got)
	}

	if !strings.HasPrefix(got[0], "call 1 fetched over the web API (1 KB) from ") || strings.Contains(got[0], " as ") {
		t.Errorf("the fetch was filed as %q, want the call, the size and the address, and no access code", got[0])
	}
}

// An answer that carries none of the recording is not a fetch, and files nothing.
func TestAudioEndpointFilesNothingForAHeadRequest(t *testing.T) {
	fixture := newCallsFixture(t)

	rec := fixture.serve(callsRequest{method: http.MethodHead, path: "/api/calls/1/audio", token: adminToken})

	if rec.Code != http.StatusOK {
		t.Fatalf("HEAD /api/calls/1/audio = %d, want %d", rec.Code, http.StatusOK)
	}

	if got := audioEntries(fixture); len(got) != 0 {
		t.Errorf("a HEAD request was filed as a fetch: %v", got)
	}
}

// A call the caller may not see is answered as a call that is not there, and nothing left the
// server, so nothing is filed.
func TestAudioEndpointFilesNothingForARecordingThatDidNotLeave(t *testing.T) {
	fixture := newCallsFixture(t)

	rec := fixture.serve(callsRequest{method: http.MethodGet, path: "/api/calls/999999/audio", token: adminToken})

	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /api/calls/999999/audio = %d, want %d", rec.Code, http.StatusNotFound)
	}

	if got := audioEntries(fixture); len(got) != 0 {
		t.Errorf("a recording that was never sent was filed as a fetch: %v", got)
	}
}

// A recording over the limit the operator set is refused before it is read, the refusal is the
// answer a client is given for asking too often, and the entry about it is filed once however
// long the client keeps asking.
func TestAudioEndpointRefusesAFetchOverTheLimitAndFilesItOnce(t *testing.T) {
	fixture := newCallsFixture(t)

	fixture.seedAccessList(t, wildcardScope())

	fixture.fetches.SetLimits(domain.AudioFetchLimits{PerMinute: 2})

	for i := 0; i < 2; i++ {
		if rec := fixture.serve(callsRequest{method: http.MethodGet, path: "/api/calls/1/audio", code: listenerCode}); rec.Code != http.StatusOK {
			t.Fatalf("fetch %d under the limit = %d, want the recording", i+1, rec.Code)
		}
	}

	for i := 0; i < 5; i++ {
		rec := fixture.serve(callsRequest{method: http.MethodGet, path: "/api/calls/1/audio", code: listenerCode})

		if rec.Code != http.StatusTooManyRequests {
			t.Fatalf("fetch %d over the limit = %d, want %d", i+1, rec.Code, http.StatusTooManyRequests)
		}

		if rec.Body.Len() != 0 {
			t.Errorf("the refusal carried %d bytes, want none of the recording", rec.Body.Len())
		}
	}

	const want = "ident " + listenerIdent + " reached its limit of 2 fetches in one minute, and more fetches are refused until it clears"

	filed := 0

	for _, entry := range fixture.logs.Recorded() {
		if entry.Source == domain.LogSourceAudio && entry.Message == want {
			filed++

			if entry.Level != domain.LogLevelWarn {
				t.Errorf("the reached limit was filed at %q, want it filed as a warning", entry.Level)
			}
		}
	}

	if filed != 1 {
		t.Errorf("the reached limit was filed %d times, want once: %v", filed, audioEntries(fixture))
	}

	// The administrator carries no access code and is not held to a listener's limit.
	if rec := fixture.serve(callsRequest{method: http.MethodGet, path: "/api/calls/1/audio", token: adminToken}); rec.Code != http.StatusOK {
		t.Errorf("the administrator's fetch = %d, want the recording whatever a listener has taken", rec.Code)
	}

	// A HEAD request carries no recording, and is neither counted nor refused.
	if rec := fixture.serve(callsRequest{method: http.MethodHead, path: "/api/calls/1/audio", code: listenerCode}); rec.Code != http.StatusOK {
		t.Errorf("HEAD over the limit = %d, want %d", rec.Code, http.StatusOK)
	}
}

// What leaves through this surface is counted in the ledger the listener's own connection counts
// in: the access code's fetches and how much they carried.
func TestAudioEndpointCountsWhatItSendsInTheLedger(t *testing.T) {
	fixture := newCallsFixture(t)

	fixture.seedAccessList(t, wildcardScope())

	for i := 0; i < 3; i++ {
		fixture.serve(callsRequest{method: http.MethodGet, path: "/api/calls/1/audio", code: listenerCode})
	}

	stats := fixture.fetches.Stats(fixture.clock.Now())

	if stats.LastDay != 3 || len(stats.Busiest) != 1 {
		t.Fatalf("the ledger holds %+v, want three fetches under one access code", stats)
	}

	if got := stats.Busiest[0]; got.Ident != listenerIdent || got.Fetches != 3 || got.Bytes != int64(3*len("audio-bytes-of-fire-1.mp3")) {
		t.Errorf("the ledger's account is %+v, want %s with 3 fetches of the stored recording", got, listenerIdent)
	}
}

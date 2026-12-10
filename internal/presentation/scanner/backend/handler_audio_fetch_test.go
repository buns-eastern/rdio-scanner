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
	"testing"

	"rdio-scanner/internal/domain"
)

// A recording a listener takes out of the history over its own connection is filed under the
// audio part of the log view, with the call and what the listener said it was for, and not among
// the joins and departures.
func TestAFetchOfOneCallIsFiledUnderAudio(t *testing.T) {
	f := newBareFixture(t, openSettings)

	wiredTo(t, f)

	conn := f.dialEndpoint(t)

	f.send(t, conn, Message{Command: CommandConfig})

	if frame := f.expectOn(t, conn); frame.Command != CommandConfig {
		t.Fatalf("the configuration request was answered with %v, want the configuration", frame.Command)
	}

	f.send(t, conn, Message{Command: CommandCall, Payload: "1", Flag: "play"})

	if frame := f.expectOn(t, conn); frame.Command != CommandCall {
		t.Fatalf("the fetch was answered with %v, want the call", frame.Command)
	}

	f.waitFor(t, func() bool {
		return f.loggedAs(domain.LogSourceAudio, "call 1 fetched over the live connection (play, ")
	}, "the fetch to be filed under the audio part of the log view")

	if f.loggedAs(domain.LogSourceLivefeed, "call 1 fetched") {
		t.Errorf("the fetch was filed among the joins and departures, want it under its own part of the log view")
	}
}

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
	"encoding/base64"
	"testing"
	"time"

	"github.com/gorilla/websocket"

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

// A fetch over the limit the operator set is not answered, the access code's reached limit is
// filed once, and a reconnection is the same account: the count belongs to the access code and
// not to the connection.
func TestAFetchOverTheLimitIsNotAnsweredAndAReconnectionIsTheSameAccount(t *testing.T) {
	f := newBareFixture(t, restrictedSettings)

	w := wiredTo(t, f)

	scope, _ := domain.ParseAccessScope([]any{map[string]any{"id": float64(10001), "talkgroups": "*"}})

	w.restrict(domain.Access{ID: 1, Code: "capture-limited", Ident: "Capture limited", Scope: scope})

	f.fetches.SetLimits(domain.AudioFetchLimits{PerHour: 2})

	unlock := func() *websocket.Conn {
		conn := f.dialEndpoint(t)

		f.send(t, conn, Message{Command: CommandAccessCode, Payload: base64.StdEncoding.EncodeToString([]byte("capture-limited"))})

		if frame := f.expectOn(t, conn); frame.Command != CommandConfig {
			t.Fatalf("the accepted code was answered with %v, want the configuration it allows", frame.Command)
		}

		return conn
	}

	conn := unlock()

	for i := 0; i < 2; i++ {
		f.send(t, conn, Message{Command: CommandCall, Payload: float64(1), Flag: "play"})

		if frame := f.expectOn(t, conn); frame.Command != CommandCall {
			t.Fatalf("fetch %d under the limit was answered with %v, want the call", i+1, frame.Command)
		}
	}

	f.send(t, conn, Message{Command: CommandCall, Payload: float64(1), Flag: "play"})

	if !f.quietOn(t, conn, 300*time.Millisecond) {
		t.Fatal("a fetch over the limit was answered")
	}

	const want = "ident Capture limited reached its limit of 2 fetches in one hour, and more fetches are refused until it clears"

	f.waitFor(t, func() bool { return f.loggedAt(domain.LogSourceAudio, domain.LogLevelWarn, want) }, "the reached limit to be filed")

	again := unlock()

	f.send(t, again, Message{Command: CommandCall, Payload: float64(1), Flag: "play"})

	if !f.quietOn(t, again, 300*time.Millisecond) {
		t.Error("a new connection under the same access code was answered with a call over the limit")
	}

	if filed := f.countLogged(want); filed != 1 {
		t.Errorf("the reached limit was filed %d times, want once", filed)
	}
}

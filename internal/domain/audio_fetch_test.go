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

package domain

import "testing"

// The sentence a fetch is filed with is what an operator reads to find who took what out of the
// history, so every part of it is pinned: the call, the way it left, what it was for, its size,
// the address, and the access code.
func TestAudioFetchLogMessage(t *testing.T) {
	for _, c := range []struct {
		name  string
		fetch AudioFetch
		want  string
	}{
		{
			name:  "a listener playing a call from the listening page",
			fetch: AudioFetch{CallID: 123456, Bytes: 48 * 1024, Address: "203.0.113.7", Ident: "dispatch-desk", Path: AudioFetchLiveConnection, Purpose: "play"},
			want:  "call 123456 fetched over the live connection (play, 48 KB) from 203.0.113.7 as dispatch-desk",
		},
		{
			name:  "a download, in the one-letter spelling",
			fetch: AudioFetch{CallID: 7, Bytes: 2048, Address: "203.0.113.7", Ident: "dispatch-desk", Path: AudioFetchLiveConnection, Purpose: "d"},
			want:  "call 7 fetched over the live connection (download, 2 KB) from 203.0.113.7 as dispatch-desk",
		},
		{
			name:  "the web API names no purpose",
			fetch: AudioFetch{CallID: 123456, Bytes: 48 * 1024, Address: "203.0.113.7", Ident: "dispatch-desk", Path: AudioFetchWebAPI},
			want:  "call 123456 fetched over the web API (48 KB) from 203.0.113.7 as dispatch-desk",
		},
		{
			name:  "a caller with no access code is named by address alone",
			fetch: AudioFetch{CallID: 9, Bytes: 1024, Address: "203.0.113.7", Path: AudioFetchWebAPI},
			want:  "call 9 fetched over the web API (1 KB) from 203.0.113.7",
		},
		{
			name:  "a flag that is not one of the two purposes is never written",
			fetch: AudioFetch{CallID: 9, Bytes: 1024, Address: "203.0.113.7", Path: AudioFetchLiveConnection, Purpose: "anything a client chose to send"},
			want:  "call 9 fetched over the live connection (1 KB) from 203.0.113.7",
		},
		{
			name:  "a recording smaller than a kilobyte still reads as sent",
			fetch: AudioFetch{CallID: 9, Bytes: 25, Address: "203.0.113.7", Path: AudioFetchWebAPI},
			want:  "call 9 fetched over the web API (1 KB) from 203.0.113.7",
		},
	} {
		if got := c.fetch.LogMessage(); got != c.want {
			t.Errorf("%s: LogMessage() = %q, want %q", c.name, got, c.want)
		}
	}
}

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

import (
	"fmt"
	"strconv"
	"strings"
)

// AudioFetchPath is the way a recording left the server for a listener who asked for it out of the
// call history. The words are the ones the log entry reads with.
type AudioFetchPath string

const (
	// AudioFetchLiveConnection is the listener's own connection: the request the listening page
	// and the mobile applications make for one recorded call.
	AudioFetchLiveConnection AudioFetchPath = "the live connection"

	// AudioFetchWebAPI is the call history's HTTP entry point for one recording.
	AudioFetchWebAPI AudioFetchPath = "the web API"
)

// AudioFetch is one recording taken out of the call history: which call, how much of it was sent,
// the address that asked, and the access code it asked under. A call the server pushes to its
// listeners as it is recorded is not one of these — nobody asked for it.
type AudioFetch struct {
	// CallID is the recorded call.
	CallID uint64

	// Bytes is how much of the recording was sent.
	Bytes int64

	// Address is the machine that asked.
	Address string

	// Ident is the identity of the access code the request carried, and empty for a caller who
	// presented none: the administrator, or anybody on a server that asks nobody for a code.
	Ident string

	// Path is the way the recording left.
	Path AudioFetchPath

	// Purpose is what the listener said the recording was for, in the listener's own word. Only
	// the two words the listening page sends are ever written; anything else is left out.
	Purpose string
}

// LogMessage is the sentence the log view files a fetch with.
func (fetch AudioFetch) LogMessage() string {
	details := []string{}

	if purpose := audioFetchPurpose(fetch.Purpose); purpose != "" {
		details = append(details, purpose)
	}

	details = append(details, audioFetchSize(fetch.Bytes))

	message := fmt.Sprintf("call %d fetched over %s (%s) from %s", fetch.CallID, fetch.Path, strings.Join(details, ", "), fetch.Address)

	if fetch.Ident != "" {
		message += " as " + fetch.Ident
	}

	return message
}

// audioFetchPurpose reads the flag a listener sent with its request. The flag is the listener's
// to choose, so it is never written as it arrived: the two purposes a listening page names are
// recognized, in the long spelling and the one-letter one, and everything else is nothing.
func audioFetchPurpose(flag string) string {
	switch flag {
	case "play", "p":
		return "play"

	case "download", "d":
		return "download"
	}

	return ""
}

// audioFetchSize names a size in whole kilobytes, rounded up so that a recording that was sent
// at all never reads as nothing.
func audioFetchSize(bytes int64) string {
	if bytes < 0 {
		bytes = 0
	}

	return strconv.FormatInt((bytes+1023)/1024, 10) + " KB"
}

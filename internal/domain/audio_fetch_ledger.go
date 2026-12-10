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
	"sort"
	"sync"
	"time"
)

// AudioFetchLimits is how many recordings one access code may take out of the call history in a
// minute, in an hour, and in a day. A limit of zero is no limit, which is how a server starts:
// nothing is refused until its operator names a number.
type AudioFetchLimits struct {
	PerMinute uint `json:"perMinute"`
	PerHour   uint `json:"perHour"`
	PerDay    uint `json:"perDay"`
}

// MaxAudioFetchLimit is the largest number a limit is read as.
const MaxAudioFetchLimit = 1000000

// Clamped is the limits with each number held to what a limit can be.
func (limits AudioFetchLimits) Clamped() AudioFetchLimits {
	clamp := func(n uint) uint {
		if n > MaxAudioFetchLimit {
			return MaxAudioFetchLimit
		}

		return n
	}

	return AudioFetchLimits{PerMinute: clamp(limits.PerMinute), PerHour: clamp(limits.PerHour), PerDay: clamp(limits.PerDay)}
}

// AudioFetchWindow is the span one limit counts over, in the words the log entry reads with.
type AudioFetchWindow string

const (
	AudioFetchWindowMinute AudioFetchWindow = "one minute"
	AudioFetchWindowHour   AudioFetchWindow = "one hour"
	AudioFetchWindowDay    AudioFetchWindow = "one day"
)

// AudioFetchRefusal is a fetch the ledger turned down: whose it was, and the limit it ran into.
type AudioFetchRefusal struct {
	Ident  string
	Limit  uint
	Window AudioFetchWindow

	// Announce says this is the request that found the limit reached. The requests refused after
	// it say nothing more until the limit clears and is reached again, so a client that keeps
	// asking leaves one entry and not one for every request.
	Announce bool
}

// LogMessage is the sentence the log view files a reached limit with.
func (refusal AudioFetchRefusal) LogMessage() string {
	return fmt.Sprintf("ident %s reached its limit of %d fetches in %s, and more fetches are refused until it clears",
		refusal.Ident, refusal.Limit, refusal.Window)
}

// AudioFetchUsage is what one access code took out of the history over the last day.
type AudioFetchUsage struct {
	Ident   string `json:"ident"`
	Fetches uint   `json:"fetches"`

	// PeakHour is the most it took in any sixty minutes of that day.
	PeakHour uint  `json:"peakHour"`
	Bytes    int64 `json:"bytes"`
}

// AudioFetchStats is what the ledger holds, as the administrator's page reads it.
type AudioFetchStats struct {
	LastHour       uint              `json:"lastHour"`
	LastDay        uint              `json:"lastDay"`
	RefusedLastDay uint              `json:"refusedLastDay"`
	Busiest        []AudioFetchUsage `json:"busiest"`
}

// audioFetchBusiest is how many access codes the busiest list names.
const audioFetchBusiest = 10

const (
	audioFetchMinuteSeconds = 60
	audioFetchHourMinutes   = 60
	audioFetchDayMinutes    = 24 * 60
)

type audioFetchTally struct {
	fetches uint
	refused uint
	bytes   int64
}

// audioFetchAccount is what one access code has taken: its fetches second by second over the
// last minute, and minute by minute over the last day.
type audioFetchAccount struct {
	ident    string
	seconds  map[int64]uint
	minutes  map[int64]*audioFetchTally
	refusing map[AudioFetchWindow]bool
}

// AudioFetchLedger counts the recordings each access code takes out of the call history, and
// refuses the ones over a limit. The count belongs to the access code and to nothing else: not
// to an address, not to a connection, and not to the way the recording was asked for, so a
// client that reconnects, moves, or changes its way in is still the same account. The ledger is
// held in memory and starts empty with the server.
type AudioFetchLedger struct {
	mutex    sync.Mutex
	limits   AudioFetchLimits
	accounts map[uint64]*audioFetchAccount
}

// NewAudioFetchLedger is a ledger with no limits and nothing counted.
func NewAudioFetchLedger() *AudioFetchLedger {
	return &AudioFetchLedger{accounts: map[uint64]*audioFetchAccount{}}
}

// SetLimits replaces the limits. What has been counted stays counted.
func (ledger *AudioFetchLedger) SetLimits(limits AudioFetchLimits) {
	if ledger == nil {
		return
	}

	ledger.mutex.Lock()
	defer ledger.mutex.Unlock()

	ledger.limits = limits.Clamped()
}

// Limits is the limits the ledger is refusing by.
func (ledger *AudioFetchLedger) Limits() AudioFetchLimits {
	if ledger == nil {
		return AudioFetchLimits{}
	}

	ledger.mutex.Lock()
	defer ledger.mutex.Unlock()

	return ledger.limits
}

func (ledger *AudioFetchLedger) account(accessID uint64) *audioFetchAccount {
	account, ok := ledger.accounts[accessID]
	if !ok {
		account = &audioFetchAccount{
			seconds:  map[int64]uint{},
			minutes:  map[int64]*audioFetchTally{},
			refusing: map[AudioFetchWindow]bool{},
		}

		ledger.accounts[accessID] = account
	}

	return account
}

func (account *audioFetchAccount) minute(at int64) *audioFetchTally {
	tally, ok := account.minutes[at]
	if !ok {
		tally = &audioFetchTally{}

		account.minutes[at] = tally
	}

	return tally
}

// forget drops what is older than the spans the ledger counts over.
func (account *audioFetchAccount) forget(second, minute int64) {
	for at := range account.seconds {
		if at <= second-audioFetchMinuteSeconds {
			delete(account.seconds, at)
		}
	}

	for at := range account.minutes {
		if at <= minute-audioFetchDayMinutes {
			delete(account.minutes, at)
		}
	}
}

// taken is how many fetches the account holds in the last minute, the last hour, and the last
// day. It is read after forget, so everything still held is inside the day.
func (account *audioFetchAccount) taken(minute int64) (uint, uint, uint) {
	var inMinute, inHour, inDay uint

	for _, count := range account.seconds {
		inMinute += count
	}

	for at, tally := range account.minutes {
		inDay += tally.fetches

		if at > minute-audioFetchHourMinutes {
			inHour += tally.fetches
		}
	}

	return inMinute, inHour, inDay
}

// Take counts one fetch against an access code, or refuses it: the answer is whether the
// recording may be sent. A caller with no access code — the administrator, or anybody on a
// server that asks nobody for a code — is passed as access 0, is counted in the totals, and is
// never refused.
func (ledger *AudioFetchLedger) Take(accessID uint64, ident string, now time.Time) (AudioFetchRefusal, bool) {
	if ledger == nil {
		return AudioFetchRefusal{}, true
	}

	ledger.mutex.Lock()
	defer ledger.mutex.Unlock()

	second, minute := now.Unix(), now.Unix()/60

	account := ledger.account(accessID)

	account.ident = ident
	account.forget(second, minute)

	if accessID != 0 {
		inMinute, inHour, inDay := account.taken(minute)

		// The longest span is named when more than one limit is reached: it is the one that
		// keeps the account out the longest.
		reached := []struct {
			window AudioFetchWindow
			limit  uint
			taken  uint
		}{
			{AudioFetchWindowDay, ledger.limits.PerDay, inDay},
			{AudioFetchWindowHour, ledger.limits.PerHour, inHour},
			{AudioFetchWindowMinute, ledger.limits.PerMinute, inMinute},
		}

		refusal, refused := AudioFetchRefusal{}, false

		for _, span := range reached {
			if span.limit == 0 || span.taken < span.limit {
				account.refusing[span.window] = false

				continue
			}

			if !refused {
				refusal = AudioFetchRefusal{Ident: ident, Limit: span.limit, Window: span.window, Announce: !account.refusing[span.window]}
				refused = true
			}

			account.refusing[span.window] = true
		}

		if refused {
			account.minute(minute).refused++

			return refusal, false
		}
	}

	account.seconds[second]++
	account.minute(minute).fetches++

	return AudioFetchRefusal{}, true
}

// Sent adds what a fetch carried to its account, once the recording has left.
func (ledger *AudioFetchLedger) Sent(accessID uint64, bytes int64, now time.Time) {
	if ledger == nil || bytes <= 0 {
		return
	}

	ledger.mutex.Lock()
	defer ledger.mutex.Unlock()

	ledger.account(accessID).minute(now.Unix() / 60).bytes += bytes
}

// Stats is the last hour and the last day as the ledger holds them, with the access codes that
// took the most first. Callers with no access code are in the totals and not in the list.
func (ledger *AudioFetchLedger) Stats(now time.Time) AudioFetchStats {
	stats := AudioFetchStats{Busiest: []AudioFetchUsage{}}

	if ledger == nil {
		return stats
	}

	ledger.mutex.Lock()
	defer ledger.mutex.Unlock()

	second, minute := now.Unix(), now.Unix()/60

	for accessID, account := range ledger.accounts {
		account.forget(second, minute)

		if len(account.seconds) == 0 && len(account.minutes) == 0 {
			delete(ledger.accounts, accessID)

			continue
		}

		usage := AudioFetchUsage{Ident: account.ident}

		for at, tally := range account.minutes {
			usage.Fetches += tally.fetches
			usage.Bytes += tally.bytes

			stats.RefusedLastDay += tally.refused

			if at > minute-audioFetchHourMinutes {
				stats.LastHour += tally.fetches
			}
		}

		stats.LastDay += usage.Fetches

		if accessID == 0 || usage.Fetches == 0 {
			continue
		}

		usage.PeakHour = account.peakHour()

		stats.Busiest = append(stats.Busiest, usage)
	}

	sort.Slice(stats.Busiest, func(i, j int) bool {
		if stats.Busiest[i].Fetches != stats.Busiest[j].Fetches {
			return stats.Busiest[i].Fetches > stats.Busiest[j].Fetches
		}

		return stats.Busiest[i].Ident < stats.Busiest[j].Ident
	})

	if len(stats.Busiest) > audioFetchBusiest {
		stats.Busiest = stats.Busiest[:audioFetchBusiest]
	}

	return stats
}

// peakHour is the most the account took in any sixty minutes it still holds.
func (account *audioFetchAccount) peakHour() uint {
	at := make([]int64, 0, len(account.minutes))

	for minute := range account.minutes {
		at = append(at, minute)
	}

	sort.Slice(at, func(i, j int) bool { return at[i] < at[j] })

	var peak, sum uint

	oldest := 0

	for newest := range at {
		sum += account.minutes[at[newest]].fetches

		for at[oldest] <= at[newest]-audioFetchHourMinutes {
			sum -= account.minutes[at[oldest]].fetches
			oldest++
		}

		if sum > peak {
			peak = sum
		}
	}

	return peak
}

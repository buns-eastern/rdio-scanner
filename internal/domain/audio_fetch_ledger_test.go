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
	"testing"
	"time"
)

var ledgerStart = time.Date(2026, 12, 9, 20, 0, 0, 0, time.UTC)

// take asks the ledger for n fetches at one instant and reports how many it allowed.
func takeFetches(ledger *AudioFetchLedger, accessID uint64, ident string, at time.Time, n int) int {
	allowed := 0

	for i := 0; i < n; i++ {
		if _, ok := ledger.Take(accessID, ident, at); ok {
			allowed++
		}
	}

	return allowed
}

// A server starts with no limits, and a ledger with no limits refuses nothing.
func TestAudioFetchLedgerRefusesNothingWithoutLimits(t *testing.T) {
	ledger := NewAudioFetchLedger()

	if got := takeFetches(ledger, 7, "dispatch-desk", ledgerStart, 5000); got != 5000 {
		t.Errorf("a ledger with no limits allowed %d of 5000 fetches, want all of them", got)
	}
}

// The minute limit is the most one access code takes in any sixty seconds, and the next fetch is
// allowed once the oldest of them is a minute old.
func TestAudioFetchLedgerHoldsTheMinuteLimit(t *testing.T) {
	ledger := NewAudioFetchLedger()

	ledger.SetLimits(AudioFetchLimits{PerMinute: 3})

	if got := takeFetches(ledger, 7, "dispatch-desk", ledgerStart, 10); got != 3 {
		t.Fatalf("a limit of 3 in one minute allowed %d fetches at once, want 3", got)
	}

	if got := takeFetches(ledger, 7, "dispatch-desk", ledgerStart.Add(59*time.Second), 1); got != 0 {
		t.Errorf("a fetch 59 seconds later was allowed, want it refused: the three before it are inside the minute")
	}

	if got := takeFetches(ledger, 7, "dispatch-desk", ledgerStart.Add(60*time.Second), 10); got != 3 {
		t.Errorf("a minute later the ledger allowed %d fetches, want 3 again", got)
	}
}

// The hour limit counts across the minutes of the last hour.
func TestAudioFetchLedgerHoldsTheHourLimit(t *testing.T) {
	ledger := NewAudioFetchLedger()

	ledger.SetLimits(AudioFetchLimits{PerHour: 6})

	allowed := 0

	for minute := 0; minute < 20; minute++ {
		allowed += takeFetches(ledger, 7, "dispatch-desk", ledgerStart.Add(time.Duration(minute)*time.Minute), 1)
	}

	if allowed != 6 {
		t.Fatalf("a limit of 6 in one hour allowed %d fetches spread over 20 minutes, want 6", allowed)
	}

	if got := takeFetches(ledger, 7, "dispatch-desk", ledgerStart.Add(59*time.Minute), 1); got != 0 {
		t.Errorf("a fetch 59 minutes after the first was allowed, want it refused")
	}

	if got := takeFetches(ledger, 7, "dispatch-desk", ledgerStart.Add(60*time.Minute), 1); got != 1 {
		t.Errorf("a fetch an hour after the first was refused, want it allowed: the first is out of the hour")
	}
}

// The day limit is the ceiling: whatever the pace, one access code takes no more than this in
// twenty-four hours.
func TestAudioFetchLedgerHoldsTheDayLimit(t *testing.T) {
	ledger := NewAudioFetchLedger()

	ledger.SetLimits(AudioFetchLimits{PerDay: 50})

	allowed := 0

	for hour := 0; hour < 24; hour++ {
		allowed += takeFetches(ledger, 7, "dispatch-desk", ledgerStart.Add(time.Duration(hour)*time.Hour), 10)
	}

	if allowed != 50 {
		t.Fatalf("a limit of 50 in one day allowed %d fetches over 24 hours, want 50", allowed)
	}

	if got := takeFetches(ledger, 7, "dispatch-desk", ledgerStart.Add(24*time.Hour), 10); got != 10 {
		t.Errorf("a day after the first fetches the ledger allowed %d of 10, want all 10: the first ten are out of the day", got)
	}
}

// The count belongs to the access code: another code is not held back by it, and the same code
// is the same account whatever name it arrives under.
func TestAudioFetchLedgerCountsEachAccessCodeOnItsOwn(t *testing.T) {
	ledger := NewAudioFetchLedger()

	ledger.SetLimits(AudioFetchLimits{PerMinute: 2})

	if got := takeFetches(ledger, 7, "dispatch-desk", ledgerStart, 5); got != 2 {
		t.Fatalf("access 7 was allowed %d fetches, want 2", got)
	}

	if got := takeFetches(ledger, 8, "night-shift", ledgerStart, 5); got != 2 {
		t.Errorf("access 8 was allowed %d fetches, want 2 of its own", got)
	}

	if got := takeFetches(ledger, 7, "renamed", ledgerStart, 5); got != 0 {
		t.Errorf("access 7 under a new ident was allowed %d more fetches, want none", got)
	}
}

// A caller with no access code is never refused, whatever the limits.
func TestAudioFetchLedgerNeverRefusesACallerWithNoAccessCode(t *testing.T) {
	ledger := NewAudioFetchLedger()

	ledger.SetLimits(AudioFetchLimits{PerMinute: 1, PerHour: 1, PerDay: 1})

	if got := takeFetches(ledger, 0, "", ledgerStart, 25); got != 25 {
		t.Errorf("a caller with no access code was allowed %d of 25 fetches, want all of them", got)
	}
}

// A reached limit is announced once, by the request that found it, and again only after it has
// cleared and been reached again.
func TestAudioFetchLedgerAnnouncesAReachedLimitOnce(t *testing.T) {
	ledger := NewAudioFetchLedger()

	ledger.SetLimits(AudioFetchLimits{PerMinute: 2})

	takeFetches(ledger, 7, "dispatch-desk", ledgerStart, 2)

	first, ok := ledger.Take(7, "dispatch-desk", ledgerStart)
	if ok {
		t.Fatalf("the third fetch was allowed, want it refused")
	}

	if !first.Announce {
		t.Errorf("the request that found the limit reached was not announced")
	}

	if want := "ident dispatch-desk reached its limit of 2 fetches in one minute, and more fetches are refused until it clears"; first.LogMessage() != want {
		t.Errorf("the refusal reads %q, want %q", first.LogMessage(), want)
	}

	for i := 0; i < 20; i++ {
		again, ok := ledger.Take(7, "dispatch-desk", ledgerStart.Add(time.Duration(i)*time.Second))

		if ok || again.Announce {
			t.Fatalf("request %d after the limit was reached: allowed=%v announced=%v, want it refused and silent", i+1, ok, again.Announce)
		}
	}

	later := ledgerStart.Add(2 * time.Minute)

	takeFetches(ledger, 7, "dispatch-desk", later, 2)

	if second, ok := ledger.Take(7, "dispatch-desk", later); ok || !second.Announce {
		t.Errorf("the limit reached a second time: allowed=%v announced=%v, want it refused and announced again", ok, second.Announce)
	}
}

// When more than one limit is reached, the refusal names the longest span.
func TestAudioFetchLedgerNamesTheLongestSpanReached(t *testing.T) {
	ledger := NewAudioFetchLedger()

	ledger.SetLimits(AudioFetchLimits{PerMinute: 2, PerHour: 2, PerDay: 2})

	takeFetches(ledger, 7, "dispatch-desk", ledgerStart, 2)

	refusal, ok := ledger.Take(7, "dispatch-desk", ledgerStart)

	if ok || refusal.Window != AudioFetchWindowDay || refusal.Limit != 2 {
		t.Errorf("the refusal names %q with a limit of %d (allowed=%v), want one day and 2", refusal.Window, refusal.Limit, ok)
	}
}

// The figures the administrator's page shows: the last hour and day, what was refused, and the
// access codes that took the most, with the most any of them took in sixty minutes.
func TestAudioFetchLedgerReportsWhatItHolds(t *testing.T) {
	ledger := NewAudioFetchLedger()

	ledger.SetLimits(AudioFetchLimits{PerMinute: 100})

	// access 7: 100 fetches five hours ago in one burst, then 30 more now.
	early := ledgerStart.Add(-5 * time.Hour)

	takeFetches(ledger, 7, "dispatch-desk", early, 150)

	ledger.Sent(7, 4096, early)

	takeFetches(ledger, 7, "dispatch-desk", ledgerStart, 30)

	ledger.Sent(7, 1024, ledgerStart)

	// access 8: 40 fetches now. No access code: 5 fetches now.
	takeFetches(ledger, 8, "night-shift", ledgerStart, 40)
	takeFetches(ledger, 0, "", ledgerStart, 5)

	stats := ledger.Stats(ledgerStart)

	if stats.LastHour != 75 {
		t.Errorf("LastHour = %d, want 75: 30 and 40 under access codes and 5 without one", stats.LastHour)
	}

	if stats.LastDay != 175 {
		t.Errorf("LastDay = %d, want 175", stats.LastDay)
	}

	if stats.RefusedLastDay != 50 {
		t.Errorf("RefusedLastDay = %d, want 50: the burst of 150 ran into the limit of 100", stats.RefusedLastDay)
	}

	if len(stats.Busiest) != 2 {
		t.Fatalf("Busiest names %d access codes, want 2: a caller with no access code is not one", len(stats.Busiest))
	}

	if got, want := stats.Busiest[0], (AudioFetchUsage{Ident: "dispatch-desk", Fetches: 130, PeakHour: 100, Bytes: 5120}); got != want {
		t.Errorf("the busiest access code is %+v, want %+v", got, want)
	}

	if got, want := stats.Busiest[1], (AudioFetchUsage{Ident: "night-shift", Fetches: 40, PeakHour: 40}); got != want {
		t.Errorf("the second access code is %+v, want %+v", got, want)
	}

	// A day and a minute later nothing is left to report, and the accounts are let go.
	empty := ledger.Stats(ledgerStart.Add(24*time.Hour + time.Minute))

	if empty.LastHour != 0 || empty.LastDay != 0 || empty.RefusedLastDay != 0 || len(empty.Busiest) != 0 {
		t.Errorf("a day later the ledger reports %+v, want nothing", empty)
	}

	if len(ledger.accounts) != 0 {
		t.Errorf("a day later the ledger still holds %d accounts, want none", len(ledger.accounts))
	}
}

// The busiest list is the ten access codes that took the most.
func TestAudioFetchLedgerNamesTheTenBusiest(t *testing.T) {
	ledger := NewAudioFetchLedger()

	for id := uint64(1); id <= 15; id++ {
		takeFetches(ledger, id, "listener", ledgerStart, int(id))
	}

	stats := ledger.Stats(ledgerStart)

	if len(stats.Busiest) != 10 || stats.Busiest[0].Fetches != 15 || stats.Busiest[9].Fetches != 6 {
		t.Errorf("Busiest = %+v, want the ten that took the most, from 15 down to 6", stats.Busiest)
	}
}

// A surface built without a ledger refuses nothing and counts nothing.
func TestANilAudioFetchLedgerIsNoLedger(t *testing.T) {
	var ledger *AudioFetchLedger

	if _, ok := ledger.Take(7, "dispatch-desk", ledgerStart); !ok {
		t.Errorf("a nil ledger refused a fetch")
	}

	ledger.Sent(7, 1024, ledgerStart)
	ledger.SetLimits(AudioFetchLimits{PerMinute: 1})

	if got := ledger.Limits(); got != (AudioFetchLimits{}) {
		t.Errorf("a nil ledger has limits %+v, want none", got)
	}

	if got := ledger.Stats(ledgerStart); got.LastDay != 0 || got.Busiest == nil {
		t.Errorf("a nil ledger reports %+v, want nothing and an empty list", got)
	}
}

// A limit is never read as more than the largest a limit can be.
func TestAudioFetchLimitsAreClamped(t *testing.T) {
	ledger := NewAudioFetchLedger()

	ledger.SetLimits(AudioFetchLimits{PerMinute: MaxAudioFetchLimit + 1, PerHour: 5})

	if got, want := ledger.Limits(), (AudioFetchLimits{PerMinute: MaxAudioFetchLimit, PerHour: 5}); got != want {
		t.Errorf("Limits() = %+v, want %+v", got, want)
	}
}

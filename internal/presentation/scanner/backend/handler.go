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
	"encoding/base64"
	"fmt"
	"net/http"
	"strconv"

	"github.com/gorilla/websocket"

	"rdio-scanner/internal/application"
	"rdio-scanner/internal/application/ports"
	"rdio-scanner/internal/domain"
	"rdio-scanner/internal/presentation/common/dto"
	"rdio-scanner/internal/presentation/common/httpaddr"
)

// Deps are the use cases the listener endpoint answers each command with, and the things it needs in
// order to reach a listener at all.
type Deps struct {
	// Access decides whether a listener may hold an access code, and sends that listener its
	// configuration when it may.
	Access *application.AuthenticateAccessHandler

	// Call reads one recorded call in full, audio included.
	Call *application.GetCallQueryHandler

	// Config reads the configuration the server is running with.
	Config *application.GetConfigHandler

	// Gate decides whether a session may send a command at all, or is still being asked for its access
	// code.
	Gate *application.AccessGate

	// Hub is the set of listener sessions this endpoint answers.
	Hub *Hub

	// Livefeed stores a listener's live-watch selection and answers it.
	Livefeed *application.SetLivefeedHandler

	// Logs is where the endpoint files what it decided about a connection, including
	// the connections it would not take over.
	Logs ports.LogRepository

	// Clock is the server's one clock, which is what every entry this endpoint writes is stamped with.
	Clock ports.Clock

	// Search reads one page of the call history.
	Search *application.SearchCallsQueryHandler

	// Settings answers what the server requires of listeners right now, which is the same answer the
	// hub is given: one configuration, asked at the moment of the question.
	Settings ServerSettings

	// Version is the version the server reports about itself.
	Version string

	// Trusted is the proxy list the operator named: the connections whose forwarding header the endpoint
	// honors when it names a listener — the same list the access warnings are keyed on.
	Trusted *httpaddr.Trusted

	// Fetches counts the recordings each access code takes out of the call history, and refuses the
	// ones over the limits the operator set. It is the same ledger the call history's HTTP surface
	// counts in, so the two ways in share one account. Nil counts nothing and refuses nothing.
	Fetches *domain.AudioFetchLedger
}

// Handler is the listener endpoint: it takes over an upgraded connection, hands each
// arriving frame to the use case that answers that command, and has nothing to do
// with the connection afterwards.
type Handler struct {
	access   *application.AuthenticateAccessHandler
	call     *application.GetCallQueryHandler
	clock    ports.Clock
	config   *application.GetConfigHandler
	gate     *application.AccessGate
	hub      *Hub
	livefeed *application.SetLivefeedHandler
	logs     ports.LogRepository
	search   *application.SearchCallsQueryHandler
	settings ServerSettings
	version  string
	trusted  *httpaddr.Trusted
	fetches  *domain.AudioFetchLedger
}

var _ http.Handler = (*Handler)(nil)

// NewHandler builds the endpoint from the use cases it answers with.
func NewHandler(deps Deps) *Handler {
	return &Handler{
		access:   deps.Access,
		call:     deps.Call,
		clock:    deps.Clock,
		config:   deps.Config,
		gate:     deps.Gate,
		hub:      deps.Hub,
		livefeed: deps.Livefeed,
		logs:     deps.Logs,
		search:   deps.Search,
		settings: deps.Settings,
		version:  deps.Version,
		trusted:  deps.Trusted,
		fetches:  deps.Fetches,
	}
}

// ServeHTTP takes over one listener connection. Any path answers a websocket request,
// and the origin check lets through a connection that names no origin and a browser
// only from the address the page was served from. The hub holds the connection from
// here on, and this handler is called back for each frame that arrives.
func (handler *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	upgrader := websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		handler.logf(domain.LogLevelWarn, "a listener connection was refused: %v", err)

		return
	}

	handler.hub.Attach(conn, httpaddr.Address(r, handler.trusted), handler.dispatch)
}

// logf files one decision this endpoint made about a connection, so a connection that
// never became a listener leaves the same kind of trace as one that did.
func (handler *Handler) logf(level string, format string, args ...any) {
	if handler.logs == nil {
		return
	}

	// A connection that was refused belongs to no session and to no request that is still being answered,
	// so the entry is not cancelled when the request that produced it ends.
	handler.logs.AppendLog(context.Background(), domain.LogEntry{
		DateTime: handler.clock.Now(),
		Level:    level,
		Source:   domain.LogSourceLivefeed,
		Message:  fmt.Sprintf(format, args...),
	})
}

// dispatch decides which use case answers one frame, and hands a failure back to the
// hub, which files it and carries on. The version report is answered before the
// access gate and everything else is gated, including an unknown command.
func (handler *Handler) dispatch(ctx context.Context, clientID string, frame Message) error {
	if frame.Command == CommandVersion {
		handler.hub.SendVersion(clientID, handler.version)

		return nil
	}

	gated, err := handler.gate.RequiresAccessCode(ctx, clientID)
	if err != nil {
		return err
	}

	if gated && frame.Command != CommandAccessCode {
		handler.hub.RequestAccessCode(clientID)

		return nil
	}

	switch frame.Command {
	case CommandAccessCode:
		return handler.authenticate(ctx, clientID, frame)

	case CommandCall:
		return handler.fetchCall(ctx, clientID, frame)

	case CommandCallList:
		return handler.searchCalls(ctx, clientID, frame)

	case CommandConfig:
		return handler.sendConfig(ctx, clientID)

	case CommandLivefeedMap:
		return handler.setLivefeed(ctx, clientID, frame)
	}

	// A command the server has no use for is answered with nothing, and is not a
	// failure: the native applications send commands this server does not act on.
	return nil
}

// authenticate hands the access code a listener presented to the use case that decides
// about it. An undecodable code is reported to the console and spends none of the
// attempts this session is allowed. Every reply the listener gets is the use case's
// own.
func (handler *Handler) authenticate(ctx context.Context, clientID string, frame Message) error {
	code, ok := frame.Payload.(string)
	if !ok {
		return nil
	}

	decoded, err := base64.StdEncoding.DecodeString(code)
	if err != nil {
		return fmt.Errorf("controller.processmessage.commandpin: %v", err)
	}

	_, err = handler.access.Handle(ctx, application.AuthenticateAccessCommand{
		ClientID: clientID,
		Code:     string(decoded),
	})

	return err
}

// fetchCall answers a listener's request for one recorded call: the identifier arrives
// as a number or as text, a non-number is reported rather than treated as a missing
// call, the flag is echoed unchanged, and a call the listener's access does not name
// is answered with nothing at all.
func (handler *Handler) fetchCall(ctx context.Context, clientID string, frame Message) error {
	var id uint64

	switch v := frame.Payload.(type) {
	case float64:
		id = uint64(v)

	case string:
		n, err := strconv.Atoi(v)
		if err != nil {
			return err
		}

		id = uint64(n)
	}

	// The fetch is counted against the listener's access code before the recording is read: a
	// fetch over a limit costs the server nothing, and is not answered.
	account, allowed := handler.takeFetch(clientID)
	if !allowed {
		return nil
	}

	call, err := handler.call.Handle(ctx, application.GetCallByIdQuery{ID: id})
	if err != nil {
		return err
	}

	if handler.settings.Settings().Restricted {
		access, ok := handler.hub.AccessOf(clientID)
		if !ok || !access.Grants(call) {
			return nil
		}
	}

	handler.hub.Send(clientID, Message{
		Command: CommandCall,
		Payload: dto.CallPayload{Call: call},
		Flag:    frame.Flag,
	})

	if handler.fetches != nil {
		handler.fetches.Sent(account, int64(len(call.Audio)), handler.clock.Now())
	}

	handler.logFetch(clientID, call, frame.Flag)

	return nil
}

// takeFetch counts one fetch against the access code a listener unlocked, and answers the
// account it was counted in and whether the recording may be sent. A listener on a server that
// asks nobody for a code has no account and is never refused. The request that finds a limit
// reached files the entry about it; the ones refused after it file nothing.
func (handler *Handler) takeFetch(clientID string) (uint64, bool) {
	if handler.fetches == nil {
		return 0, true
	}

	account, ident := uint64(0), ""

	if access, ok := handler.hub.AccessOf(clientID); ok {
		account, ident = access.ID, access.Ident
	}

	refusal, allowed := handler.fetches.Take(account, ident, handler.clock.Now())
	if allowed {
		return account, true
	}

	if refusal.Announce && handler.logs != nil {
		handler.logs.AppendLog(context.Background(), domain.LogEntry{
			DateTime: handler.clock.Now(),
			Level:    domain.LogLevelWarn,
			Source:   domain.LogSourceAudio,
			Message:  refusal.LogMessage(),
		})
	}

	return account, false
}

// logFetch files one recording a listener took out of the call history: the call, how much was
// sent, the address, and the access code. It is filed under its own part of the log view, apart
// from the joins and departures, so that a history being pulled in bulk is found by one filter.
// A call pushed to a listener as it is recorded never comes through here.
func (handler *Handler) logFetch(clientID string, call domain.Call, flag any) {
	if handler.logs == nil {
		return
	}

	fetch := domain.AudioFetch{
		CallID:  call.ID,
		Bytes:   int64(len(call.Audio)),
		Address: handler.hub.RemoteAddrOf(clientID),
		Path:    domain.AudioFetchLiveConnection,
	}

	if access, ok := handler.hub.AccessOf(clientID); ok {
		fetch.Ident = access.Ident
	}

	if purpose, ok := flag.(string); ok {
		fetch.Purpose = purpose
	}

	// The fetch has been answered already, so the entry belongs to no request that is still being
	// answered and is not cancelled when the frame that asked for it is done with.
	handler.logs.AppendLog(context.Background(), domain.LogEntry{
		DateTime: handler.clock.Now(),
		Level:    domain.LogLevelInfo,
		Source:   domain.LogSourceAudio,
		Message:  fetch.LogMessage(),
	})
}

// searchCalls answers a listener's history request with the page and with the criteria
// echoed from the frame as it arrived, not from the search the query ran.
func (handler *Handler) searchCalls(ctx context.Context, clientID string, frame Message) error {
	criteria, ok := frame.Payload.(map[string]any)
	if !ok {
		return nil
	}

	access, _ := handler.hub.AccessOf(clientID)

	page, err := handler.search.Handle(ctx, application.SearchCallsQuery{
		Criteria: domain.ParseCallSearch(criteria),
		Scope:    access.Scope,
	})
	if err != nil {
		return fmt.Errorf("controller.processmessage.commandlistcall: %v", err)
	}

	handler.hub.Send(clientID, Message{
		Command: CommandCallList,
		Payload: dto.CallSearchPagePayload{Criteria: criteria, Page: page},
	})

	return nil
}

// sendConfig answers a listener's request for the configuration with the configuration that listener is
// allowed to see.
func (handler *Handler) sendConfig(ctx context.Context, clientID string) error {
	configuration, err := handler.config.Handle(ctx, application.GetConfigQuery{})
	if err != nil {
		return err
	}

	handler.hub.SendConfig(clientID, ports.ConfigSnapshot{
		Groups:  configuration.Groups,
		Options: configuration.Options,
		Systems: configuration.Systems,
		Tags:    configuration.Tags,
	})

	return nil
}

// setLivefeed stores a listener's live-watch selection on its session. The acknowledgement — whether
// anything is now switched on — is the use case's own.
func (handler *Handler) setLivefeed(ctx context.Context, clientID string, frame Message) error {
	_, err := handler.livefeed.Handle(ctx, application.SetLivefeedCommand{
		ClientID: clientID,
		Livefeed: domain.ParseLivefeed(frame.Payload),
	})

	return err
}

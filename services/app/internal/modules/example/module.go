// Package example is the copy-me module template: a complete DDD hexagon
// with a transactional outbox behind a REST adapter. To start a real module,
// copy this directory, rename the aggregate, and register the new module in
// bootstrap.
package example

import (
	"net/http"

	"github.com/rs/zerolog"

	examplehttp "github.com/developernajib/lynk-rest/services/app/internal/modules/example/adapter/http"
	"github.com/developernajib/lynk-rest/services/app/internal/modules/example/application"
	"github.com/developernajib/lynk-rest/services/app/internal/modules/example/infrastructure"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/clock"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/mysql"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/nats"
)

// Dependencies is everything the module needs from the platform.
type Dependencies struct {
	Pools *mysql.Pools
	Bus   *nats.Connection
	Log   zerolog.Logger
	// Access is the ABAC engine adapted onto this module's port.
	Access examplehttp.AccessChecker
}

// Module is the assembled example module.
type Module struct {
	handler *examplehttp.Handler
	relay   *infrastructure.OutboxRelay
}

// New assembles the module's composition root.
func New(deps Dependencies) *Module {
	notes := infrastructure.NewNoteRepository(deps.Pools)
	events := infrastructure.NewOutboxPublisher(deps.Pools)
	uow := mysql.NewTxManager(deps.Pools.Write)
	systemClock := clock.System{}

	handler := examplehttp.NewHandler(
		application.NewCreateNote(notes, events, uow, systemClock),
		application.NewGetNote(notes),
		application.NewUpdateNote(notes, events, uow, systemClock),
		application.NewListNotes(notes),
		deps.Access,
	)

	return &Module{
		handler: handler,
		relay:   infrastructure.NewOutboxRelay(uow, deps.Bus, deps.Log),
	}
}

// Routes mounts the module's REST endpoints; called by bootstrap.
func (m *Module) Routes(mux *http.ServeMux) {
	m.handler.Routes(mux)
}

// Relay returns the outbox relay; the worker process runs it.
func (m *Module) Relay() *infrastructure.OutboxRelay {
	return m.relay
}

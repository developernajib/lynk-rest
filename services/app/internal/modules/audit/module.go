package audit

import (
	"net/http"

	"github.com/rs/zerolog"

	"github.com/developernajib/lynk-rest/services/app/internal/platform/mysql"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/nats"
)

// Dependencies is everything the module needs from the platform.
type Dependencies struct {
	Pools *mysql.Pools
	Bus   *nats.Connection
	Log   zerolog.Logger
	// Stream names the JetStream stream to consume; the owner declares it.
	Stream string
}

// Module is the assembled audit module.
type Module struct {
	handler  *handler
	consumer *Consumer
}

// New assembles the module.
func New(deps Dependencies) *Module {
	return &Module{
		handler:  &handler{pools: deps.Pools},
		consumer: NewConsumer(deps.Pools, deps.Bus, deps.Log, deps.Stream),
	}
}

// Routes mounts the module's REST endpoints.
func (m *Module) Routes(mux *http.ServeMux) {
	m.handler.Routes(mux)
}

// Runner returns the ledger consumer; the worker runs it.
func (m *Module) Runner() *Consumer {
	return m.consumer
}

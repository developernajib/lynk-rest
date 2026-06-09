// Package authz is the ABAC decision engine: policies live in the database
// as CEL expressions over subject/resource/action attributes, are compiled
// once and cached in-process, and evaluate deny-by-default with
// deny-overrides. An engine-style module: no hexagon layering.
package authz

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/cel-go/cel"
	"github.com/rs/zerolog"

	db "github.com/developernajib/lynk-rest/services/app/internal/gen/db"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/mysql"
	"github.com/developernajib/lynk-rest/services/app/internal/platform/safe"
)

// cacheTTL bounds policy staleness across instances.
const cacheTTL = 60 * time.Second

// Subject is the caller's attributes, always taken from the verified
// principal, never from the request. ID is the principal's user id as a
// string so CEL expressions compare it directly against resource attributes.
type Subject struct {
	ID        string
	Role      string
	TokenType string
}

// Decision is a verdict plus the policy that produced it ("" = default deny).
type Decision struct {
	Allowed   bool
	DecidedBy string
}

type compiledPolicy struct {
	name         string
	effect       string
	resourceType string
	action       string
	program      cel.Program
}

// Checker evaluates access decisions against the compiled policy cache.
type Checker struct {
	pools *mysql.Pools
	log   zerolog.Logger
	env   *cel.Env

	mu         sync.RWMutex
	policies   []compiledPolicy
	loadedAt   atomic.Int64
	refreshing atomic.Bool
}

// NewChecker builds the engine and its CEL environment. A policy referencing
// anything beyond these four variables fails compilation at upsert time.
func NewChecker(pools *mysql.Pools, log zerolog.Logger) (*Checker, error) {
	env, err := cel.NewEnv(
		cel.Variable("subject", cel.MapType(cel.StringType, cel.StringType)),
		cel.Variable("resource", cel.MapType(cel.StringType, cel.StringType)),
		cel.Variable("action", cel.StringType),
		cel.Variable("resource_type", cel.StringType),
	)
	if err != nil {
		return nil, fmt.Errorf("authz: build cel env: %w", err)
	}
	return &Checker{pools: pools, log: log, env: env}, nil
}

// Compile validates an expression; used by the admin API so an unparseable
// policy can never be saved.
func (c *Checker) Compile(expression string) (cel.Program, error) {
	ast, issues := c.env.Compile(expression)
	if issues != nil && issues.Err() != nil {
		return nil, fmt.Errorf("authz: compile expression: %w", issues.Err())
	}
	program, err := c.env.Program(ast)
	if err != nil {
		return nil, fmt.Errorf("authz: build program: %w", err)
	}
	return program, nil
}

// Refresh reloads and recompiles enabled policies. A row whose expression no
// longer compiles is skipped with a log instead of poisoning the whole set.
func (c *Checker) Refresh(ctx context.Context) error {
	rows, err := db.New(c.pools.Write).ListEnabledPolicies(ctx)
	if err != nil {
		return fmt.Errorf("authz: load policies: %w", err)
	}

	compiled := make([]compiledPolicy, 0, len(rows))
	for _, row := range rows {
		program, err := c.Compile(row.Expression)
		if err != nil {
			c.log.Error().Err(err).Str("policy", row.Name).Msg("authz: skipping uncompilable policy")
			continue
		}
		compiled = append(compiled, compiledPolicy{
			name:         row.Name,
			effect:       row.Effect,
			resourceType: row.ResourceType,
			action:       row.Action,
			program:      program,
		})
	}

	c.mu.Lock()
	c.policies = compiled
	c.mu.Unlock()
	c.loadedAt.Store(time.Now().UnixMilli())
	return nil
}

// Decide evaluates the policy set: any matching deny wins, otherwise the
// first matching allow wins, otherwise deny. An evaluation error makes that
// policy NOT match, which is always the deny-safe direction.
func (c *Checker) Decide(ctx context.Context, subject Subject, resourceType, action string, resource map[string]string) Decision {
	c.maybeRefresh(ctx)

	if resource == nil {
		resource = map[string]string{}
	}
	vars := map[string]any{
		"subject": map[string]string{
			"id":         subject.ID,
			"role":       subject.Role,
			"token_type": subject.TokenType,
		},
		"resource":      resource,
		"action":        action,
		"resource_type": resourceType,
	}

	c.mu.RLock()
	defer c.mu.RUnlock()

	var allowedBy string
	for _, p := range c.policies {
		if !matches(p.resourceType, resourceType) || !matches(p.action, action) {
			continue
		}
		out, _, err := p.program.Eval(vars)
		if err != nil {
			continue
		}
		if truth, ok := out.Value().(bool); !ok || !truth {
			continue
		}
		if p.effect == "deny" {
			return Decision{Allowed: false, DecidedBy: p.name}
		}
		if allowedBy == "" {
			allowedBy = p.name
		}
	}

	if allowedBy != "" {
		return Decision{Allowed: true, DecidedBy: allowedBy}
	}
	return Decision{}
}

// maybeRefresh kicks ONE background reload when the cache has gone stale;
// decisions never block on the database.
func (c *Checker) maybeRefresh(ctx context.Context) {
	if time.Since(time.UnixMilli(c.loadedAt.Load())) < cacheTTL {
		return
	}
	if !c.refreshing.CompareAndSwap(false, true) {
		return
	}
	safe.GoCtx(context.WithoutCancel(ctx), c.log, "authz-refresh", func(ctx context.Context) error {
		defer c.refreshing.Store(false)
		return c.Refresh(ctx)
	})
}

func matches(pattern, value string) bool {
	return pattern == "*" || pattern == value
}

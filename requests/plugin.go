package requests

import (
	"context"
	"fmt"
	"github.com/the-loon-clan/loon-plugins/pluginapi"

	"github.com/the-loon-clan/loon/core"
)

func init() {
	core.RegisterPlugin("requests", func() core.Plugin { return &Plugin{} })
}

// Plugin is the core.Plugin lifecycle wrapper. Provision consumes the Deps
// installed by the host's SetDeps call plus the Core services, and registers
// the board's historical routes; there is no background work, so Start/Stop
// are no-ops.
type Plugin struct {
	handlers *Handlers
	// process is the kind captured at Provision. Start needs it because the
	// sweep must run in exactly one place: a web and a worker both running it
	// would shelve the same rows twice and log two different counts for one
	// day's work.
	process string
	sweeper *backlogSweeper
}

func (p *Plugin) Metadata() core.Metadata {
	return core.Metadata{
		Name:        "requests",
		Version:     "1.0.0",
		Description: "Community request board — filing, votes, points boosts, torrent scraping, fulfilment lifecycle.",
		// The board is web AND worker: the pages plus the daily backlog
		// sweep. This was empty, which loon reads as web-only, so Boot
		// skipped the plugin entirely on the worker — the sweep job
		// registered (package init runs everywhere) and showed as idle on
		// /admin/jobs, but nothing ever built it a trigger, so every attempt
		// to run it came back "remote" and no process picked it up.
		//
		// A job that registers without being provisioned is the worst of both:
		// it is visible, it looks scheduled, and it does nothing.
		Processes: []string{"web", "worker"},
	}
}

// fxCore is the Core, kept for the name widget the templates draw members'
// names with (views.go). Package level because the FuncMap is bound once and
// reads it at RENDER, so a nil before Provision is fine: the widget then draws
// a correct, member-coloured chip without the host's role and effect.
var fxCore *core.Core

func (p *Plugin) Provision(c *core.Core) error {
	fxCore = c
	// The stylesheet these pages used to carry inline. See stylesheet.go.
	pluginapi.RegisterStylesheet(c, "requests", requestsCSS)
	p.process = c.Process
	// The sweep is worker work and is built even in a headless worker, which
	// has no routes at all — hence before the web gate below.
	if c.Process == "worker" || c.Process == "all" {
		if jobDeps.ok() {
			p.sweeper = newBacklogSweeper(*jobDeps)
		}
	}
	if c.Process != "web" && c.Process != "all" {
		return nil
	}
	if !deps.ok() {
		return fmt.Errorf("requests: SetDeps was not called with a full Deps before core.Boot — wire it in the host's composition root (stores + chrome + vocabulary; Prowlarr/Torznab/RefreshAnime/ExistingReleases/ResolveAnimeTitle are the only optionals)")
	}
	if err := parseTemplates(); err != nil {
		return err
	}
	p.handlers = &Handlers{deps: *deps, points: c.Points, errs: c.Errors}

	engine := c.Router.Engine()
	if engine == nil {
		return fmt.Errorf("requests: Core.Router.Engine() is nil")
	}

	// The board, under Base. See paths.go for why it is versioned; the
	// host's page-policy table needs a rule for each of these prefixes, and
	// page-audit -check fails until it has one.
	g := engine.Group(Base)
	g.Use(c.Auth.Authenticate()...)
	g.GET("/requests", p.handlers.RequestsPage)
	g.GET("/request/:id", p.handlers.RequestDetail)
	g.POST("/requests", p.handlers.CreateRequest)
	g.POST("/requests/:id/edit", p.handlers.EditRequest)
	g.POST("/requests/:id/delete", p.handlers.DeleteRequest)
	g.POST("/requests/bulk-delete", p.handlers.BulkDeleteRequests)
	g.POST("/requests/:id/fulfill", p.handlers.FulfillRequest)
	g.POST("/requests/:id/retry", p.handlers.RetryRequest)
	g.POST("/requests/:id/unpark", p.handlers.UnparkRequest)
	g.POST("/requests/:id/requeue", p.handlers.RequeueRequest)
	g.POST("/requests/:id/vote", p.handlers.VoteRequest)
	g.POST("/requests/:id/boost", p.handlers.BoostRequest)
	g.GET("/requests/scrape", p.handlers.ScrapeNyaa)
	g.GET("/requests/search", p.handlers.SearchTorrents)
	g.GET("/requests/lookup", p.handlers.LookupAnime)
	g.GET("/requests/existing", p.handlers.ExistingReleases)

	// The pre-v2 paths. Every one redirects to its v2 twin — pages with a
	// 302 that drops ?title=, everything else with a 307 that keeps the
	// method and body — so nothing is ever served at a legacy URL. Listed
	// out rather than looped so page-audit can read each path.
	legacy := engine.Group(LegacyBase)
	legacy.Use(c.Auth.Authenticate()...)
	legacy.GET("/requests", legacyPageRedirect)
	legacy.GET("/request/:id", legacyPageRedirect)
	legacy.POST("/requests", legacyMethodRedirect)
	legacy.POST("/requests/:id/edit", legacyMethodRedirect)
	legacy.POST("/requests/:id/delete", legacyMethodRedirect)
	legacy.POST("/requests/bulk-delete", legacyMethodRedirect)
	legacy.POST("/requests/:id/fulfill", legacyMethodRedirect)
	legacy.POST("/requests/:id/retry", legacyMethodRedirect)
	legacy.POST("/requests/:id/unpark", legacyMethodRedirect)
	legacy.POST("/requests/:id/requeue", legacyMethodRedirect)
	legacy.POST("/requests/:id/vote", legacyMethodRedirect)
	legacy.POST("/requests/:id/boost", legacyMethodRedirect)
	legacy.GET("/requests/scrape", legacyMethodRedirect)
	legacy.GET("/requests/search", legacyMethodRedirect)
	legacy.GET("/requests/lookup", legacyMethodRedirect)
	legacy.GET("/requests/existing", legacyMethodRedirect)
	// The calendar page's torrent search shares the board's search
	// backends but was never a request page, so it did not move.
	legacy.GET("/calendar/search", p.handlers.SearchNekoBT)

	return nil
}

func (p *Plugin) Start(ctx context.Context) error {
	if p.sweeper != nil {
		p.sweeper.start(ctx)
	}
	return nil
}

// Stop is a no-op: the sweep's loop derives from Start's context, so cancelling
// it is what stops the goroutine.
func (p *Plugin) Stop(ctx context.Context) error { return nil }

var _ core.Plugin = (*Plugin)(nil)

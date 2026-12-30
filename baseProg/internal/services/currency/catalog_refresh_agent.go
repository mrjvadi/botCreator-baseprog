package currency

import (
	"context"
	"log"
	"time"
)

// catalogRefreshAgent periodically reloads the symbol catalog from Redis
// and swaps it into the live index — the same refresh symbol_crud.go's
// write handlers already do synchronously right after a local
// create/update/delete, just on a timer too, so a change made by another
// process (a future second cmd/server replica, or a direct Redis edit)
// is picked up here without needing its own notification mechanism.
type catalogRefreshAgent struct {
	svc *Service
}

func (a *catalogRefreshAgent) Name() string { return "catalog-refresh" }

// 60s: cheap enough (one SMEMBERS + one MGET) to run this often, and
// frequent enough that an operator making a change from the admin panel
// doesn't wonder for minutes whether a second process saw it — though in
// the common case they'll never notice this timer at all, since the
// write path itself already refreshes synchronously before replying.
func (a *catalogRefreshAgent) Interval() time.Duration { return 60 * time.Second }

func (a *catalogRefreshAgent) Run(ctx context.Context) error {
	if err := a.svc.refreshCatalog(ctx); err != nil {
		log.Printf("currency: catalog-refresh: %v", err)
		return nil // non-fatal: keep serving whatever the index already had
	}
	return nil
}

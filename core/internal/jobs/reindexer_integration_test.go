//go:build integration

package jobs

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"github.com/Niboor/notekeeper/core/internal/store"
	"github.com/Niboor/notekeeper/core/internal/testdb"
)

// logCapture keeps what River logs, at every level.
type logCapture struct {
	mu   sync.Mutex
	recs []slog.Record
}

func (c *logCapture) Enabled(context.Context, slog.Level) bool { return true }
func (c *logCapture) WithAttrs([]slog.Attr) slog.Handler       { return c }
func (c *logCapture) WithGroup(string) slog.Handler            { return c }
func (c *logCapture) Handle(_ context.Context, r slog.Record) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.recs = append(c.recs, r.Clone())
	return nil
}

// reindexer returns the problems the reindexer logged, and whether it finished a run.
func (c *logCapture) reindexer() (problems []string, ran bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, r := range c.recs {
		if !strings.Contains(r.Message, "Reindexer") {
			continue
		}
		ran = ran || strings.Contains(r.Message, "Ran successfully") // logged at the end of every run, whatever went wrong in it
		if r.Level >= slog.LevelWarn {
			line := r.Message
			r.Attrs(func(a slog.Attr) bool { line += " " + a.String(); return true })
			problems = append(problems, line)
		}
	}
	return problems, ran
}

// River's nightly reindex needs the owner of the tables, which the runtime role is not (SEC-OPS-5), so it
// must find nothing to do instead of failing on every index every night. Here it runs every second, as the
// runtime role, next to the periodic jobs, which must still work.
func TestMaintenanceRunsCleanlyAsTheRuntimeRole(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	d := testdb.New(t)
	logs := &logCapture{}
	cfg := config(Deps{Store: store.New(d.App), Log: slog.New(logs)})
	cfg.ReindexerSchedule = river.PeriodicInterval(time.Second)
	client, err := river.NewClient(riverpgxv5.New(d.App), cfg)
	if err != nil {
		t.Fatal(err)
	}
	events, cancelSub := client.Subscribe(river.EventKindJobCompleted)
	defer cancelSub()
	if err := client.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Stop(context.Background()) }()

	select { // the daily purge also runs at the start
	case ev := <-events:
		if ev.Job.Kind != "purge" {
			t.Errorf("first periodic job: %s, want purge", ev.Job.Kind)
		}
	case <-ctx.Done():
		t.Fatal("no periodic job was worked")
	}
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		problems, ran := logs.reindexer()
		if ran {
			if len(problems) > 0 {
				t.Fatalf("the reindexer logged %d problems:\n%s", len(problems), strings.Join(problems, "\n"))
			}
			return
		}
		select {
		case <-tick.C:
		case <-ctx.Done():
			t.Fatal("the reindexer did not run (or River words its log differently now)")
		}
	}
}

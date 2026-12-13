package tests

import (
	"testing"
	"time"

	"on-demand-gaming/bot/internal/state"
)

func TestWhitelistSurvivesABotRestart(t *testing.T) {
	dir := t.TempDir()

	added, err := state.New(dir).AddUser("222222222222222222")
	if err != nil || !added {
		t.Fatalf("first add: added=%v err=%v", added, err)
	}

	restarted := state.New(dir)
	ids, err := restarted.Whitelist()
	if err != nil || len(ids) != 1 || ids[0] != "222222222222222222" {
		t.Fatalf("whitelist after restart = %q, err = %v", ids, err)
	}
	if added, _ := restarted.AddUser("222222222222222222"); added {
		t.Fatal("adding the same user twice should report that nothing changed")
	}
}

func TestSessionCanBeClearedWhetherOrNotOneExists(t *testing.T) {
	store := state.New(t.TempDir())
	if err := store.ClearSession(); err != nil {
		t.Fatalf("clearing with no session: %v", err)
	}

	started := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	store.SaveSession(state.Session{Game: "kenshi", Launcher: "333333333333333333", Started: started})
	rec, err := store.LoadSession()
	if err != nil || rec == nil || rec.Game != "kenshi" || !rec.Started.Equal(started) {
		t.Fatalf("loaded session = %+v, err = %v", rec, err)
	}

	store.ClearSession()
	if rec, _ := store.LoadSession(); rec != nil {
		t.Fatalf("session after clearing = %+v", rec)
	}
}

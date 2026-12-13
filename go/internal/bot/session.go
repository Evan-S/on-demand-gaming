package bot

import (
	"fmt"
	"log"
	"time"

	"on-demand-gaming/bot/internal/pulumi"
	"on-demand-gaming/bot/internal/state"
)

func (s *service) clearSession() {
	if err := s.store.ClearSession(); err != nil {
		log.Printf("Remove reminder: %v", err)
	}
}

func (s *service) readSession(out pulumi.Outputs) (state.Session, bool) {
	rec, err := s.store.LoadSession()
	if err != nil {
		log.Printf("Read session: %v", err)
		return state.Session{}, false
	}
	if rec == nil || rec.Stack != s.cfg.Stack {
		return state.Session{}, false
	}
	if !out.Running() || (rec.Instance != "" && rec.Instance != out.InstanceID) {
		s.clearSession()
		return state.Session{}, false
	}
	return *rec, true
}

func (s *service) remind(now time.Time, out pulumi.Outputs) {
	rec, ok := s.readSession(out)
	if !ok || rec.Reminded || now.Before(rec.Started.Add(s.cfg.reminderDelay())) {
		return
	}
	unit := "hours"
	if s.cfg.ReminderHours == 1 {
		unit = "hour"
	}
	title := fmt.Sprintf("⏱  %s · %g %s online", games[rec.Game], s.cfg.ReminderHours, unit)
	where := "here in this DM"
	if rec.Guild != "" {
		where = "in the server's game channel"
		if channel := s.cfg.GuildChannels[rec.Guild]; channel != "" {
			where = fmt.Sprintf("in [the game channel](https://discord.com/channels/%s/%s)", rec.Guild, channel)
		}
	}
	msg := card(amber, title, "Still playing? If you're done, please use `/destroy` "+where+" to stop the server and avoid extra charges.", "")
	if err := s.dm(rec.Launcher, msg); err != nil {
		log.Printf("Could not reach launcher: %v", err)
	}
	rec.Reminded = true
	if err := s.store.SaveSession(rec); err != nil {
		log.Printf("Save reminder delivery: %v", err)
		s.clearSession()
	}
}

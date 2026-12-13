package bot

import (
	"context"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"on-demand-gaming/bot/internal/pulumi"
	"on-demand-gaming/bot/internal/state"

	"github.com/bwmarrin/discordgo"
)

type request struct {
	Expected                       string
	ID, Command, Game, User, Guild string
}

type service struct {
	activity atomic.Pointer[discordgo.MessageEmbed]
	live     *liveStatus
	cfg      Config
	stack    pulumi.Stack
	mu       sync.Mutex
	store    *state.Store
	dm       func(string, *discordgo.MessageEmbed) error
}

func (s *service) notifyAdmins(r request, msg *discordgo.MessageEmbed) {
	for _, id := range s.cfg.Admins {
		// The command reply already goes to the sender's DM.
		if r.Guild == "" && id == r.User {
			continue
		}
		if err := s.dm(id, msg); err != nil {
			log.Printf("Could not DM admin %s: %v", id, err)
		}
	}
}

func (s *service) execute(ctx context.Context, r request, progress func(*discordgo.MessageEmbed)) *discordgo.MessageEmbed {
	if !s.mu.TryLock() {
		if r.Command == "status" {
			if active := s.activity.Load(); active != nil {
				return active
			}
		}
		return card(amber, "⏳  Server busy", "Another request is in progress. Try again shortly.", "")
	}
	defer s.mu.Unlock()
	out, err := s.stack.Outputs(ctx)
	if err != nil {
		log.Printf("Read compute stack: %v", err)
		s.live.unknown(editPanel)
		return card(red, "⚠  Server status unavailable", "Check the server stack.", s.stack.URL())
	}
	if r.Command == "status" {
		return s.status(r, out)
	}
	if r.Expected != "" && (!out.Running() || r.Expected != instanceKey(s.cfg.Stack, out)) {
		s.live.current(s.cfg.Stack, out, editPanel)
		return card(amber, "Server changed", "This confirmation is out of date. Nothing was stopped.", "")
	}
	if r.Command == "connect" || (r.Command == "launch" && out.Running()) {
		if !out.Running() {
			return card(blue, "🌙  Server offline", "Use `/launch` and choose a game to start a session.", "")
		}
		title := "🎮  Server online"
		if name := games[out.GameName]; name != "" {
			title = "🎮  " + name + " server"
		}
		body := connection(out)
		if r.Command == "launch" {
			body += "\nA server is already running. Use `/destroy` before switching games."
		}
		return card(green, title, body, "")
	}
	var op, title, action string
	switch r.Command {
	case "launch":
		if games[r.Game] == "" {
			return card(red, "Unknown game", "Choose Barotrauma or Kenshi.", "")
		}
		op, title, action = "up", "🚀  Launching "+games[r.Game], "Creating"
	case "destroy", "shutdown", "down", "stop":
		if !out.Running() {
			return card(blue, "🌙  Already offline", "No active game server was found.", "")
		}
		op, title, action = "destroy", "🛑  Shutting down", "Removing"
		r.Game = ""
	default:
		return card(red, "Unknown command", "Use `/launch`, `/connect` or `/destroy`.", "")
	}
	report := func(body string) {
		msg := card(blue, title, body, s.stack.URL())
		s.activity.Store(msg)
		progress(msg)
	}
	defer s.activity.Store(nil)
	report("Starting the Pulumi update…")
	s.live.publish(editPanel, title, "Pulumi is updating the server stack.", blue, "")
	link, err := s.stack.Change(ctx, op, r.Game, r.ID, func(stage string) {
		report(action + " · **" + stage + "**")
	})
	actor := "<@" + r.User + ">"
	if err != nil {
		s.live.unknown(editPanel)
		log.Printf("Pulumi %s failed (%s): %v", op, link, err)
		msg := card(red, "⚠  Pulumi update failed", "Requested by "+actor+". Check the run for partial changes before retrying.", link)
		s.notifyAdmins(r, msg)
		return msg
	}
	var msg *discordgo.MessageEmbed
	if op == "destroy" {
		s.clearSession()
		s.live.current(s.cfg.Stack, pulumi.Outputs{}, editPanel)
		msg = card(blue, "🌙  Game server stopped", "Shut down by "+actor+". The persistent game volume is retained.", link)
	} else {
		started := time.Now().UTC()
		o, err := s.stack.Outputs(ctx)
		if err != nil {
			log.Printf("Read connection details: %v", err)
			s.live.unknown(editPanel)
		} else {
			s.live.current(s.cfg.Stack, o, editPanel)
		}
		rec := state.Session{Stack: s.cfg.Stack, Instance: o.InstanceID, Game: r.Game, Launcher: r.User, Guild: r.Guild, Started: started}
		body := "Launched by " + actor + "\n\n" + connection(o) + "\nThe game may take a few more minutes to finish starting."
		if err := s.store.SaveSession(rec); err != nil {
			log.Printf("Save reminder: %v", err)
			body += "\n⚠ Could not schedule the uptime reminder."
		}
		msg = card(green, "🚀  "+games[r.Game]+" deployed", body, link)
	}
	s.notifyAdmins(r, msg)
	return msg
}

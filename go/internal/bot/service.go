package bot

import (
	"context"
	"errors"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"on-demand-gaming/bot/internal/pulumi"
	"on-demand-gaming/bot/internal/state"

	"github.com/bwmarrin/discordgo"
)

type request struct {
	// Expected is the instance key a shutdown confirmation was given for.
	Expected string
	// Force destroys even when the stack has no outputs.
	Force                          bool
	ID, Command, Game, User, Guild string
}

type service struct {
	activity  atomic.Pointer[discordgo.MessageEmbed]
	live      *liveStatus
	cfg       Config
	stack     pulumi.Stack
	providers providers
	mu        sync.Mutex
	store     *state.Store
	dm        func(string, *discordgo.MessageEmbed) error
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

func (s *service) configFailure(r request, link string, failure *pulumi.ConfigError) *discordgo.MessageEmbed {
	title := "⚠  Invalid server configuration"
	detail := card(red, title, games[r.Game]+" launch requested by <@"+r.User+">.\n\n"+failure.Message, link)
	s.notifyAdmins(r, detail)
	if r.Guild == "" && s.cfg.isAdmin(r.User) {
		return detail
	}
	return card(red, title, "The server could not start. Please contact a bot admin.", "")
}

// execute runs a command and returns its final message, with any buttons it needs.
func (s *service) execute(ctx context.Context, r request, progress func(*discordgo.MessageEmbed)) (*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	if !s.mu.TryLock() {
		if r.Command == "status" {
			if active := s.activity.Load(); active != nil {
				return active, nil
			}
		}
		return card(amber, "⏳  Server busy", "Another request is in progress. Try again shortly.", ""), nil
	}
	defer s.mu.Unlock()
	out, err := s.stack.Outputs(ctx)
	if err != nil {
		log.Printf("Read compute stack: %v", err)
		s.live.unknown(editPanel)
		return card(red, "⚠  Server status unavailable", "Check the server stack.", s.stack.URL()), nil
	}
	if r.Command == "status" {
		return s.status(r, out), nil
	}
	if r.Expected != "" && (!out.Running() || r.Expected != instanceKey(s.cfg.Stack, out)) {
		s.live.current(s.cfg.Stack, out, editPanel)
		return card(amber, "Server changed", "This confirmation is out of date. Nothing was stopped.", ""), nil
	}
	if r.Command == "connect" || (r.Command == "launch" && out.Running()) {
		if !out.Running() {
			return card(blue, "🌙  Server offline", "Use `/launch` and choose a game to start a session.", ""), nil
		}
		title := "🎮  Server online"
		if name := games[out.GameName]; name != "" {
			title = "🎮  " + name + " server"
		}
		body := connection(out)
		if r.Command == "launch" {
			body += "\nA server is already running. Use `/destroy` before switching games."
		}
		return card(green, title, body, ""), nil
	}
	var op, title string
	switch r.Command {
	case "launch":
		if games[r.Game] == "" {
			return card(red, "Unknown game", "Choose Barotrauma or Kenshi.", ""), nil
		}
		op, title = "up", "🚀  Launching "+games[r.Game]
	case "destroy", "shutdown", "down", "stop":
		// No outputs usually means offline, but a failed launch can leave resources behind
		// without outputs. Destroying is safe either way, so ask instead of refusing.
		if !out.Running() && !r.Force {
			return forceDestroyPrompt()
		}
		if out.Running() && r.Force {
			return card(amber, "Server changed", "A server is running now, so nothing was destroyed. Use `/destroy` to shut it down.", ""), nil
		}
		op, title = "destroy", "🛑  Shutting down"
		if r.Force {
			title = "🧹  Cleaning up"
		}
		r.Game = ""
	default:
		return card(red, "Unknown command", "Use `/launch`, `/connect` or `/destroy`.", ""), nil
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
		report(progressMessage(op, stage))
	})
	actor := "<@" + r.User + ">"
	if err != nil {
		s.live.unknown(editPanel)
		var failure *pulumi.ConfigError
		if errors.As(err, &failure) {
			return s.configFailure(r, link, failure), nil
		}
		log.Printf("Pulumi %s failed (%s): %v", op, link, err)
		msg := card(red, "⚠  Pulumi update failed", "Requested by "+actor+". Check the run for partial changes before retrying.", link)
		s.notifyAdmins(r, msg)
		return msg, nil
	}
	var msg *discordgo.MessageEmbed
	if op == "destroy" {
		s.clearSession()
		s.live.current(s.cfg.Stack, pulumi.Outputs{}, editPanel)
		msg = card(blue, "🌙  Game server stopped", "Shut down by "+actor, link)
		if r.Force {
			msg = card(blue, "🧹  Cleanup finished", "Leftover resources, if there were any, were removed. Requested by "+actor, link)
		}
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
	return msg, nil
}

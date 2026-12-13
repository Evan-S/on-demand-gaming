package bot

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"on-demand-gaming/bot/internal/pulumi"
	"on-demand-gaming/bot/internal/state"

	"github.com/bwmarrin/discordgo"
)

func (s *service) status(r request, out pulumi.Outputs) *discordgo.MessageEmbed {
	if !out.Running() {
		return card(blue, "🌙  Server offline", "Choose a game with `/launch` to start a session.", "")
	}
	game := games[out.GameName]
	if game == "" {
		game = "Game server"
	}
	body := connection(out)
	if rec, ok := s.readSession(out); ok {
		body += fmt.Sprintf("\n**Started** <t:%d:R>", rec.Started.Unix())
		if rec.Guild == r.Guild && r.Guild != "" {
			body += " by <@" + rec.Launcher + ">"
		}
	}
	return card(green, "🟢  "+game+" · Online", body, "")
}

// The bot presence is shared, but each guild owns a separate message.
// Writes are serialized with stack changes by service.mu.
type liveStatus struct {
	bot      *discordgo.Session
	presence string
	panels   []*statusPanel
}

type statusPanel struct {
	guild, channel      string
	store               *state.Store
	messageID, lastCard string
	verified            bool
}

func newLiveStatus(bot *discordgo.Session, cfg Config, store *state.Store) *liveStatus {
	l := &liveStatus{bot: bot}
	for guild, channel := range cfg.GuildChannels {
		l.panels = append(l.panels, &statusPanel{guild: guild, channel: channel, store: store})
	}
	return l
}

// Retry inaccessible channels on later refreshes without interrupting other guilds.
func (p *statusPanel) verify(bot *discordgo.Session) error {
	channel, err := bot.Channel(p.channel)
	if err != nil {
		return err
	}
	if channel.GuildID != p.guild {
		return fmt.Errorf("channel does not belong to guild %s", p.guild)
	}
	p.messageID, err = p.store.MessageID(p.channel)
	if err != nil {
		return err
	}
	p.verified = true
	return nil
}

func (s *service) tick(ctx context.Context, now time.Time) {
	if !s.mu.TryLock() {
		return
	}
	defer s.mu.Unlock()
	out, err := s.stack.Outputs(ctx)
	if err != nil {
		log.Printf("Refresh status: %v", err)
		s.live.unknown()
		return
	}
	s.live.current(s.cfg.Stack, out)
	s.remind(now, out)
}

func (l *liveStatus) current(stack string, out pulumi.Outputs) {
	if !out.Running() {
		l.publish("🌙  Server offline", "Choose a game with `/launch` to start a session.", blue, "")
		return
	}
	game := games[out.GameName]
	if game == "" {
		game = "Game server"
	}
	key := ""
	if out.InstanceID != "" {
		key = instanceKey(stack, out)
	}
	l.publish("🟢  "+game+" · Online", "Use `/connect` for the join address. The game may need a few minutes after launch.", green, key)
}

func (l *liveStatus) unknown() {
	l.publish("⚠  Status unavailable", "Waiting for the next compute stack check.", amber, "")
}

func (l *liveStatus) publish(title, body string, color int, key string) {
	if l == nil {
		return
	}
	if title != l.presence {
		if err := l.bot.UpdateCustomStatus(title); err == nil {
			l.presence = title
		} else {
			log.Printf("Discord presence: %v", err)
		}
	}
	for _, p := range l.panels {
		p.publish(l.bot, title, body, color, key)
	}
}

func (p *statusPanel) publish(bot *discordgo.Session, title, body string, color int, key string) {
	if title+key == p.lastCard {
		return
	}
	if !p.verified {
		if err := p.verify(bot); err != nil {
			log.Printf("Status channel %s: %v", p.channel, err)
			return
		}
	}
	components := []discordgo.MessageComponent{}
	if key != "" {
		components = buttons(discordgo.Button{Style: discordgo.DangerButton, Label: "Shut down…", CustomID: "shutdown:" + key})
	}
	embeds := []*discordgo.MessageEmbed{card(color, title, body, "")}
	if p.messageID != "" {
		_, err := bot.ChannelMessageEditComplex(&discordgo.MessageEdit{Channel: p.channel, ID: p.messageID, Embeds: &embeds, Components: &components})
		if err == nil {
			p.lastCard = title + key
			return
		}
		var api *discordgo.RESTError
		if !errors.As(err, &api) || api.Message == nil || api.Message.Code != discordgo.ErrCodeUnknownMessage {
			log.Printf("Edit status card: %v", err)
			return
		}
	}
	msg, err := bot.ChannelMessageSendComplex(p.channel, &discordgo.MessageSend{Embeds: embeds, Components: components})
	if err != nil {
		log.Printf("Send status card: %v", err)
		return
	}
	p.messageID, p.lastCard = msg.ID, title+key
	if err := p.store.SaveMessageID(p.channel, msg.ID); err != nil {
		log.Printf("Save status message ID: %v", err)
	}
}

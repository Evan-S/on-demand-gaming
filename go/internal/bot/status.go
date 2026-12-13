package bot

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync/atomic"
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
	guild, channel string
	store          *state.Store
	messageID      string
	verified       bool
	bumpRequested  atomic.Bool
}

func newLiveStatus(bot *discordgo.Session, cfg Config, store *state.Store) *liveStatus {
	l := &liveStatus{bot: bot}
	for guild, channel := range cfg.GuildChannels {
		l.panels = append(l.panels, &statusPanel{guild: guild, channel: channel, store: store})
	}
	return l
}

type panelUpdate int

const (
	editPanel panelUpdate = iota
	bumpPanel
)

func messageMissing(err error) bool {
	var api *discordgo.RESTError
	return errors.As(err, &api) && api.Message != nil && api.Message.Code == discordgo.ErrCodeUnknownMessage
}

// Discord edits preserve message order. Only replace a card if it has moved
// up the channel, and never post a second card after an ambiguous deletion.
func (p *statusPanel) prepare(bot *discordgo.Session, mode panelUpdate) error {
	if mode == editPanel && p.verified && !p.bumpRequested.Load() {
		return nil
	}
	channel, err := bot.Channel(p.channel)
	if err != nil {
		return err
	}
	if channel.GuildID != p.guild {
		return fmt.Errorf("channel does not belong to guild %s", p.guild)
	}
	if !p.verified {
		p.messageID, err = p.store.MessageID(p.channel)
		if err != nil {
			return err
		}
		p.verified = true
	}
	requested := p.bumpRequested.Swap(false)
	if p.messageID != "" && (requested || channel.LastMessageID != p.messageID) {
		if err := bot.ChannelMessageDelete(p.channel, p.messageID); err != nil && !messageMissing(err) {
			p.bumpRequested.Store(true)
			return fmt.Errorf("remove previous card: %w", err)
		}
		p.messageID = ""
	}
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
		s.live.unknown(bumpPanel)
		return
	}
	s.live.current(s.cfg.Stack, out, bumpPanel)
	s.remind(now, out)
}

func (l *liveStatus) current(stack string, out pulumi.Outputs, mode panelUpdate) {
	if !out.Running() {
		l.publish(mode, "🌙  Server offline", "Choose a game with `/launch` to start a session.", blue, "")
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
	// Only the public card carries the reminder. The code block already leaves enough space.
	l.publish(mode, "🟢  "+game, connection(out)+"\nPlease remember to shut down the server when not in use.", green, key)
}

func (l *liveStatus) unknown(mode panelUpdate) {
	l.publish(mode, "⚠  Status unavailable", "Waiting for the next check.", amber, "")
}

func (l *liveStatus) publish(mode panelUpdate, title, body string, color int, key string) {
	if l == nil {
		return
	}
	presence := strings.Replace(title, "  ", " ", 1)
	if presence != l.presence {
		if err := l.bot.UpdateCustomStatus(presence); err == nil {
			l.presence = presence
		} else {
			log.Printf("Discord presence: %v", err)
		}
	}
	for _, p := range l.panels {
		p.publish(l.bot, mode, title, body, color, key)
	}
}

func (p *statusPanel) publish(bot *discordgo.Session, mode panelUpdate, title, body string, color int, key string) {
	if err := p.prepare(bot, mode); err != nil {
		log.Printf("Status channel %s: %v", p.channel, err)
		return
	}
	components := []discordgo.MessageComponent{}
	if key != "" {
		components = buttons(discordgo.Button{Style: discordgo.DangerButton, Label: "Shut down", CustomID: "shutdown:" + key})
	}
	embeds := []*discordgo.MessageEmbed{card(color, title, body, "")}
	if p.messageID != "" {
		_, err := bot.ChannelMessageEditComplex(&discordgo.MessageEdit{Channel: p.channel, ID: p.messageID, Embeds: &embeds, Components: &components})
		if err == nil {
			return
		}
		if !messageMissing(err) {
			log.Printf("Edit status card: %v", err)
			return
		}
	}
	msg, err := bot.ChannelMessageSendComplex(p.channel, &discordgo.MessageSend{Embeds: embeds, Components: components, Flags: discordgo.MessageFlagsSuppressNotifications})
	if err != nil {
		log.Printf("Send status card: %v", err)
		return
	}
	p.messageID = msg.ID
	if err := p.store.SaveMessageID(p.channel, msg.ID); err != nil {
		log.Printf("Save status message ID: %v", err)
	}
}

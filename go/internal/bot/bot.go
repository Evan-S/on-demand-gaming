// Package bot handles Discord interactions and coordinates the shared game server.
package bot

import (
	"context"
	"log"
	"time"

	"on-demand-gaming/bot/internal/pulumi"
	"on-demand-gaming/bot/internal/state"

	"github.com/bwmarrin/discordgo"
)

func Run(ctx context.Context) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	token, err := loadToken()
	if err != nil {
		return err
	}
	bot, err := discordgo.New("Bot " + token)
	if err != nil {
		return err
	}
	bot.Identify.Intents = discordgo.IntentsGuilds
	store := state.New("/var/lib/on-demand-gaming")
	stack := pulumi.Stack{Name: cfg.Stack, Dir: "/on-demand-gaming/compute"}
	providers, err := loadProviders(stack.Dir)
	if err != nil {
		return err
	}
	s := &service{
		cfg:       cfg,
		stack:     stack,
		providers: providers,
		store:     store,
		live:      newLiveStatus(bot, cfg, store),
		dm: func(id string, msg *discordgo.MessageEmbed) error {
			ch, err := bot.UserChannelCreate(id)
			if err != nil {
				return err
			}
			_, err = bot.ChannelMessageSendEmbed(ch.ID, msg)
			return err
		},
	}

	bot.AddHandler(func(b *discordgo.Session, i *discordgo.InteractionCreate) { s.handle(ctx, b, i.Interaction) })
	me, err := bot.User("@me")
	if err != nil {
		return err
	}
	// Overwrite rather than create so commands removed from the code are unregistered.
	if _, err = bot.ApplicationCommandBulkOverwrite(me.ID, "", commands()); err != nil {
		return err
	}
	if err = bot.Open(); err != nil {
		return err
	}
	defer bot.Close()
	log.Printf("Connected to Discord as %s", me.Username)
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	s.tick(ctx, time.Now())
	for {
		select {
		case <-ctx.Done():
			return nil
		case now := <-ticker.C:
			s.tick(ctx, now)
		}
	}
}

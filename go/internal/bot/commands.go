package bot

import (
	"context"
	"log"

	"github.com/bwmarrin/discordgo"
)

func commands() []*discordgo.ApplicationCommand {
	cmds := []*discordgo.ApplicationCommand{
		{Name: "launch", Description: "Start a game server using the persistent save volume", Options: []*discordgo.ApplicationCommandOption{{
			Type: discordgo.ApplicationCommandOptionString, Name: "game", Description: "Choose a game", Required: true,
			Choices: []*discordgo.ApplicationCommandOptionChoice{
				{Name: games["barotrauma"], Value: "barotrauma"},
				{Name: games["kenshi"], Value: "kenshi"},
			},
		}}},
		{Name: "whitelist", Description: "Grant global bot access to a user (bot admins only)", Options: []*discordgo.ApplicationCommandOption{{
			Type: discordgo.ApplicationCommandOptionUser, Name: "user", Description: "User to allow in DMs and restricted servers", Required: true,
		}}},
		{Name: "status", Description: "Check server status, game, and session uptime"},
		{Name: "connect", Description: "Get the current server address and port"},
	}
	for _, name := range []string{"destroy", "shutdown", "stop", "down"} {
		cmds = append(cmds, &discordgo.ApplicationCommand{Name: name, Description: "Shut down the game server and retain the save volume"})
	}
	for _, cmd := range cmds {
		cmd.Contexts = &[]discordgo.InteractionContextType{discordgo.InteractionContextGuild, discordgo.InteractionContextBotDM}
		cmd.IntegrationTypes = &[]discordgo.ApplicationIntegrationType{discordgo.ApplicationIntegrationGuildInstall}
	}
	return cmds
}

func (s *service) handle(ctx context.Context, bot *discordgo.Session, i *discordgo.Interaction) {
	if i.Type != discordgo.InteractionApplicationCommand && i.Type != discordgo.InteractionMessageComponent {
		return
	}
	user := i.User
	if i.Member != nil {
		user = i.Member.User
	}
	if user == nil || user.Bot {
		return
	}
	r := request{ID: i.ID, User: user.ID, Guild: i.GuildID}
	guild := i.Context == discordgo.InteractionContextGuild && i.GuildID != ""
	dm := i.Context == discordgo.InteractionContextBotDM && i.GuildID == ""
	if (!guild && !dm) || !s.allows(i.GuildID, user.ID) {
		privateReply(bot, i, card(red, "🔒  Access restricted", "Use an authorized server or ask an admin for DM access.", ""))
		return
	}
	if channel := s.cfg.GuildChannels[i.GuildID]; guild && i.ChannelID != channel {
		privateReply(bot, i, card(blue, "🎮  Game server channel", "Use <#"+channel+"> for game server commands and controls.", ""))
		return
	}
	responseType := discordgo.InteractionResponseChannelMessageWithSource
	if i.Type == discordgo.InteractionMessageComponent {
		if !guild {
			return
		}
		key := shutdownClick(bot, i, user.ID)
		if key == "" {
			return
		}
		r.Command = "destroy"
		r.Expected = key
		responseType = discordgo.InteractionResponseUpdateMessage
	} else {
		data := i.ApplicationCommandData()
		if data.Name == "whitelist" {
			privateReply(bot, i, s.whitelist(user.ID, data))
			return
		}
		r.Command = data.Name
		if game := data.GetOption("game"); game != nil {
			r.Game, _ = game.Value.(string)
		}
	}

	first := card(blue, "🔎  Checking server", "Reading the compute stack…", "")
	// Keep the live panel as the only public status card.
	var flags discordgo.MessageFlags
	if guild && (r.Command == "status" || r.Command == "launch") {
		flags = discordgo.MessageFlagsEphemeral
	}
	err := bot.InteractionRespond(i, &discordgo.InteractionResponse{
		Type: responseType,
		Data: &discordgo.InteractionResponseData{Flags: flags, Embeds: []*discordgo.MessageEmbed{first}, Components: []discordgo.MessageComponent{}},
	})
	if err != nil {
		log.Printf("Discord acknowledgement failed for %s", r.ID)
		return
	}

	edit := func(msg *discordgo.MessageEmbed) error {
		_, err := bot.InteractionResponseEdit(i, &discordgo.WebhookEdit{Embeds: &[]*discordgo.MessageEmbed{msg}})
		return err
	}
	final := s.execute(ctx, r, func(msg *discordgo.MessageEmbed) {
		if err := edit(msg); err != nil {
			log.Printf("Progress edit failed for %s", r.ID)
		}
	})
	if err := edit(final); err != nil {
		// Interaction tokens expire after 15 minutes.
		if err := s.dm(user.ID, final); err != nil {
			log.Printf("Failed to deliver result for %s", r.ID)
		}
	}
}

package bot

import (
	"context"
	"log"
	"maps"
	"slices"

	"github.com/bwmarrin/discordgo"
)

// destroyCommands are the names that shut down the game server.
var destroyCommands = []string{"destroy", "shutdown", "stop", "down"}

func commands() []*discordgo.ApplicationCommand {
	var gameChoices []*discordgo.ApplicationCommandOptionChoice
	for _, game := range slices.Sorted(maps.Keys(games)) {
		gameChoices = append(gameChoices, &discordgo.ApplicationCommandOptionChoice{Name: games[game], Value: game})
	}
	scope := &discordgo.ApplicationCommandOption{
		Type: discordgo.ApplicationCommandOptionString, Name: "game", Description: "Choose a game or global settings", Required: true,
		Choices: append(gameChoices, &discordgo.ApplicationCommandOptionChoice{Name: "Global", Value: "global"}),
	}
	cmds := []*discordgo.ApplicationCommand{
		{Name: "launch", Description: "Start a game server", Options: []*discordgo.ApplicationCommandOption{{
			Type: discordgo.ApplicationCommandOptionString, Name: "game", Description: "Choose a game", Required: true,
			Choices: gameChoices,
		}}},
		{Name: "get-config", Description: "Show compute settings (bot admins only)", Options: []*discordgo.ApplicationCommandOption{scope}},
		{Name: "set-config", Description: "Change a compute setting (bot admins only)", Options: []*discordgo.ApplicationCommandOption{scope, {
			Type: discordgo.ApplicationCommandOptionString, Name: "setting", Description: "Setting to change", Required: true, Autocomplete: true,
		}, {
			Type: discordgo.ApplicationCommandOptionString, Name: "value", Description: "New value. Leave out to unset the override",
		}}},
		{Name: "whitelist", Description: "Grant global bot access to a user (bot admins only)", Options: []*discordgo.ApplicationCommandOption{{
			Type: discordgo.ApplicationCommandOptionUser, Name: "user", Description: "User to allow in DMs and restricted servers", Required: true,
		}}},
		{Name: "status", Description: "Check server status, game, and session uptime"},
		{Name: "connect", Description: "Get the current server address and port"},
	}
	for _, name := range destroyCommands {
		cmds = append(cmds, &discordgo.ApplicationCommand{Name: name, Description: "Shut down the game server"})
	}
	for _, cmd := range cmds {
		cmd.Contexts = &[]discordgo.InteractionContextType{discordgo.InteractionContextGuild, discordgo.InteractionContextBotDM}
		if cmd.Name == "get-config" || cmd.Name == "set-config" {
			cmd.Contexts = &[]discordgo.InteractionContextType{discordgo.InteractionContextBotDM}
		}
		cmd.IntegrationTypes = &[]discordgo.ApplicationIntegrationType{discordgo.ApplicationIntegrationGuildInstall}
	}
	return cmds
}

func (s *service) handle(ctx context.Context, bot *discordgo.Session, i *discordgo.Interaction) {
	if i.Type != discordgo.InteractionApplicationCommandAutocomplete && i.Type != discordgo.InteractionApplicationCommand && i.Type != discordgo.InteractionMessageComponent {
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
	if i.Type != discordgo.InteractionMessageComponent {
		data := i.ApplicationCommandData()
		if data.Name == "get-config" || data.Name == "set-config" {
			s.handleConfig(ctx, bot, i, data, dm && s.cfg.isAdmin(user.ID))
			return
		}
		if i.Type == discordgo.InteractionApplicationCommandAutocomplete {
			return
		}
	}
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
		// Buttons come from the status card in a guild, or from a /destroy reply in a guild or DM.
		confirmed, ok := shutdownClick(bot, i)
		if !ok {
			return
		}
		r.Command = "destroy"
		r.Expected, r.Force = confirmed.expected, confirmed.force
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

	first := card(blue, "🔎  Checking server", "Reading the server stack…", "")
	// The live panel is pretty much the only public status card
	var flags discordgo.MessageFlags
	private := r.Command == "status" || r.Command == "launch" || slices.Contains(destroyCommands, r.Command)
	if guild && i.Type == discordgo.InteractionApplicationCommand && private {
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
	final, rows := s.execute(ctx, r, func(msg *discordgo.MessageEmbed) {
		if err := edit(msg); err != nil {
			log.Printf("Progress edit failed for %s", r.ID)
		}
	})
	if rows == nil {
		rows = []discordgo.MessageComponent{}
	}
	_, err = bot.InteractionResponseEdit(i, &discordgo.WebhookEdit{Embeds: &[]*discordgo.MessageEmbed{final}, Components: &rows})
	if err != nil {
		// Interaction tokens expire after 15 minutes.
		if err := s.dm(user.ID, final); err != nil {
			log.Printf("Failed to deliver result for %s", r.ID)
		}
	}
}

package bot

import (
	"log"
	"strings"
	"time"

	"on-demand-gaming/bot/internal/pulumi"

	"github.com/bwmarrin/discordgo"
)

const (
	blue  = 0x5865f2
	green = 0x20b486
	amber = 0xf4ae42
	red   = 0xe05a67
)

var games = map[string]string{"barotrauma": "Barotrauma", "kenshi": "Kenshi"}

func card(color int, title, body, link string) *discordgo.MessageEmbed {
	if link != "" {
		label := "Open server stack"
		if strings.Contains(link, "/updates/") {
			label = "View Pulumi run"
		}
		body += "\n\n[**" + label + " ↗**](" + link + ")"
	}
	return &discordgo.MessageEmbed{Color: color, Title: title, Description: body,
		Footer:    &discordgo.MessageEmbedFooter{Text: "On Demand Gaming"},
		Timestamp: time.Now().UTC().Format(time.RFC3339)}
}

func progressMessage(op, stage string) string {
	action := "Creating"
	if op == "destroy" {
		action = "Removing"
		if stage == pulumi.StorageStage {
			action = "Unmounting"
		}
	}
	return action + " · **" + stage + "**"
}

func connection(o pulumi.Outputs) string {
	if o.Connect == "" {
		return "The connection address is pending. Try `/connect` again shortly."
	}
	return "**Server running at**\n```\n" + o.Connect + "\n```"
}

func buttons(items ...discordgo.MessageComponent) []discordgo.MessageComponent {
	return []discordgo.MessageComponent{discordgo.ActionsRow{Components: items}}
}

func (s *service) privateReply(bot *discordgo.Session, i *discordgo.Interaction, msg *discordgo.MessageEmbed, rows ...discordgo.MessageComponent) {
	err := s.respond(bot, i, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Flags: discordgo.MessageFlagsEphemeral, Embeds: []*discordgo.MessageEmbed{msg}, Components: rows},
	})
	if err != nil {
		log.Printf("Could not reply to interaction %s", i.ID)
	}
}

// Discord's last public message ID doesn't reflect private replies. Request
// one repost on the next panel update, even if a stack change holds s.mu.
func (s *service) respond(bot *discordgo.Session, i *discordgo.Interaction, response *discordgo.InteractionResponse) error {
	if err := bot.InteractionRespond(i, response); err != nil {
		return err
	}
	if response.Type == discordgo.InteractionResponseChannelMessageWithSource &&
		response.Data.Flags&discordgo.MessageFlagsEphemeral != 0 && s.live != nil {
		for _, p := range s.live.panels {
			if p.guild == i.GuildID && p.channel == i.ChannelID {
				p.bumpRequested.Store(true)
				break
			}
		}
	}
	return nil
}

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
	body := "The connection address is pending. Try `/connect` again shortly."
	if o.Connect != "" {
		body = "**Server running at**\n```\n" + o.Connect + "\n```"
	}
	if o.Running() {
		body += "\n\nPlease remember to shut down the server when not in use."
	}
	return body
}

func buttons(items ...discordgo.MessageComponent) []discordgo.MessageComponent {
	return []discordgo.MessageComponent{discordgo.ActionsRow{Components: items}}
}

func privateReply(bot *discordgo.Session, i *discordgo.Interaction, msg *discordgo.MessageEmbed, rows ...discordgo.MessageComponent) {
	err := bot.InteractionRespond(i, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: &discordgo.InteractionResponseData{Flags: discordgo.MessageFlagsEphemeral, Embeds: []*discordgo.MessageEmbed{msg}, Components: rows},
	})
	if err != nil {
		log.Printf("Could not reply to interaction %s", i.ID)
	}
}

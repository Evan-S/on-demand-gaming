package bot

import (
	"crypto/sha256"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"on-demand-gaming/bot/internal/pulumi"

	"github.com/bwmarrin/discordgo"
)

func instanceKey(stack string, out pulumi.Outputs) string {
	sum := sha256.Sum256([]byte(stack + "/" + out.InstanceID))
	return fmt.Sprintf("%x", sum[:12])
}

// Only a confirmed click returns an instance key. execute checks it against
// fresh Pulumi output while holding the lifecycle lock.
func shutdownClick(bot *discordgo.Session, i *discordgo.Interaction, user string) string {
	action, value, _ := strings.Cut(i.MessageComponentData().CustomID, ":")
	switch action {
	case "shutdown":
		if value == "" {
			return ""
		}
		expires := time.Now().Add(time.Minute).Unix()
		msg := card(amber, "Shut down the game server?", "Everyone will be disconnected. Saved data stays on the persistent volume.\n\nThis confirmation expires in 60 seconds.", "")
		privateReply(bot, i, msg, buttons(
			discordgo.Button{Style: discordgo.DangerButton, Label: "Confirm shutdown", CustomID: fmt.Sprintf("confirm:%s:%s:%d", value, user, expires)},
			discordgo.Button{Style: discordgo.SecondaryButton, Label: "Cancel", CustomID: "cancel"},
		)...)
	case "cancel":
		err := bot.InteractionRespond(i, &discordgo.InteractionResponse{
			Type: discordgo.InteractionResponseUpdateMessage,
			Data: &discordgo.InteractionResponseData{Embeds: []*discordgo.MessageEmbed{card(blue, "Shutdown cancelled", "No changes made.", "")}, Components: []discordgo.MessageComponent{}},
		})
		if err != nil {
			log.Printf("Could not dismiss interaction %s", i.ID)
		}
	case "confirm":
		fields := strings.Split(value, ":")
		if len(fields) == 3 && fields[1] == user {
			deadline, err := strconv.ParseInt(fields[2], 10, 64)
			if err == nil && time.Now().Unix() < deadline {
				return fields[0]
			}
		}
		privateReply(bot, i, card(amber, "Confirmation unavailable", "Start again from the server status card.", ""))
	}
	return ""
}

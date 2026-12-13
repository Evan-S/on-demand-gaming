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

// confirmation is what a confirmed click asks execute to do. Exactly one field is set.
type confirmation struct {
	// expected is the instance key of a running server. execute checks it against fresh
	// Pulumi output while holding the lifecycle lock.
	expected string
	// force destroys even though the stack has no outputs, e.g. after a failed launch.
	force bool
}

// shutdownClick handles a button click. Confirmations are private replies, so only the user who
// asked can click them. It returns ok for a confirmation clicked before it expired, and replies
// to every other click itself.
func (s *service) shutdownClick(bot *discordgo.Session, i *discordgo.Interaction) (c confirmation, ok bool) {
	action, value, _ := strings.Cut(i.MessageComponentData().CustomID, ":")
	switch action {
	case "shutdown":
		if value == "" {
			return c, false
		}
		expires := time.Now().Add(time.Minute).Unix()
		msg := card(amber, "Shut down the game server?", "Everyone will be disconnected. Saved data stays on the persistent volume.\n\nThis confirmation expires in 60 seconds.", "")
		s.privateReply(bot, i, msg, buttons(
			discordgo.Button{Style: discordgo.DangerButton, Label: "Confirm shutdown", CustomID: fmt.Sprintf("confirm:%s:%d", value, expires)},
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
		key, deadline, _ := strings.Cut(value, ":")
		if unexpired(deadline) {
			return confirmation{expected: key}, true
		}
		s.privateReply(bot, i, card(amber, "Confirmation unavailable", "Start again from the server status card.", ""))
	case "force":
		if unexpired(value) {
			return confirmation{force: true}, true
		}
		s.privateReply(bot, i, card(amber, "Confirmation expired", "Run `/destroy` again to retry.", ""))
	}
	return c, false
}

func unexpired(deadline string) bool {
	unix, err := strconv.ParseInt(deadline, 10, 64)
	return err == nil && time.Now().Unix() < unix
}

// forceDestroyPrompt asks before destroying a stack that has no outputs. That is normal after
// a launch failed partway, when resources may exist that Pulumi never reported.
func forceDestroyPrompt() (*discordgo.MessageEmbed, []discordgo.MessageComponent) {
	expires := time.Now().Add(time.Minute).Unix()
	msg := card(amber, "Nothing to destroy?", "There seems to be nothing to destroy. This could make sense following a partial, failed deployment. Would you like to proceed anyway?\n\nThis confirmation expires in 60 seconds.", "")
	return msg, buttons(
		discordgo.Button{Style: discordgo.DangerButton, Label: "Destroy anyway", CustomID: fmt.Sprintf("force:%d", expires)},
		discordgo.Button{Style: discordgo.SecondaryButton, Label: "Cancel", CustomID: "cancel"},
	)
}

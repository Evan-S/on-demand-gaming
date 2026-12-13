package bot

import (
	"log"
	"slices"

	"github.com/bwmarrin/discordgo"
)

func (s *service) allows(guild, id string) bool {
	if guild != "" {
		if s.cfg.GuildChannels[guild] == "" {
			return false
		}
		if !s.cfg.RestrictGuildUsers {
			return true
		}
	}
	if s.cfg.isAdmin(id) || slices.Contains(s.cfg.Allowed, id) {
		return true
	}
	ids, err := s.store.Whitelist()
	if err != nil {
		log.Printf("Read whitelist: %v", err)
		return false
	}
	return slices.Contains(ids, id)
}

func (s *service) whitelist(actor string, data discordgo.ApplicationCommandInteractionData) *discordgo.MessageEmbed {
	if !s.cfg.isAdmin(actor) {
		return card(red, "🔒  Admins only", "Only a configured bot admin can grant access.", "")
	}
	var id string
	if opt := data.GetOption("user"); opt != nil && opt.Type == discordgo.ApplicationCommandOptionUser {
		id, _ = opt.Value.(string)
	}
	if !idPattern.MatchString(id) || data.Resolved == nil || data.Resolved.Users[id] == nil || data.Resolved.Users[id].Bot {
		return card(amber, "Choose a user", "Select a Discord user account to grant access.", "")
	}

	added := false
	if !s.cfg.isAdmin(id) && !slices.Contains(s.cfg.Allowed, id) {
		var err error
		added, err = s.store.AddUser(id)
		if err != nil {
			log.Printf("Update whitelist: %v", err)
			return card(red, "Could not update whitelist", "No access was granted. Check the bot's storage and logs.", "")
		}
	}
	if !added {
		return card(blue, "Already authorized", "<@"+id+"> already has global bot access.", "")
	}
	return card(green, "✅  Access granted", "<@"+id+"> can now use bot commands in DMs and designated server channels.", "")
}

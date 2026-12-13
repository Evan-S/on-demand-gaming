package bot

import (
	"context"
	"fmt"
	"log"
	"strings"

	"on-demand-gaming/bot/internal/pulumi"

	"github.com/bwmarrin/discordgo"
)

const resetHint = "To unset an override, enter just the key or leave the value after = empty."

func configOption(data discordgo.ApplicationCommandInteractionData, name string) string {
	if opt := data.GetOption(name); opt != nil {
		value, _ := opt.Value.(string)
		return value
	}
	return ""
}

func (s *service) handleConfig(ctx context.Context, bot *discordgo.Session, i *discordgo.Interaction, data discordgo.ApplicationCommandInteractionData, allowed bool) {
	scope, input := configOption(data, "game"), configOption(data, "setting")
	if i.Type == discordgo.InteractionApplicationCommandAutocomplete {
		choices := []*discordgo.ApplicationCommandOptionChoice{}
		if allowed && data.Name == "set-config" {
			for _, item := range s.providers[scope] {
				key := item.Name + "="
				if strings.HasPrefix(strings.ToLower(key), strings.ToLower(input)) {
					choices = append(choices, &discordgo.ApplicationCommandOptionChoice{Name: key, Value: key})
				}
			}
		}
		err := bot.InteractionRespond(i, &discordgo.InteractionResponse{
			Type: discordgo.InteractionApplicationCommandAutocompleteResult,
			Data: &discordgo.InteractionResponseData{Choices: choices},
		})
		if err != nil {
			log.Printf("Config autocomplete failed for %s", i.ID)
		}
		return
	}
	if !allowed {
		privateReply(bot, i, card(red, "Access restricted", "Only bot admins can manage settings in a personal DM with the bot.", ""))
		return
	}
	if err := bot.InteractionRespond(i, &discordgo.InteractionResponse{Type: discordgo.InteractionResponseDeferredChannelMessageWithSource}); err != nil {
		log.Printf("Config acknowledgement failed for %s", i.ID)
		return
	}
	result := s.computeConfig(ctx, data.Name, scope, input)
	for n, msg := range configPages(result) {
		embeds := []*discordgo.MessageEmbed{msg}
		var err error
		if n == 0 {
			_, err = bot.InteractionResponseEdit(i, &discordgo.WebhookEdit{Embeds: &embeds})
		} else {
			_, err = bot.FollowupMessageCreate(i, true, &discordgo.WebhookParams{Embeds: embeds})
		}
		if err != nil {
			log.Printf("Config response failed for %s", i.ID)
			return
		}
	}
}

// Leave room for the code fences and count non-BMP characters as two Discord units.
func configPages(msg *discordgo.MessageEmbed) []*discordgo.MessageEmbed {
	body := strings.ReplaceAll(msg.Description, "`", "`\u200b")
	var pages []*discordgo.MessageEmbed
	for len(body) > 0 {
		end := len(body)
		units := 0
		for pos, r := range body {
			units++
			if r > 0xffff {
				units++
			}
			if units > 4080 {
				end = pos
				if line := strings.LastIndexByte(body[:end], '\n'); line > 0 {
					end = line + 1
				}
				break
			}
		}
		page := *msg
		page.Description = "```\n" + body[:end] + "\n```"
		pages = append(pages, &page)
		body = body[end:]
	}
	return pages
}

func (s *service) computeConfig(ctx context.Context, command, scope, input string) *discordgo.MessageEmbed {
	label := games[scope]
	if scope == "global" {
		label = "Global"
	}
	if len(s.providers[scope]) == 0 {
		return card(red, "Unknown game", "Choose a game or global.", "")
	}
	if !s.mu.TryLock() {
		return card(amber, "Server busy", "Another request is in progress. Try again shortly.", "")
	}
	defer s.mu.Unlock()
	values, err := s.stack.Config(ctx)
	if err != nil || values == nil {
		log.Printf("Could not read compute config: %v", err)
		return card(red, "Configuration unavailable", "Could not read the compute stack.", "")
	}
	if command == "get-config" {
		var body strings.Builder
		for _, item := range s.providers[scope] {
			fmt.Fprintf(&body, "%s = %s\n  %s\n", item.Name, s.providers.display(scope, item, values), item.Description)
			if _, ok := values[configKey(scope, item.Name)]; ok && !item.Required && !item.Secret {
				fmt.Fprintf(&body, "  Default: %s\n", item.fallback())
			}
			body.WriteString("\n")
		}
		body.WriteString(resetHint)
		return card(blue, "Compute configuration — "+label, body.String(), "")
	}
	name, raw, _ := strings.Cut(input, "=")
	item, found := s.providers.lookup(scope, strings.TrimSpace(name))
	if !found {
		return card(red, "Invalid setting", "Choose a setting from /get-config and enter key=value. "+resetHint, "")
	}
	key := configKey(scope, item.Name)
	previous := s.providers.display(scope, item, values)
	var next *pulumi.ConfigValue
	action := "updated"
	if raw == "" || raw == `""` {
		delete(values, key)
		action = "reset"
	} else {
		next = &pulumi.ConfigValue{Value: raw, Secret: item.Secret || values[key].Secret}
		values[key] = *next
	}
	if err := s.stack.SetConfig(ctx, key, next); err != nil {
		log.Printf("Could not change %s: %v", key, err)
		return card(red, "Configuration update failed", "Check the compute stack before retrying.", "")
	}
	body := fmt.Sprintf("Setting:  %s\nPrevious: %s\nCurrent:  %s\n\nChanges take effect on the next deployment.", item.Name, previous, s.providers.display(scope, item, values))
	return card(green, "Compute configuration "+action+" — "+label, body, "")
}

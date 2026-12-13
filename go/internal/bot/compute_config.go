package bot

import (
	"context"
	"fmt"
	"log"
	"strings"
	"unicode/utf16"

	"on-demand-gaming/bot/internal/pulumi"

	"github.com/bwmarrin/discordgo"
)

const resetHint = "To unset an override, run `/set-config` with the game and setting but no value."

func configOption(data discordgo.ApplicationCommandInteractionData, name string) string {
	if opt := data.GetOption(name); opt != nil {
		value, _ := opt.Value.(string)
		return value
	}
	return ""
}

func (s *service) handleConfig(ctx context.Context, bot *discordgo.Session, i *discordgo.Interaction, data discordgo.ApplicationCommandInteractionData, allowed bool) {
	scope, name, value := configOption(data, "game"), configOption(data, "setting"), configOption(data, "value")
	if i.Type == discordgo.InteractionApplicationCommandAutocomplete {
		choices := []*discordgo.ApplicationCommandOptionChoice{}
		if allowed && data.Name == "set-config" {
			for _, item := range s.providers[scope] {
				if strings.HasPrefix(strings.ToLower(item.Name), strings.ToLower(name)) {
					choices = append(choices, &discordgo.ApplicationCommandOptionChoice{Name: item.Name, Value: item.Name})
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
		s.privateReply(bot, i, card(red, "Access restricted", "Only bot admins can manage settings in a personal DM with the bot.", ""))
		return
	}
	if err := bot.InteractionRespond(i, &discordgo.InteractionResponse{Type: discordgo.InteractionResponseDeferredChannelMessageWithSource}); err != nil {
		log.Printf("Config acknowledgement failed for %s", i.ID)
		return
	}
	result, note := s.computeConfig(ctx, data.Name, scope, name, value)
	for n, msg := range configPages(result, note) {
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

// Leave room for the code fences and the note below the last one, and count non-BMP characters as two Discord units.
func configPages(msg *discordgo.MessageEmbed, note string) []*discordgo.MessageEmbed {
	body := strings.ReplaceAll(msg.Description, "`", "`\u200b")
	limit := 4080 - len(utf16.Encode([]rune(note)))
	var pages []*discordgo.MessageEmbed
	for len(body) > 0 {
		end := len(body)
		units := 0
		for pos, r := range body {
			units++
			if r > 0xffff {
				units++
			}
			if units > limit {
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
	if note != "" {
		pages[len(pages)-1].Description += "\n" + note
	}
	return pages
}

// The note is shown as plain text below the code block.
func (s *service) computeConfig(ctx context.Context, command, scope, name, raw string) (*discordgo.MessageEmbed, string) {
	label := games[scope]
	if scope == "global" {
		label = "Global"
	}
	if len(s.providers[scope]) == 0 {
		return card(red, "Unknown game", "Choose a game or global.", ""), ""
	}
	if !s.mu.TryLock() {
		return card(amber, "Server busy", "Another request is in progress. Try again shortly.", ""), ""
	}
	defer s.mu.Unlock()
	values, err := s.stack.Config(ctx)
	if err != nil || values == nil {
		log.Printf("Could not read compute config: %v", err)
		return card(red, "Configuration unavailable", "Could not read the compute stack.", ""), ""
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
		return card(blue, "Compute configuration — "+label, strings.TrimSuffix(body.String(), "\n"), ""), resetHint
	}
	item, found := s.providers.lookup(scope, strings.TrimSpace(name))
	if !found {
		return card(red, "Invalid setting", "Choose a setting from /get-config.", ""), resetHint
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
		return card(red, "Configuration update failed", "Check the compute stack before retrying.", ""), ""
	}
	body := fmt.Sprintf("Setting:  %s\nPrevious: %s\nCurrent:  %s\n\nChanges take effect on the next deployment.", item.Name, previous, s.providers.display(scope, item, values))
	return card(green, "Compute configuration "+action+" — "+label, body, ""), ""
}

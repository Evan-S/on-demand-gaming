package bot

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
)

var idPattern = regexp.MustCompile(`^[1-9][0-9]{15,19}$`)

type Config struct {
	GuildChannels      map[string]string `json:"guild_channels"`
	Stack              string            `json:"stack"`
	RestrictGuildUsers bool              `json:"restrict_guild_users"`
	Allowed            []string          `json:"allowed_user_ids"`
	Admins             []string          `json:"admin_user_ids"`
	ReminderHours      float64           `json:"reminder_hours"`
}

func (c Config) isAdmin(id string) bool { return slices.Contains(c.Admins, id) }

func (c Config) reminderDelay() time.Duration {
	return time.Duration(c.ReminderHours * float64(time.Hour))
}

func loadConfig() (Config, error) {
	var c Config
	path := os.Getenv("BOT_CONFIG_FILE")
	if path == "" {
		path = "/etc/on-demand-gaming/config/bot.json"
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return c, err
	}
	if !json.Valid(data) || !regexp.MustCompile(`^[a-zA-Z0-9_.-]+/gaming-vultr/[a-zA-Z0-9_.-]+$`).MatchString(c.Stack) {
		return c, errors.New("expected stack ORG/gaming-vultr/STACK in bot config")
	}
	if c.reminderDelay() <= 0 || len(c.Admins) == 0 {
		return c, errors.New("set positive reminder_hours and include at least one ID in admin_user_ids")
	}
	channels := make(map[string]bool)
	for guild, channel := range c.GuildChannels {
		if !idPattern.MatchString(guild) || !idPattern.MatchString(channel) {
			return c, errors.New("guild_channels must map Discord server IDs to channel IDs")
		}
		if channels[channel] {
			return c, fmt.Errorf("channel %s assigned to multiple guilds", channel)
		}
		channels[channel] = true
	}
	for _, ids := range [][]string{c.Allowed, c.Admins} {
		for _, id := range ids {
			if !idPattern.MatchString(id) {
				return c, fmt.Errorf("invalid Discord ID %q", id)
			}
		}
	}
	slices.Sort(c.Admins)
	c.Admins = slices.Compact(c.Admins)
	return c, nil
}

func loadToken() (string, error) {
	path := os.Getenv("DISCORD_TOKEN_FILE")
	if path == "" {
		path = "/run/secrets/discord_bot_token"
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read Discord bot token: %w", err)
	}
	token := strings.TrimSpace(string(data))
	if token == "" {
		return "", errors.New("Discord bot token is empty")
	}
	return token, nil
}

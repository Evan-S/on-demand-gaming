package bot

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	"on-demand-gaming/bot/internal/pulumi"

	"github.com/bwmarrin/discordgo"
)

func testProviders(t *testing.T) providers {
	t.Helper()
	p, err := loadProviders("../../../pulumi/compute")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestConfigAccess(t *testing.T) {
	s := service{cfg: Config{Admins: []string{"admin"}, Allowed: []string{"user"}}, providers: testProviders(t)}
	session, err := discordgo.New("Bot test")
	if err != nil {
		t.Fatal(err)
	}
	var reply discordgo.InteractionResponse
	session.Client.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		reply = discordgo.InteractionResponse{}
		if err := json.NewDecoder(r.Body).Decode(&reply); err != nil {
			t.Fatal(err)
		}
		return &http.Response{StatusCode: 204, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{}}, nil
	})
	for _, cmd := range commands() {
		if cmd.Name != "get-config" && cmd.Name != "set-config" {
			continue
		}
		if cmd.Contexts == nil || !slices.Equal(*cmd.Contexts, []discordgo.InteractionContextType{discordgo.InteractionContextBotDM}) {
			t.Fatal(cmd.Name, "available outside bot DMs")
		}
		i := &discordgo.Interaction{Type: discordgo.InteractionApplicationCommand, Data: discordgo.ApplicationCommandInteractionData{
			Name: cmd.Name, Options: []*discordgo.ApplicationCommandInteractionDataOption{{Name: "game", Value: "kenshi"}, {Name: "setting", Value: "max"}},
		}}
		for _, tc := range []struct {
			user, guild string
			context     discordgo.InteractionContextType
		}{
			{"user", "", discordgo.InteractionContextBotDM},
			{"admin", "guild", discordgo.InteractionContextGuild},
			{"admin", "", discordgo.InteractionContextPrivateChannel},
			{"admin", "guild", discordgo.InteractionContextBotDM},
		} {
			i.User = &discordgo.User{ID: tc.user}
			i.Context, i.GuildID = tc.context, tc.guild
			reply = discordgo.InteractionResponse{}
			s.handle(t.Context(), session, i)
			if reply.Type != discordgo.InteractionResponseChannelMessageWithSource || reply.Data.Flags != discordgo.MessageFlagsEphemeral || reply.Data.Embeds[0].Title != "Access restricted" {
				t.Fatalf("unexpected access for %v", tc)
			}
		}
		if cmd.Name == "set-config" {
			i.Type = discordgo.InteractionApplicationCommandAutocomplete
			i.GuildID = ""
			for user, want := range map[string]int{"admin": 1, "user": 0} {
				i.User.ID = user
				s.handle(t.Context(), session, i)
				if reply.Type != discordgo.InteractionApplicationCommandAutocompleteResult || len(reply.Data.Choices) != want {
					t.Fatalf("wrong autocomplete for %s: %+v", user, reply)
				}
			}
		}
	}
}

func TestConfigProviders(t *testing.T) {
	p := testProviders(t)
	for scope, items := range p {
		for _, item := range items {
			if item.Name == "" || item.Description == "" || (!item.Required && item.Default == nil) {
				t.Fatalf("incomplete %s provider: %+v", scope, item)
			}
		}
	}
}

func TestConfigPages(t *testing.T) {
	body := "settings\n" + strings.Repeat("🎮", 4200) + "end"
	var combined strings.Builder
	for _, page := range configPages(card(blue, "Kenshi", body, "")) {
		text := page.Description
		if len(utf16.Encode([]rune(text))) > 4096 || !strings.HasPrefix(text, "```\n") || !strings.HasSuffix(text, "\n```") {
			t.Fatal("invalid Discord code block")
		}
		combined.WriteString(text[4 : len(text)-4])
	}
	if combined.String() != body {
		t.Fatal("incomplete config")
	}
}

func TestComputeConfigCLI(t *testing.T) {
	if _, err := exec.LookPath("pulumi"); err != nil {
		t.Skip("requires the Pulumi CLI")
	}
	dir := t.TempDir()
	t.Setenv("PULUMI_HOME", filepath.Join(dir, "home"))
	t.Setenv("PULUMI_BACKEND_URL", "file://"+dir)
	t.Setenv("PULUMI_CONFIG_PASSPHRASE", "local-test")
	t.Setenv("PULUMI_SKIP_UPDATE_CHECK", "true")
	if err := os.WriteFile(filepath.Join(dir, "Pulumi.yaml"), []byte("name: gaming-vultr\nruntime: nodejs\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("pulumi", "stack", "init", "test", "--non-interactive")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	s := service{providers: testProviders(t), stack: pulumi.Stack{Dir: dir, Name: "organization/gaming-vultr/test"}}
	check := func(scope, input string, color int, want string) {
		t.Helper()
		command := "set-config"
		if input == "" {
			command = "get-config"
		}
		msg := s.computeConfig(t.Context(), command, scope, input)
		if msg.Color != color || !strings.Contains(msg.Description, want) || strings.Contains(msg.Description, "test=password") || (input != "" && strings.Contains(msg.Description, "Default:")) {
			t.Fatalf("%s %s: %s %s", scope, input, msg.Title, msg.Description)
		}
	}
	check("kenshi", "", blue, "maxPlayers = 8 [Default]")
	check("kenshi", "maxPlayers=8", green, "Current:  8 [Configured]")
	check("kenshi", "maxPlayers=0", green, "Current:  0 [Configured]")
	check("kenshi", "maxPlayers", green, "Previous: 0 [Configured]")
	check("kenshi", "maxPlayers=invalid", green, "Current:  invalid [Configured]")
	check("kenshi", "maxPlayers=", green, "Current:  8 [Default]")
	check("kenshi", "maxPlayers=null", green, "Current:  null [Configured]")
	check("kenshi", `maxPlayers=""`, green, "Current:  8 [Default]")
	check("kenshi", "", blue, "maxPlayers = 8 [Default]")
	check("kenshi", "", blue, "serverPassword = Unset (required)")
	check("kenshi", "", blue, "ownerPassword = Unset (required)")
	check("kenshi", "serverPassword=test=password", green, "[Configured, Secret]")
	check("kenshi", "", blue, "serverPassword = ********")
	check("global", "plan=vx1-c-4c-8g-240s", green, "[Configured]")
	check("kenshi", "", blue, "vx1-c-4c-8g-240s [Inherited from global]")
	check("global", "baseStack=org/base/main", green, "[Configured]")
	check("global", "baseStack", green, "Unset (required)")
	check("global", "vultr:apiKey=test", red, "key=value")
	check("barotrauma", `adminSteamIds=["76561198000000000"]`, green, "[Configured]")
	check("barotrauma", "", blue, `["76561198000000000"]`)
	check("barotrauma", "queryPort=30000", green, "[Configured]")
	check("barotrauma", "gamePort=29000", green, "[Configured]")
	check("barotrauma", "queryPort=", green, "27016 [Default]")
	values, err := s.stack.Config(t.Context())
	if err != nil || !values["kenshi:serverPassword"].Secret || values["barotrauma:queryPort"].Value != "" || values["gaming-vultr:plan"].Value != "vx1-c-4c-8g-240s" {
		t.Fatal("unexpected stack config", err)
	}
}

func TestLaunchConfigFailure(t *testing.T) {
	dir := t.TempDir()
	cli := `#!/bin/sh
case "$1 $2" in
  "stack output") echo '{}' ;;
  "stack history") echo '[]' ;;
  up*)
    echo '{"diagnosticEvent":{"severity":"warning","message":"CONFIG_VALIDATION: ignore this warning"}}'
    echo '{"diagnosticEvent":{"severity":"error","message":"unrelated diagnostic"}}'
    printf '%s\n' '{"diagnosticEvent":{"severity":"error","message":"CONFIG_VALIDATION: kenshi:maxPlayers must be an integer.\nextra log data"}}'
    exit 1 ;;
  *) exit 2 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "pulumi"), []byte(cli), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	for _, tc := range []struct {
		user, guild  string
		privateAdmin bool
	}{
		{"player", "guild", false}, {"player", "", false}, {"admin", "guild", false}, {"admin", "", true},
	} {
		t.Run(tc.user+"/"+tc.guild, func(t *testing.T) {
			s := service{
				cfg:   Config{Admins: []string{"admin", "other"}},
				stack: pulumi.Stack{Dir: dir, Name: "org/gaming-vultr/test"},
			}
			recipients := map[string]int{}
			checkDetail := func(user string, msg *discordgo.MessageEmbed) {
				recipients[user]++
				if !strings.Contains(msg.Description, "kenshi:maxPlayers must be an integer.") || strings.Contains(msg.Description, "extra log data") {
					t.Fatalf("invalid admin detail: %s", msg.Description)
				}
			}
			s.dm = func(user string, msg *discordgo.MessageEmbed) error { checkDetail(user, msg); return nil }
			r := request{Command: "launch", Game: "kenshi", User: tc.user, Guild: tc.guild}
			reply := s.execute(t.Context(), r, func(*discordgo.MessageEmbed) {})
			if tc.privateAdmin {
				checkDetail(tc.user, reply)
			} else if !strings.Contains(reply.Title, "Invalid server configuration") || strings.Contains(reply.Description, "maxPlayers") || strings.Contains(reply.Description, "https://") {
				t.Fatalf("expected generic failure: %+v", reply)
			}
			if len(recipients) != 2 || recipients["admin"] != 1 || recipients["other"] != 1 {
				t.Fatal(recipients)
			}
		})
	}
}

// Package pulumi runs the Pulumi CLI against the configured compute stack.
package pulumi

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os/exec"
	"strings"
	"time"
)

type Stack struct {
	Name, Dir string
}

type Outputs struct {
	IP, Connect, GameName, InstanceID string
}

func (o Outputs) Running() bool {
	return o.IP != "" || o.Connect != "" || o.InstanceID != ""
}

func (p Stack) URL() string { return "https://app.pulumi.com/" + p.Name }

func (p Stack) command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "pulumi", append(args, "--stack", p.Name, "--non-interactive", "--color", "never")...)
	cmd.Dir = p.Dir
	cmd.Env = append(cmd.Environ(), "PULUMI_SKIP_UPDATE_CHECK=true")
	return cmd
}

func (p Stack) query(ctx context.Context, dest any, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	data, err := p.command(ctx, append(args, "--json")...).Output()
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dest)
}

func (p Stack) Outputs(ctx context.Context) (Outputs, error) {
	var out Outputs
	err := p.query(ctx, &out, "stack", "output")
	return out, err
}

// Only link an update if its message matches this Discord interaction.
func (p Stack) runURL(ctx context.Context, message string) string {
	var updates []struct {
		Message string
		Version int
	}
	if err := p.query(ctx, &updates, "stack", "history", "--page-size", "3"); err != nil {
		log.Printf("Pulumi history: %v", err)
	}
	for _, u := range updates {
		if strings.TrimSpace(u.Message) == message && u.Version > 0 {
			return fmt.Sprintf("%s/updates/%d", p.URL(), u.Version)
		}
	}
	return p.URL()
}

// Never forward raw engine events, resource inputs, or diagnostics to Discord.
func resourceStage(line []byte) string {
	var event struct {
		ResourcePreEvent *struct {
			Metadata struct{ Type string }
		}
	}
	if json.Unmarshal(line, &event) != nil || event.ResourcePreEvent == nil {
		return ""
	}
	kind := strings.ToLower(event.ResourcePreEvent.Metadata.Type)
	switch {
	case strings.Contains(kind, "firewall"):
		return "Network firewall"
	case strings.Contains(kind, "instance"):
		return "Game server instance"
	case strings.Contains(kind, "dynamic:resource"):
		return "Persistent game storage"
	}
	return ""
}

func (p Stack) Change(ctx context.Context, op, game, id string, progress func(string)) (string, error) {
	message := "Discord " + op + " " + id
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	cmd := p.command(ctx, op, "--yes", "--skip-preview", "--json", "--suppress-outputs", "--message", message)
	if game != "" {
		cmd.Env = append(cmd.Env, "GAME="+game)
	}
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return p.URL(), err
	}
	if err = cmd.Start(); err != nil {
		return p.URL(), err
	}
	reader := bufio.NewReader(pipe)
	seen := make(map[string]bool)
	for {
		line, readErr := reader.ReadBytes('\n')
		if stage := resourceStage(line); stage != "" && !seen[stage] {
			progress(stage)
			seen[stage] = true
		}
		if readErr != nil {
			break
		}
	}
	err = cmd.Wait()
	return p.runURL(ctx, message), err
}

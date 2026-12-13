package tests

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"on-demand-gaming/bot/internal/pulumi"
)

var stack = pulumi.Stack{Name: "org/gaming-vultr/test", Dir: "."}

// Engine events as `pulumi up --json` prints them, one JSON object per line.
const (
	firewallEvent = `{"resourcePreEvent":{"metadata":{"type":"vultr:index/firewallRule:FirewallRule","urn":"urn:pulumi:test::gaming-vultr::vultr:index/firewallRule:FirewallRule::ssh-0"}}}`
	instanceEvent = `{"resourcePreEvent":{"metadata":{"type":"vultr:index/instance:Instance","urn":"urn:pulumi:test::gaming-vultr::vultr:index/instance:Instance::asylum"}}}`
	tokenEvent    = `{"resourcePreEvent":{"metadata":{"type":"pulumi-nodejs:dynamic:Resource","urn":"urn:pulumi:test::gaming-vultr::pulumi-nodejs:dynamic:Resource::guest-shutdown"}}}`
	storageEvent  = `{"resourcePreEvent":{"metadata":{"type":"pulumi-nodejs:dynamic:Resource","urn":"urn:pulumi:test::gaming-vultr::pulumi-nodejs:dynamic:Resource::game-data"}}}`
)

func TestLaunchProgressNamesEachStageOnceInOrder(t *testing.T) {
	newFakePulumi(t, map[string]reply{
		"up": {stdout: lines(tokenEvent, firewallEvent, firewallEvent, instanceEvent, storageEvent)},
	})

	var stages []string
	_, err := stack.Change(t.Context(), "up", "kenshi", "123", func(stage string) { stages = append(stages, stage) })

	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Network firewall", "Game server instance", pulumi.StorageStage}
	if !slices.Equal(stages, want) {
		t.Fatalf("progress stages = %q, want %q", stages, want)
	}
}

func TestLaunchPassesTheGameOnlyToUp(t *testing.T) {
	fake := newFakePulumi(t, nil)

	stack.Change(t.Context(), "up", "kenshi", "1", func(string) {})
	stack.Change(t.Context(), "destroy", "", "2", func(string) {})

	// Each Change runs the operation, then `stack history` to find the run link.
	if games := fake.games(); !slices.Equal(games, []string{"kenshi", "", "", ""}) {
		t.Fatalf("GAME per call = %q", games)
	}
}

func TestConfigValidationFailureCarriesOnlyItsFirstLine(t *testing.T) {
	newFakePulumi(t, map[string]reply{"up": {exit: 1, stdout: lines(
		// Warnings and unmarked errors must not be mistaken for the validation message.
		`{"diagnosticEvent":{"severity":"warning","message":"CONFIG_VALIDATION: just a warning"}}`,
		`{"diagnosticEvent":{"severity":"error","message":"some other error"}}`,
		`{"diagnosticEvent":{"severity":"error","message":"CONFIG_VALIDATION: kenshi:maxPlayers must be an integer.\n    at stack trace"}}`,
	)}})

	_, err := stack.Change(t.Context(), "up", "kenshi", "1", func(string) {})

	var failure *pulumi.ConfigError
	if !errors.As(err, &failure) {
		t.Fatalf("want a ConfigError, got %v", err)
	}
	if failure.Message != "kenshi:maxPlayers must be an integer." {
		t.Fatalf("message = %q", failure.Message)
	}
}

func TestOtherFailuresStayGeneric(t *testing.T) {
	newFakePulumi(t, map[string]reply{"up": {exit: 1, stdout: lines(
		`{"diagnosticEvent":{"severity":"error","message":"Vultr API returned 500"}}`,
	)}})

	_, err := stack.Change(t.Context(), "up", "kenshi", "1", func(string) {})

	var failure *pulumi.ConfigError
	if err == nil || errors.As(err, &failure) {
		t.Fatalf("want a plain error, got %v", err)
	}
}

func TestRunLinkPointsAtTheUpdateThisRequestStarted(t *testing.T) {
	newFakePulumi(t, map[string]reply{
		// Newest first, as Pulumi lists them. Version 8 belongs to a different request.
		"stack history": {stdout: `[{"Message":"Discord up 999","Version":8},{"Message":"Discord up 123","Version":7}]`},
	})

	link, _ := stack.Change(t.Context(), "up", "kenshi", "123", func(string) {})
	if link != stack.URL()+"/updates/7" {
		t.Fatalf("link = %q", link)
	}

	link, _ = stack.Change(t.Context(), "up", "kenshi", "555", func(string) {})
	if link != stack.URL() {
		t.Fatalf("an unmatched request should link the stack, got %q", link)
	}
}

func TestSecretValuesTravelOnStdinNotTheCommandLine(t *testing.T) {
	fake := newFakePulumi(t, nil)

	err := stack.SetConfig(t.Context(), "kenshi:ownerPassword", &pulumi.ConfigValue{Value: "hunter2", Secret: true})

	if err != nil {
		t.Fatal(err)
	}
	call := fake.calls()[0]
	if !strings.HasPrefix(call, "config set kenshi:ownerPassword --secret ") || strings.Contains(call, "hunter2") {
		t.Fatalf("command line = %q", call)
	}
	if fake.lastStdin() != "hunter2" {
		t.Fatalf("stdin = %q", fake.lastStdin())
	}
}

func TestPlainValuesAreNotStoredAsSecrets(t *testing.T) {
	fake := newFakePulumi(t, nil)

	stack.SetConfig(t.Context(), "kenshi:maxPlayers", &pulumi.ConfigValue{Value: "12"})

	if call := fake.calls()[0]; !strings.HasPrefix(call, "config set kenshi:maxPlayers --plaintext ") {
		t.Fatalf("command line = %q", call)
	}
}

func TestUnsettingAValueRemovesTheKey(t *testing.T) {
	fake := newFakePulumi(t, nil)

	stack.SetConfig(t.Context(), "kenshi:maxPlayers", nil)

	if call := fake.calls()[0]; !strings.HasPrefix(call, "config rm kenshi:maxPlayers ") {
		t.Fatalf("command line = %q", call)
	}
}

func TestOutputsOfADestroyedStackMeanOffline(t *testing.T) {
	newFakePulumi(t, map[string]reply{"stack output": {stdout: `{}`}})

	out, err := stack.Outputs(t.Context())

	if err != nil || out.Running() {
		t.Fatalf("outputs = %+v, err = %v", out, err)
	}
}

func lines(events ...string) string { return strings.Join(events, "\n") + "\n" }

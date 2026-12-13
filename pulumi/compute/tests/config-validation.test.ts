// Bad config must stop a launch with a ConfigValidationError. The bot forwards that message
// to admins, so it has to name the setting and must never repeat the value that was entered.
import assert from "node:assert/strict";
import { selectGame } from "../games";
import { setConfig } from "./helpers";

const kenshiPasswords = { "kenshi:serverPassword": "join", "kenshi:ownerPassword": "owner" };

/** Asserts that `game` rejects `config` with a marked message containing `expected`. */
function assertRejected(game: string | undefined, config: Record<string, string>, expected: string) {
  setConfig(config);
  assert.throws(() => selectGame(game), (error: Error) => {
    assert.match(error.message, /^CONFIG_VALIDATION: /, "the bot only recognizes marked messages");
    assert.ok(error.message.includes(expected), `"${error.message}" should mention "${expected}"`);
    for (const value of Object.values(config)) {
      if (value.length > 3) {
        assert.ok(!error.message.includes(value), `"${error.message}" repeats the entered value "${value}"`);
      }
    }
    return true;
  });
}

describe("Config validation", () => {
  it("rejects a launch without a supported game", () => {
    assertRejected(undefined, {}, "GAME=barotrauma");
    assertRejected("minecraft", {}, "Unsupported game");
  });

  it("names the setting when a number, boolean or list is malformed", () => {
    assertRejected("kenshi", { ...kenshiPasswords, "kenshi:gamePort": "12/invalid" }, "kenshi:gamePort");
    assertRejected("kenshi", { ...kenshiPasswords, "kenshi:openWorld": "maybe-not" }, "kenshi:openWorld");
    assertRejected("barotrauma", { "barotrauma:publicServer": "12/invalid" }, "barotrauma:publicServer");
    assertRejected("barotrauma", { "barotrauma:adminSteamIds": "12/invalid" }, "barotrauma:adminSteamIds");
  });

  it("rejects out of range values", () => {
    assertRejected("kenshi", { ...kenshiPasswords, "kenshi:gamePort": "65536" }, "kenshi:gamePort");
    assertRejected("kenshi", { ...kenshiPasswords, "kenshi:maxPlayers": "257" }, "kenshi:maxPlayers");
    assertRejected("barotrauma", { "barotrauma:gamePort": "27016" }, "gamePort and queryPort");
    assertRejected("kenshi", { ...kenshiPasswords, "kenshi:saveProfile": "My Save" }, "kenshi:saveProfile");
  });

  it("requires Barotrauma admin IDs to be quoted SteamID64s, which keeps all 17 digits", () => {
    // Unquoted, YAML and JSON parse this as a number and lose the last digits.
    assertRejected("barotrauma", { "barotrauma:adminSteamIds": "[76561198000000000]" }, "quoted SteamID64");
  });

  it("requires a Kenshi world password unless the world is open, and always an owner password", () => {
    assertRejected("kenshi", { "kenshi:ownerPassword": "owner" }, "kenshi:serverPassword is required");
    assertRejected("kenshi", { "kenshi:serverPassword": "join" }, "kenshi:ownerPassword is required");
    assertRejected("kenshi", { "kenshi:openWorld": "true" }, "kenshi:ownerPassword is required");

    setConfig({ "kenshi:openWorld": "true", "kenshi:ownerPassword": "owner" });
    assert.doesNotThrow(() => selectGame("kenshi"));
  });
});

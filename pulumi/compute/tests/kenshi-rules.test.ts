// kenshi-rules runs before every Kenshi start and writes the configured passwords into the
// world's rules.txt, which the Shared Wastelands server reads.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { cloudInitFile, hasPython } from "./helpers";

describe("kenshi-rules", () => {
  const homes: string[] = [];
  before(function () {
    if (!hasPython()) this.skip();
  });
  afterEach(() => { homes.splice(0).forEach(home => fs.rmSync(home, { recursive: true })); });

  /**
   * Runs kenshi-rules with `passwords` as /etc/kenshi/passwords.json, against a world whose
   * rules.txt holds `existing` (or no rules.txt when undefined). Returns the resulting rules.txt.
   */
  function runRules(passwords: { world: string; owner: string }, existing: string | undefined): string {
    const home = fs.mkdtempSync(path.join(os.tmpdir(), "kenshi-rules-"));
    homes.push(home);
    const world = path.join(home, "worlds", "wasteland");
    fs.mkdirSync(world, { recursive: true });
    if (existing !== undefined) fs.writeFileSync(path.join(world, "rules.txt"), existing);

    // The script reads a fixed path, so point it at a temporary copy of the passwords file.
    const passwordsFile = path.join(home, "passwords.json");
    fs.writeFileSync(passwordsFile, JSON.stringify(passwords));
    const script = cloudInitFile("games/kenshi/cloud-init.yaml", "/usr/local/bin/kenshi-rules")
      .replace("/etc/kenshi/passwords.json", passwordsFile);
    fs.writeFileSync(path.join(home, "kenshi-rules.py"), script);

    execFileSync("python3", ["-I", path.join(home, "kenshi-rules.py")], { env: { HOME: home } });
    return fs.readFileSync(path.join(world, "rules.txt"), "utf8");
  }

  it("gives a new profile a rules.txt with both passwords", () => {
    const rules = runRules({ world: "join", owner: "owner" }, undefined);

    assert.equal(rules, "world password = join\nowner password = owner\n");
  });

  it("replaces the passwords and keeps the mod's other rules", () => {
    const rules = runRules({ world: "new", owner: "owner" },
      "max players = 4\nWorld  Password = old\nowner password = old-owner\nworld password = duplicate\n");

    assert.equal(rules, "max players = 4\nworld password = new\nowner password = owner\nworld password = new\n");
  });

  it("writes an empty world password line for an open world, which the server reads as open", () => {
    const rules = runRules({ world: "", owner: "owner" }, "world password = old\n");

    assert.equal(rules, "world password =\nowner password = owner\n");
  });
});

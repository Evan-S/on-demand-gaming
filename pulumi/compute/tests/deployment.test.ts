// What a launch creates for each game: firewall, user data and the server's settings files.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { shutdownPort } from "../guest-shutdown";
import { deploy, type Deployment } from "./helpers";

/** The ports open to everyone, as "protocol/port/ipType", from the Vultr firewall rules. */
function publicPorts(firewallRules: Deployment["firewallRules"]): string[] {
  return firewallRules.filter(rule => rule.port !== "22").map(rule => `${rule.protocol}/${rule.port}/${rule.ipType}`).sort();
}

describe("Firewall", () => {
  it("opens Barotrauma's two UDP ports and the shutdown listener, in Vultr and in UFW", async () => {
    const { firewallRules, cloudConfig } = await deploy("barotrauma", {
      "barotrauma:gamePort": "28000",
      "barotrauma:queryPort": "28001",
    });

    assert.deepEqual(publicPorts(firewallRules), [
      `tcp/${shutdownPort}/v4`, "udp/28000/v4", "udp/28000/v6", "udp/28001/v4", "udp/28001/v6",
    ]);
    for (const port of ["28000/udp", "28001/udp", `${shutdownPort}/tcp`]) {
      assert.ok(cloudConfig.runcmd.includes(`ufw allow ${port}`), `UFW should allow ${port}`);
    }
  });

  it("opens Kenshi's UDP port and the shutdown listener, and connects players to it", async () => {
    const { firewallRules, outputs } = await deploy("kenshi", { "kenshi:gamePort": "28020" });

    assert.deepEqual(publicPorts(firewallRules), [`tcp/${shutdownPort}/v4`, "udp/28020/v4", "udp/28020/v6"]);
    assert.equal(outputs.connect, "192.0.2.1:28020");
  });

  it("only opens SSH to the configured admin addresses", async () => {
    const { firewallRules } = await deploy("kenshi");

    const ssh = firewallRules.filter(rule => rule.port === "22");
    assert.deepEqual(ssh.map(rule => `${rule.subnet}/${rule.subnetSize}`), ["192.0.2.0/24"]);
  });
});

describe("Graceful shutdown setup", () => {
  it("gives the shutdown token to both the guest and the attachment that uses it on destroy", async () => {
    const { files, attachment } = await deploy("kenshi");

    assert.equal(files["/etc/game-shutdown/token"], "test-token");
    assert.equal(attachment.shutdownToken.value ?? attachment.shutdownToken, "test-token");
    assert.equal(attachment.guestAddress, `192.0.2.1:${shutdownPort}`);
  });

  it("writes a stop script that stops the deployed game and unmounts its volume", async () => {
    const { files } = await deploy("barotrauma");

    const stop = files["/usr/local/sbin/game-stop"];
    assert.match(stop, /systemctl stop barotrauma\.service/);
    assert.match(stop, /umount \/home\/baro/);
    assert.match(stop, /umount \/srv\/game-data/);
  });

  it("lets Kenshi save before systemd clears leftover Wine helpers", async () => {
    const { files } = await deploy("kenshi");
    const unit = files["/etc/systemd/system/kenshi.service"];
    assert.match(unit, /^ExecStop=\/usr\/local\/bin\/kenshi-stop$/m);
    assert.match(unit, /^TimeoutStopSec=90$/m);
    assert.match(unit, /^KillMode=mixed$/m);
    assert.match(files["/usr/local/bin/kenshi-stop"], /stop\.request[\s\S]+tail --pid="\$MAINPID"/);
  });
});

describe("Game settings", () => {
  it("reach Barotrauma's environment file intact", async () => {
    const { files } = await deploy("barotrauma", {
      "barotrauma:serverName": "Deep: #1",
      "barotrauma:serverPassword": "pass: #word",
      "barotrauma:adminSteamIds": '["76561198000000000"]',
    });

    const env = files["/etc/barotrauma/server.env"];
    // Colons and hashes would break the YAML if values were substituted before parsing.
    assert.match(env, /^BARO_NAME="Deep: #1"$/m);
    assert.match(env, /^BARO_PASSWORD="pass: #word"$/m);
    assert.match(env, /^BARO_ADMIN_STEAM_IDS="76561198000000000"$/m);
  });

  it("reach Kenshi's passwords file, with an empty world password for an open world", async () => {
    const locked = await deploy("kenshi", { "kenshi:serverPassword": "join: #x" });
    assert.deepEqual(JSON.parse(locked.files["/etc/kenshi/passwords.json"]), { world: "join: #x", owner: "owner" });

    const open = await deploy("kenshi", { "kenshi:openWorld": "true" });
    assert.deepEqual(JSON.parse(open.files["/etc/kenshi/passwords.json"]), { world: "", owner: "owner" });
  });

  it("mount each game's own save profile from the shared volume", async () => {
    const { files } = await deploy("kenshi", { "kenshi:saveProfile": "sandbox" });

    const mount = files["/usr/local/sbin/game-data-mount"];
    assert.match(mount, /virtio-mount-1/);
    assert.match(mount, /profile=sandbox/);
    assert.match(mount, /profile_path="\/games\/kenshi\/\$profile"/);
  });

  it("let a game's plan override the shared plan, which overrides the default", async () => {
    assert.equal((await deploy("kenshi")).instance.plan, "vx1-c-2c-4g-120s");

    const shared = { "gaming-vultr:plan": "vx1-m-2c-16g-120s" };
    assert.equal((await deploy("kenshi", shared)).instance.plan, "vx1-m-2c-16g-120s");

    const override = { ...shared, "kenshi:plan": "vx1-g-2c-8g-120s" };
    assert.equal((await deploy("kenshi", override)).instance.plan, "vx1-g-2c-8g-120s");
    assert.equal((await deploy("barotrauma", override)).instance.plan, "vx1-m-2c-16g-120s");
  });
});

describe("User data", () => {
  it("only contains valid bash scripts", async () => {
    for (const game of ["barotrauma", "kenshi"]) {
      const { files } = await deploy(game);
      for (const [path, content] of Object.entries(files)) {
        if (content.startsWith("#!/bin/bash")) {
          assert.doesNotThrow(() => execFileSync("bash", ["-n", "-c", content], { stdio: "pipe" }), `${game} ${path}`);
        }
      }
    }
  });
});

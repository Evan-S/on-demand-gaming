const { test } = require("node:test");
const assert = require("node:assert/strict");
const { execFileSync } = require("node:child_process");
const yaml = require("js-yaml");
const pulumi = require("@pulumi/pulumi");

async function launch(game, settings) {
  const resources = [];
  await pulumi.runtime.setMocks({
    call: () => ({ id: "1", locations: ["sea"], monthlyCost: 1 }),
    newResource: ({ name, type, inputs }) => {
      if (type === "pulumi:pulumi:StackReference") {
        return { id: name, state: { outputs: {
          region: "sea", storageId: "volume", storageMountId: "mount-1", sshKeyId: "key",
        } } };
      }
      resources.push({ type, inputs });
      return { id: name, state: { ...inputs, mainIp: "192.0.2.1", v6MainIp: "2001:db8::1" } };
    },
  }, "gaming-vultr", "test");
  pulumi.runtime.setAllConfig({
    "gaming-vultr:baseStack": "test/base/test",
    "gaming-vultr:adminCidrs": '["192.0.2.0/24"]',
    "gaming-vultr:game": "ignored",
    "gaming-vultr:maxPlayers": "2",
    "barotrauma:saveProfile": "campaign",
    "kenshi:saveProfile": "sandbox",
    "kenshi:serverPassword": "default-join",
    "kenshi:ownerPassword": "default-owner",
    ...settings,
  });
  delete require.cache[require.resolve("./bin/index")];
  const previous = process.env.GAME;
  process.env.GAME = game;
  let outputs;
  try {
    outputs = await pulumi.runtime.runInPulumiStack(async () => require("./bin/index"));
  } finally {
    if (previous === undefined) delete process.env.GAME;
    else process.env.GAME = previous;
    await pulumi.runtime.disconnect();
  }
  assert.equal(outputs.gameName, game);
  assert.equal(outputs.instanceId, "asylum");
  const instances = resources.filter(r => r.type.endsWith(":Instance"));
  assert.equal(instances.length, 1);
  const instance = instances[0].inputs;
  const rules = resources.filter(r => r.type.endsWith(":FirewallRule")).map(r => r.inputs);
  assert.ok(rules.every(rule => rule.firewallGroupId === instance.firewallGroupId));
  const ssh = rules.find(rule => rule.port === "22");
  assert.equal(ssh.subnet, "192.0.2.0");
  assert.equal(ssh.subnetSize, 24);

  const data = instance.userData.value ?? instance.userData;
  assert.ok(data.startsWith("#cloud-config\n"));
  assert.doesNotMatch(data, /{{[A-Z_]+}}/);
  const config = yaml.load(data);
  const scripts = Object.fromEntries(config.write_files.map(file => [file.path, file.content]));
  for (const script of Object.values(scripts)) {
    if (script.startsWith("#!/bin/bash")) execFileSync("bash", ["-n", "-c", script], { stdio: "inherit" });
  }
  const mount = scripts["/usr/local/sbin/game-data-mount"];
  assert.ok(mount.includes("virtio-mount-1"));
  assert.ok(mount.includes(game === "kenshi" ? "profile=sandbox" : "profile=campaign"));
  assert.ok(mount.includes(`/games/${instance.tags[0]}/$profile`));
  return { instance, outputs, rules, data, scripts, config };
}

test("Barotrauma uses namespaced settings and opens only its configured UDP ports", async () => {
  const { instance, outputs, rules, scripts, config } = await launch("barotrauma", {
    "barotrauma:gamePort": "28000",
    "barotrauma:maxPlayers": "12",
    "barotrauma:serverName": "Dive",
    "barotrauma:publicServer": "false",
    "barotrauma:queryPort": "28010",
    "barotrauma:serverPassword": "test: #password",
    "barotrauma:adminSteamIds": '["76561197960265729"]',
  });
  assert.equal(instance.tags[0], "barotrauma");
  assert.equal(instance.plan, "vx1-c-2c-4g-120s");
  assert.equal(typeof instance.userData.value, "string"); // Pulumi secret wrapper
  assert.equal(outputs.connect, "192.0.2.1:28000");
  assert.equal(rules.length, 5);
  for (const port of ["28000", "28010"]) {
    const allowed = rules.filter(r => r.protocol === "udp" && r.port === port);
    assert.deepEqual(allowed.map(r => r.ipType).sort(), ["v4", "v6"]);
    assert.ok(config.runcmd.includes(`ufw allow ${port}/udp`));
  }
  const env = scripts["/etc/barotrauma/server.env"];
  assert.ok(env.includes('BARO_NAME="Dive"'));
  assert.ok(env.includes("BARO_MAXPLAYERS=12"));
  assert.ok(env.includes("BARO_PUBLIC=false"));
  assert.ok(env.includes('BARO_PASSWORD="test: #password"'));
  assert.ok(env.includes("BARO_PORT=28000"));
  assert.ok(env.includes("BARO_QUERYPORT=28010"));
  assert.ok(env.includes('BARO_ADMIN_STEAM_IDS="76561197960265729"'));
  assert.ok(scripts["/usr/local/sbin/game-profile-migrate"]);
  assert.ok(scripts["/etc/systemd/system/barotrauma.service"]);
});

test("Kenshi launches Shared Wastelands with its own profile, passwords and UDP port", async () => {
  const { instance, outputs, rules, data, scripts, config } = await launch("kenshi", {
    "barotrauma:gamePort": "-1",
    "kenshi:gamePort": "28020",
    "kenshi:maxPlayers": "12",
    "kenshi:serverPassword": "join: #test",
    "kenshi:ownerPassword": "owner-only",
  });
  assert.equal(instance.tags[0], "kenshi");
  assert.equal(instance.plan, "vx1-c-2c-4g-120s");
  assert.equal(typeof instance.userData.value, "string");
  assert.equal(outputs.connect, "192.0.2.1:28020");
  assert.equal(rules.length, 3);
  const allowed = rules.filter(r => r.protocol === "udp" && r.port === "28020");
  assert.deepEqual(allowed.map(r => r.ipType).sort(), ["v4", "v6"]);
  assert.ok(config.runcmd.includes("ufw allow 28020/udp"));
  assert.ok(config.runcmd.includes("systemctl enable --now --no-block kenshi.service"));
  assert.ok(config.packages.includes("wine64"));
  assert.deepEqual(JSON.parse(scripts["/etc/kenshi/passwords.json"]), {
    world: "join: #test", owner: "owner-only",
  });
  assert.match(scripts["/usr/local/bin/kenshi-start"], /--port 28020 --max-connected 12 --keep-running --no-router/);
  assert.match(scripts["/usr/local/bin/kenshi-stop"], /stop\.request/);
  const service = scripts["/etc/systemd/system/kenshi.service"];
  assert.match(service, /game-data-mount[\s\S]*kenshi-build[\s\S]*kenshi-rules[\s\S]*kenshi-start/);
  assert.doesNotMatch(data, /barotrauma|steamcmd|BARO_|placeholder/i);
});

test("Kenshi defaults match Join by Address", async () => {
  const { outputs, scripts } = await launch("kenshi", {});
  assert.equal(outputs.connect, "192.0.2.1:7777");
  assert.deepEqual(JSON.parse(scripts["/etc/kenshi/passwords.json"]), { world: "default-join", owner: "default-owner" });
  assert.match(scripts["/usr/local/bin/kenshi-start"], /--max-connected 8/);
});

test("Kenshi open worlds write an empty world password and ignore a configured one", async () => {
  const { scripts } = await launch("kenshi", { "kenshi:openWorld": "true" });
  assert.deepEqual(JSON.parse(scripts["/etc/kenshi/passwords.json"]), { world: "", owner: "default-owner" });
});

test("Kenshi requires a world password unless the world is open", () => {
  const { selectGame } = require("./bin/games");
  for (const settings of [{}, { "kenshi:openWorld": "false" }]) {
    pulumi.runtime.setAllConfig({ "kenshi:ownerPassword": "owner", ...settings });
    assert.throws(() => selectGame("kenshi"), /CONFIG_VALIDATION: kenshi:serverPassword is required unless kenshi:openWorld is true/);
  }
});

test("Kenshi always requires an owner password", () => {
  const { selectGame } = require("./bin/games");
  for (const settings of [{ "kenshi:serverPassword": "join" }, { "kenshi:openWorld": "true" }]) {
    pulumi.runtime.setAllConfig(settings);
    assert.throws(() => selectGame("kenshi"), /CONFIG_VALIDATION: kenshi:ownerPassword is required/);
  }
});

test("both games inherit the shared plan unless overridden individually", async () => {
  const shared = { "gaming-vultr:plan": "vx1-m-2c-16g-120s" };
  assert.equal((await launch("kenshi", shared)).instance.plan, shared["gaming-vultr:plan"]);
  assert.equal((await launch("barotrauma", shared)).instance.plan, shared["gaming-vultr:plan"]);

  const overrides = {
    ...shared,
    "kenshi:plan": "vx1-g-2c-8g-120s",
    "barotrauma:plan": "vx1-c-2c-4g-120s",
  };
  for (const name of ["kenshi", "barotrauma"]) {
    const { instance } = await launch(name, overrides);
    assert.equal(instance.plan, overrides[`${name}:plan`]);
  }
});

test("invalid Kenshi ports and player counts are rejected", () => {
  const { selectGame } = require("./bin/games");
  pulumi.runtime.setAllConfig({ "kenshi:gamePort": "65536", "kenshi:openWorld": "true", "kenshi:ownerPassword": "owner" });
  assert.throws(() => selectGame("kenshi"), /kenshi:gamePort/);
  pulumi.runtime.setAllConfig({ "kenshi:maxPlayers": "257", "kenshi:openWorld": "true", "kenshi:ownerPassword": "owner" });
  assert.throws(() => selectGame("kenshi"), /kenshi:maxPlayers/);
});

test("a launch requires a supported game even with a saved game setting", () => {
  const { selectGame } = require("./bin/games");
  pulumi.runtime.setAllConfig({ "gaming-vultr:game": "barotrauma" });
  assert.throws(() => selectGame(undefined), /GAME=barotrauma/);
  assert.throws(() => selectGame("unknown"), /Unsupported game/);
});

test("invalid Barotrauma ports and Steam IDs are rejected", () => {
  const { selectGame } = require("./bin/games");
  pulumi.runtime.setAllConfig({ "barotrauma:gamePort": "65536" });
  assert.throws(() => selectGame("barotrauma"), /valid ports/);
  pulumi.runtime.setAllConfig({ "barotrauma:adminSteamIds": "[76561197960265729]" });
  assert.throws(() => selectGame("barotrauma"), /quoted SteamID64/);
});

test("bad config produces a marked diagnostic without echoing the input", () => {
  const { selectGame } = require("./bin/games");
  const { ConfigValidationError } = require("./bin/config-validation");
  for (const [game, key] of [
    ["kenshi", "gamePort"], ["kenshi", "saveProfile"], ["kenshi", "openWorld"], ["barotrauma", "publicServer"],
    ["barotrauma", "adminSteamIds"], ["barotrauma", "maxPlayers"],
  ]) {
    pulumi.runtime.setAllConfig({ "kenshi:serverPassword": "join", "kenshi:ownerPassword": "owner", [`${game}:${key}`]: "12/invalid" });
    assert.throws(() => selectGame(game), err => {
      assert.ok(err instanceof ConfigValidationError);
      assert.ok(pulumi.RunError.isInstance(err));
      assert.match(err.message, /^CONFIG_VALIDATION: /);
      assert.ok(err.message.includes(key));
      assert.ok(!err.message.includes("12/invalid"));
      return true;
    });
  }
});

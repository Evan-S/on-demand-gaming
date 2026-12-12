import * as fs from "fs";
import * as path from "path";
import * as pulumi from "@pulumi/pulumi";
import * as vultr from "@ediri/vultr";

// ---------------------------------------------------------------------------
// Config
// ---------------------------------------------------------------------------
const cfg = new pulumi.Config();

const region = cfg.get("region") ?? "ewr"; // VX1 is only in some regions
const plan = cfg.get("plan") ?? "vx1-g-4c-16g-240s"; // -<N>s = local NVMe boot
const osName = cfg.get("osName") ?? "Ubuntu 24.04 LTS x64"; // cloud-init assumes 24.04
const label = cfg.get("label") ?? "barotrauma";
const sshPublicKey = cfg.require("sshPublicKey");
const adminCidrs = cfg.getObject<string[]>("adminCidrs") ?? ["0.0.0.0/0"];

const serverName = cfg.get("serverName") ?? "The Asylum";
const serverPassword = cfg.getSecret("serverPassword") ?? pulumi.secret("asdf");
const maxPlayers = cfg.getNumber("maxPlayers") ?? 8;
const publicServer = cfg.getBoolean("publicServer") ?? false;
const gamePort = cfg.getNumber("gamePort") ?? 27015;
const queryPort = cfg.getNumber("queryPort") ?? 27016;
const enableBackups = cfg.getBoolean("enableBackups") ?? false;

// ---------------------------------------------------------------------------
// Checks
// ---------------------------------------------------------------------------
if (!/^vx1-[a-z]-\d+c-\d+g-\d+s$/.test(plan)) {
  throw new Error(
    `plan "${plan}": use a VX1 plan with local storage (e.g. vx1-g-4c-16g-240s). ` +
      `Block-storage-only VX1 plans need a bootable volume and can't take a startup script.`,
  );
}

// Values go into a systemd EnvironmentFile and a bash script, so keep them plain.
const unsafe = /["\\\n$`]/;
if (unsafe.test(serverName)) {
  throw new Error("serverName can't contain quotes, backslashes, $, backticks or newlines.");
}
serverPassword.apply((p) => {
  if (unsafe.test(p)) {
    throw new Error("serverPassword can't contain quotes, backslashes, $, backticks or newlines.");
  }
});

// ---------------------------------------------------------------------------
// Lookups
// ---------------------------------------------------------------------------
const os = vultr.getOsOutput({ filters: [{ name: "name", values: [osName] }] });

const planInfo = vultr.getPlanOutput({ filters: [{ name: "id", values: [plan] }] });
planInfo.locations.apply((locs) => {
  if (!locs.includes(region)) {
    throw new Error(`Plan ${plan} isn't offered in ${region}. Offered in: ${locs.join(", ")}`);
  }
});

// ---------------------------------------------------------------------------
// SSH key + firewall
// ---------------------------------------------------------------------------
const sshKey = new vultr.SSHKey("admin", {
  name: `${label}-admin`,
  sshKey: sshPublicKey.trim(),
});

const fw = new vultr.FirewallGroup("baro", { description: `${label} firewall` });

adminCidrs.forEach((cidr, i) => {
  const [subnet, size] = cidr.split("/");
  new vultr.FirewallRule(`ssh-${i}`, {
    firewallGroupId: fw.id,
    protocol: "tcp",
    ipType: "v4",
    subnet,
    subnetSize: Number(size ?? 32),
    port: "22",
    notes: "ssh",
  });
});

new vultr.FirewallRule("game-v4", {
  firewallGroupId: fw.id,
  protocol: "udp",
  ipType: "v4",
  subnet: "0.0.0.0",
  subnetSize: 0,
  port: `${gamePort}:${queryPort}`,
  notes: "barotrauma",
});

new vultr.FirewallRule("game-v6", {
  firewallGroupId: fw.id,
  protocol: "udp",
  ipType: "v6",
  subnet: "::",
  subnetSize: 0,
  port: `${gamePort}:${queryPort}`,
  notes: "barotrauma",
});

// ---------------------------------------------------------------------------
// Instance
// ---------------------------------------------------------------------------
const template = fs.readFileSync(path.join(__dirname, "cloud-init.yaml"), "utf8");

const userData = serverPassword.apply((pw) =>
  template
    .split("{{SERVER_NAME}}").join(serverName)
    .split("{{SERVER_PASSWORD}}").join(pw)
    .split("{{MAX_PLAYERS}}").join(String(maxPlayers))
    .split("{{PUBLIC_SERVER}}").join(String(publicServer))
    .split("{{GAME_PORT}}").join(String(gamePort))
    .split("{{QUERY_PORT}}").join(String(queryPort)),
);

const instance = new vultr.Instance(
  "baro",
  {
    region,
    plan,
    osId: os.id.apply(Number),
    label,
    hostname: label,
    sshKeyIds: [sshKey.id],
    firewallGroupId: fw.id,
    enableIpv6: true,
    activationEmail: false,
    backups: enableBackups ? "enabled" : "disabled",
    backupsSchedule: enableBackups ? { type: "daily", hour: 9 } : undefined, // 9 UTC ≈ 4am ET
    tags: ["barotrauma", "game-server"],
    userData,
  },
  {
    // cloud-init only runs on first boot. Change settings later in
    // /etc/barotrauma/server.env on the box instead of rebuilding it.
    ignoreChanges: ["userData"],
  },
);

// ---------------------------------------------------------------------------
// Outputs
// ---------------------------------------------------------------------------
export const ip = instance.mainIp;
export const ipv6 = instance.v6MainIp;
export const connect = pulumi.interpolate`${instance.mainIp}:${gamePort}`;
export const ssh = pulumi.interpolate`ssh root@${instance.mainIp}`;
export const monthlyCostUsd = planInfo.monthlyCost;

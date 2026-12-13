import * as fs from "fs";
import * as path from "path";
import * as pulumi from "@pulumi/pulumi";
import * as vultr from "@ediri/vultr";
import { BlockStorageAttachment } from "./block-storage-attachment";

// ---------------------------------------------------------------------------
// Config
// ---------------------------------------------------------------------------
const cfg = new pulumi.Config();
const stackName = pulumi.getStack();

const base = new pulumi.StackReference(cfg.require("baseStack"));
const region = base.requireOutput("region") as pulumi.Output<string>;
const storageId = base.requireOutput("storageId") as pulumi.Output<string>;
const storageMountId = base.requireOutput("storageMountId") as pulumi.Output<string>;
const sshKeyId = base.requireOutput("sshKeyId") as pulumi.Output<string>;
const firewallGroupId = base.requireOutput("firewallGroupId") as pulumi.Output<string>;
const gamePort = base.requireOutput("gamePort") as pulumi.Output<number>;
const queryPort = base.requireOutput("queryPort") as pulumi.Output<number>;
const plan = cfg.get("plan") ?? "vx1-g-2c-8g-120s"; // -<N>s = local NVMe boot
const osName = cfg.get("osName") ?? "Ubuntu 24.04 LTS x64"; // cloud-init assumes 24.04

const serverName = cfg.get("serverName") ?? "The Asylum";
const serverPassword = cfg.getSecret("serverPassword") ?? pulumi.secret("asdf");
const maxPlayers = cfg.getNumber("maxPlayers") ?? 8;
const publicServer = cfg.getBoolean("publicServer") ?? true;
const enableBackups = cfg.getBoolean("enableBackups") ?? false;
const saveProfile = cfg.get("saveProfile") ?? "default";

// ---------------------------------------------------------------------------
// Checks
// ---------------------------------------------------------------------------
if (!/^vx1-[a-z]-\d+c-\d+g-\d+s$/.test(plan)) {
  throw new Error(
    `plan "${plan}": use a VX1 plan with local storage (e.g. vx1-g-2c-8g-120s). ` +
      `Block-storage-only VX1 plans need a bootable volume and can't take a startup script.`,
  );
}

// Values go into a systemd EnvironmentFile and a bash script, so keep them plain.
const unsafe = /["\\\n$`]/;
if (unsafe.test(serverName)) {
  throw new Error("serverName can't contain quotes, backslashes, $, backticks or newlines.");
}
if (!/^[a-z0-9][a-z0-9-]{0,62}$/.test(saveProfile)) {
  throw new Error("saveProfile must be 1–63 lowercase letters, digits, or hyphens and start with a letter or digit.");
}

// ---------------------------------------------------------------------------
// Lookups
// ---------------------------------------------------------------------------
const os = vultr.getOsOutput({ filters: [{ name: "name", values: [osName] }] });

const planInfo = vultr.getPlanOutput({ filters: [{ name: "id", values: [plan] }] });
const instanceRegion = pulumi.all([region, planInfo.locations]).apply(([location, locations]) => {
  if (!locations.includes(location)) {
    throw new Error(`Plan ${plan} isn't offered in ${location}. Offered in: ${locations.join(", ")}`);
  }
  return location;
});

// ---------------------------------------------------------------------------
// Instance
// ---------------------------------------------------------------------------
const template = fs.readFileSync(path.join(__dirname, "cloud-init.yaml"), "utf8");

const userData = pulumi.all([serverPassword, storageMountId, gamePort, queryPort])
  .apply(([password, mountId, gamePort, queryPort]) => {
    if (unsafe.test(password)) {
      throw new Error("serverPassword can't contain quotes, backslashes, $, backticks or newlines.");
    }
    if (!/^[a-zA-Z0-9_-]+$/.test(mountId)) {
      throw new Error("The base stack did not export a valid storage mount ID.");
    }

    const values: Record<string, string> = {
      SERVER_NAME: serverName,
      SERVER_PASSWORD: password,
      MAX_PLAYERS: String(maxPlayers),
      PUBLIC_SERVER: String(publicServer),
      GAME_PORT: String(gamePort),
      QUERY_PORT: String(queryPort),
      STORAGE_MOUNT_ID: mountId,
      SAVE_PROFILE: saveProfile,
    };
    return template.replace(/\{\{([A-Z_]+)\}\}/g, (_, key: string) => values[key]);
  });

const instance = new vultr.Instance(
  "asylum",
  {
    region: instanceRegion,
    plan,
    osId: os.id.apply(Number),
    label: stackName,
    hostname: stackName,
    sshKeyIds: [sshKeyId],
    firewallGroupId,
    enableIpv6: true,
    activationEmail: false,
    backups: enableBackups ? "enabled" : "disabled",
    backupsSchedule: enableBackups ? { type: "daily", hour: 9 } : undefined, // 9 UTC ≈ 4am ET
    tags: ["barotrauma", "game-server"],
    userData,
  },
  {
    // Bootstrap settings are applied on first boot.
    replaceOnChanges: ["userData"],
    // The persistent volume can only be attached to one instance at a time.
    deleteBeforeReplace: true,
  },
);

new BlockStorageAttachment("game-data", { storageId, instanceId: instance.id });

// ---------------------------------------------------------------------------
// Outputs
// ---------------------------------------------------------------------------
export const ip = instance.mainIp;
export const ipv6 = instance.v6MainIp;
export const connect = pulumi.interpolate`${instance.mainIp}:${gamePort}`;
export const ssh = pulumi.interpolate`ssh root@${instance.mainIp}`;
export const monthlyCostUsd = planInfo.monthlyCost;

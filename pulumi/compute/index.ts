import * as pulumi from "@pulumi/pulumi";
import * as vultr from "@ediri/vultr";
import { isIPv4 } from "node:net";
import { ComputeConfig, ConfigValidationError } from "./config-validation";
import { cloudInit } from "./cloud-init";
import { createFirewall } from "./firewall";
import { selectGame } from "./games";
import { BlockStorageAttachment } from "./block-storage-attachment";
import { ShutdownToken, shutdownPort } from "./guest-shutdown";

// ---------------------------------------------------------------------------
// Config
// ---------------------------------------------------------------------------
const cfg = new ComputeConfig();
const stackName = pulumi.getStack();
const game = selectGame(process.env.GAME);

const baseStack = cfg.get("baseStack");
const adminCidrs = cfg.strings("adminCidrs", ["0.0.0.0/0"]);
const plan = game.plan ?? cfg.get("plan") ?? "vx1-c-2c-4g-120s"; // -<N>s = local NVMe boot
const osName = cfg.get("osName") ?? "Ubuntu 24.04 LTS x64"; // cloud-init assumes 24.04

const enableBackups = cfg.boolean("enableBackups", false);

// ---------------------------------------------------------------------------
// Checks
// ---------------------------------------------------------------------------
if (!baseStack || !/^[^/\s]+\/[^/\s]+\/[^/\s]+$/.test(baseStack)) {
  throw new ConfigValidationError("baseStack is required. Use org/project/stack.");
}
for (const cidr of adminCidrs) {
  const [address, size = "32", extra] = cidr.split("/");
  if (!isIPv4(address) || !/^\d{1,2}$/.test(size) || Number(size) > 32 || extra !== undefined) {
    throw new ConfigValidationError("adminCidrs must contain IPv4 addresses or CIDRs.");
  }
}
if (!/^vx1-[a-z]-\d+c-\d+g-\d+s$/.test(plan)) {
  throw new ConfigValidationError(
    `plan: use a VX1 plan with local storage (e.g. vx1-c-2c-4g-120s). ` +
      `Block-storage-only VX1 plans need a bootable volume and can't take a startup script.`,
  );
}

// ---------------------------------------------------------------------------
// Lookups
// ---------------------------------------------------------------------------
const base = new pulumi.StackReference(baseStack);
const region = base.requireOutput("region") as pulumi.Output<string>;
const storageId = base.requireOutput("storageId") as pulumi.Output<string>;
const storageMountId = base.requireOutput("storageMountId") as pulumi.Output<string>;
const sshKeyId = base.requireOutput("sshKeyId") as pulumi.Output<string>;

const os = vultr.getOsOutput({ filters: [{ name: "name", values: [osName] }] });

const planInfo = vultr.getPlanOutput({ filters: [{ name: "id", values: [plan] }] });
const instanceRegion = pulumi.all([region, planInfo.locations]).apply(([location, locations]) => {
  if (!locations.includes(location)) {
    throw new ConfigValidationError(`The selected plan isn't offered in ${location}. Offered in: ${locations.join(", ")}`);
  }
  return location;
});

// ---------------------------------------------------------------------------
// Instance
// ---------------------------------------------------------------------------
const shutdownToken = new ShutdownToken("guest-shutdown").token;
const userData = cloudInit(game, storageMountId, shutdownToken);
const firewall = createFirewall(stackName, adminCidrs, game);

const instance = new vultr.Instance(
  "asylum",
  {
    region: instanceRegion,
    plan,
    osId: os.id.apply(Number),
    label: stackName,
    hostname: stackName,
    sshKeyIds: [sshKeyId],
    firewallGroupId: firewall.group.id,
    enableIpv6: true,
    activationEmail: false,
    backups: enableBackups ? "enabled" : "disabled",
    backupsSchedule: enableBackups ? { type: "daily", hour: 9 } : undefined, // 9 UTC ≈ 4am ET
    tags: [game.name, "game-server"],
    userData,
  },
  {
    dependsOn: firewall.rules,
    // Bootstrap settings are applied on first boot.
    replaceOnChanges: ["userData"],
    // The persistent volume can only be attached to one instance at a time.
    deleteBeforeReplace: true,
  },
);

new BlockStorageAttachment("game-data", {
  storageId,
  instanceId: instance.id,
  guestAddress: pulumi.interpolate`${instance.mainIp}:${shutdownPort}`,
  shutdownToken,
});

// ---------------------------------------------------------------------------
// Outputs
// ---------------------------------------------------------------------------
export const gameName = game.name;
export const instanceId = instance.id;
export const ip = instance.mainIp;
export const ipv6 = instance.v6MainIp;
export const connect = game.connectPort ? pulumi.interpolate`${instance.mainIp}:${game.connectPort}` : null;
export const ssh = pulumi.interpolate`ssh root@${instance.mainIp}`;
export const monthlyCostUsd = planInfo.monthlyCost;

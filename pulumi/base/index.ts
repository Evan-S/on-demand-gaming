import * as pulumi from "@pulumi/pulumi";
import * as vultr from "@ediri/vultr";

const cfg = new pulumi.Config();
const stackName = pulumi.getStack();

export const region = cfg.get("region") ?? "sea";
export const gamePort = cfg.getNumber("gamePort") ?? 27015;
export const queryPort = cfg.getNumber("queryPort") ?? 27016;
const sshPublicKey = cfg.require("sshPublicKey");
const adminCidrs = cfg.getObject<string[]>("adminCidrs") ?? ["0.0.0.0/0"];
const storageSizeGb = cfg.getNumber("storageSizeGb") ?? 20;

if (!Number.isInteger(storageSizeGb) || storageSizeGb < 10) {
  throw new Error("storageSizeGb must be an integer of at least 10 GB.");
}

if (!Number.isInteger(gamePort) || !Number.isInteger(queryPort) ||
    gamePort < 1 || queryPort > 65535 || gamePort >= queryPort) {
  throw new Error("gamePort and queryPort must be valid ports with gamePort below queryPort.");
}

const storage = new vultr.BlockStorage("game-data", {
  region,
  sizeGb: storageSizeGb,
  blockType: "high_perf",
  label: `${stackName}-data`,
}, {
  protect: true,
  // The compute stack owns the attachment lifecycle.
  ignoreChanges: ["attachedToInstance"],
});

const sshKey = new vultr.SSHKey("admin", {
  name: `${stackName}-admin`,
  sshKey: sshPublicKey.trim(),
});

const fw = new vultr.FirewallGroup("baro", { description: `${stackName} firewall` });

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

export const storageId = storage.id;
export const storageMountId = storage.mountId;
export const sshKeyId = sshKey.id;
export const firewallGroupId = fw.id;
export const storageMonthlyCostUsd = storage.cost;

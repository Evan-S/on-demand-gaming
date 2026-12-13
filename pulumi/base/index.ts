import * as pulumi from "@pulumi/pulumi";
import * as vultr from "@ediri/vultr";

const cfg = new pulumi.Config();
const stackName = pulumi.getStack();

export const region = cfg.get("region") ?? "sea";
const sshPublicKey = cfg.require("sshPublicKey");
const storageSizeGb = cfg.getNumber("storageSizeGb") ?? 20;

if (!Number.isInteger(storageSizeGb) || storageSizeGb < 10) {
  throw new Error("storageSizeGb must be an integer of at least 10 GB.");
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

export const storageId = storage.id;
export const storageMountId = storage.mountId;
export const sshKeyId = sshKey.id;
export const storageMonthlyCostUsd = storage.cost;

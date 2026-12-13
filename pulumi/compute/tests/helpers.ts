// Shared setup for the compute stack tests. Run them with `npm test` from pulumi/compute.
// Nothing here talks to Vultr or Pulumi Cloud: resources are created against Pulumi's mocks.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import * as yaml from "js-yaml";
import * as pulumi from "@pulumi/pulumi";

const computeDir = path.join(__dirname, "..");

type Config = Record<string, string>;
type Inputs = Record<string, any>;

// Config every deployment needs. Tests add or override keys on top of this.
const baseConfig: Config = {
  "gaming-vultr:baseStack": "test/base/test",
  "gaming-vultr:adminCidrs": '["192.0.2.0/24"]',
  "kenshi:serverPassword": "join",
  "kenshi:ownerPassword": "owner",
};

export interface Deployment {
  /** Inputs of the Vultr instance. */
  instance: Inputs;
  /** Inputs of every Vultr firewall rule. */
  firewallRules: Inputs[];
  /** Inputs of the block storage attachment. */
  attachment: Inputs;
  /** The instance's cloud-init user data, parsed. */
  cloudConfig: { runcmd: string[]; write_files: { path: string; content: string }[] };
  /** Cloud-init write_files as { path: content }. */
  files: Record<string, string>;
  /** The stack outputs. */
  outputs: Inputs;
}

/**
 * Runs the compute program for `game` against Pulumi's mocks, the way `GAME=<game> pulumi up`
 * would, and returns what it would create.
 */
export async function deploy(game: string, config: Config = {}): Promise<Deployment> {
  const resources: { name: string; type: string; inputs: Inputs }[] = [];
  await pulumi.runtime.setMocks({
    call: () => ({ id: "1", locations: ["sea"], monthlyCost: 1 }),
    newResource: ({ name, type, inputs }) => {
      if (type === "pulumi:pulumi:StackReference") {
        return { id: name, state: { outputs: {
          region: "sea", storageId: "volume", storageMountId: "mount-1", sshKeyId: "key",
        } } };
      }
      resources.push({ name, type, inputs });
      // The shutdown token is the only dynamic resource with an output of its own.
      return { id: name, state: { token: "test-token", ...inputs, mainIp: "192.0.2.1", v6MainIp: "2001:db8::1" } };
    },
  }, "gaming-vultr", "test");
  pulumi.runtime.setAllConfig({ ...baseConfig, ...config });

  // The program creates its resources when it's loaded, so load it afresh for every deployment.
  delete require.cache[require.resolve("../index")];
  process.env.GAME = game;
  let outputs: Inputs | undefined;
  try {
    outputs = await pulumi.runtime.runInPulumiStack(async () => require("../index"));
  } finally {
    delete process.env.GAME;
    await pulumi.runtime.disconnect();
  }

  const ofType = (suffix: string) => resources.filter(r => r.type.endsWith(suffix)).map(r => r.inputs);
  const [instance] = ofType(":Instance");
  const userData: string = instance.userData.value ?? instance.userData;
  assert.ok(userData.startsWith("#cloud-config\n"), "user data must start with #cloud-config");
  const cloudConfig = yaml.load(userData) as Deployment["cloudConfig"];
  return {
    instance,
    firewallRules: ofType(":FirewallRule"),
    attachment: resources.find(r => r.name === "game-data")!.inputs,
    cloudConfig,
    files: Object.fromEntries(cloudConfig.write_files.map(file => [file.path, file.content])),
    outputs: outputs ?? {},
  };
}

/** Sets the stack config for code that reads it directly, such as game selection. */
export function setConfig(config: Config) {
  pulumi.runtime.setAllConfig(config);
}

/** Returns the content of a file from a cloud-init YAML in this repo, before substitution. */
export function cloudInitFile(yamlPath: string, filePath: string): string {
  const config = yaml.load(fs.readFileSync(path.join(computeDir, yamlPath), "utf8")) as Deployment["cloudConfig"];
  const file = config.write_files.find(file => file.path === filePath);
  assert.ok(file, `${yamlPath} has no ${filePath}`);
  return file.content;
}

let python: boolean | undefined;
/** True when python3 is installed, for tests that run the guest's Python scripts. */
export function hasPython(): boolean {
  if (python === undefined) {
    try {
      execFileSync("python3", ["--version"], { stdio: "ignore" });
      python = true;
    } catch {
      python = false;
    }
  }
  return python;
}

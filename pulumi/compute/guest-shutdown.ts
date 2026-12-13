import * as pulumi from "@pulumi/pulumi";

// TCP port of the guest's shutdown listener (game-shutdown-listener in cloud-init.yaml).
export const shutdownPort = 47730;

class ShutdownTokenProvider implements pulumi.dynamic.ResourceProvider {
  async create() {
    const { randomBytes } = require("crypto");
    return { id: randomBytes(8).toString("hex"), outs: { token: randomBytes(32).toString("hex") } };
  }

  async diff() {
    return { changes: false };
  }
}

/** A random token that authorizes the shutdown request. Each deployment gets a new one. */
export class ShutdownToken extends pulumi.dynamic.Resource {
  declare readonly token: pulumi.Output<string>;

  constructor(name: string) {
    super(new ShutdownTokenProvider(), name, { token: undefined }, { additionalSecretOutputs: ["token"] });
  }
}

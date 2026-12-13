import * as fs from "fs";
import * as path from "path";
import * as yaml from "js-yaml";
import * as pulumi from "@pulumi/pulumi";
import type { Game } from "./games";
import { shutdownPort } from "./guest-shutdown";

interface CloudConfig {
  packages?: string[];
  users?: unknown[];
  write_files?: unknown[];
  runcmd?: (string | string[])[];
}

function readConfig(directory: string): CloudConfig {
  return yaml.load(fs.readFileSync(path.join(directory, "cloud-init.yaml"), "utf8")) as CloudConfig;
}

export function cloudInit(game: Game, storageMountId: pulumi.Output<string>, shutdownToken: pulumi.Output<string>) {
  const { saveProfile } = game;
  const shared = readConfig(".");
  const extra = readConfig(path.join("games", game.name));
  const config = {
    ...shared,
    ...extra,
    packages: [...(shared.packages ?? []), ...(extra.packages ?? [])],
    users: [...(shared.users ?? []), ...(extra.users ?? [])],
    write_files: [...(shared.write_files ?? []), ...(extra.write_files ?? [])],
    runcmd: [
      ...(shared.runcmd ?? []),
      // Vultr's Ubuntu image ships with UFW enabled for SSH only.
      ...game.ports.map(({ port, protocol }) => `ufw allow ${port}/${protocol}`),
      `ufw allow ${shutdownPort}/tcp`,
      ...(extra.runcmd ?? []),
    ],
  };

  return pulumi.all([storageMountId, game.values, shutdownToken]).apply(([mountId, settings, token]) => {
    if (!/^[a-zA-Z0-9_-]+$/.test(mountId)) {
      throw new Error("The base stack did not export a valid storage mount ID.");
    }
    const values: Record<string, string> = {
      ...settings,
      GAME: game.name,
      GAME_USER: game.user,
      STORAGE_MOUNT_ID: mountId,
      SAVE_PROFILE: saveProfile,
      SHUTDOWN_PORT: String(shutdownPort),
      SHUTDOWN_TOKEN: token,
    };

    // Substitute after parsing so user-provided strings cannot change the YAML structure.
    return "#cloud-config\n" + yaml.dump(config, {
      lineWidth: -1,
      replacer: (_, value) => typeof value !== "string" ? value :
        value.replace(/\{\{([A-Z_]+)\}\}/g, (_, key: string) => {
          if (values[key] === undefined) {
            throw new Error(`Missing cloud-init value: ${key}`);
          }
          return values[key];
        }),
    });
  });
}

import * as pulumi from "@pulumi/pulumi";
import { ComputeConfig, ConfigValidationError } from "../../config-validation";
import type { GameDefinition } from "..";

export function kenshi(cfg: ComputeConfig): GameDefinition {
  const gamePort = cfg.integer("gamePort", 7777); // Shared Wastelands Join by Address default
  const maxPlayers = cfg.integer("maxPlayers", 8);
  if (gamePort < 1024 || gamePort > 65535) {
    throw new ConfigValidationError("kenshi:gamePort must be an integer from 1024 to 65535.");
  }
  if (maxPlayers < 1 || maxPlayers > 256) {
    throw new ConfigValidationError("kenshi:maxPlayers must be an integer from 1 to 256.");
  }

  // An empty world password tells Shared Wastelands to serve the world open on purpose.
  const openWorld = cfg.boolean("openWorld", false);
  const serverPassword = cfg.getSecret("serverPassword");
  const ownerPassword = cfg.getSecret("ownerPassword");
  if (!openWorld && serverPassword === undefined) {
    throw new ConfigValidationError("kenshi:serverPassword is required unless kenshi:openWorld is true.");
  }
  if (ownerPassword === undefined) {
    throw new ConfigValidationError("kenshi:ownerPassword is required for /login administration.");
  }
  const passwords = pulumi.all({
    world: openWorld ? null : serverPassword!,
    owner: ownerPassword,
  });

  return {
    name: "kenshi",
    user: "kenshi",
    ports: [{ protocol: "udp", port: gamePort }],
    connectPort: gamePort,
    values: passwords.apply(settings => {
      for (const password of Object.values(settings)) {
        if (password !== null && (!password || password.trim() !== password ||
            /[\x00-\x1f\x7f]/.test(password) || Buffer.byteLength(password) > 128)) {
          throw new ConfigValidationError("Kenshi passwords must be 1–128 bytes without control characters or surrounding whitespace.");
        }
      }
      return {
        GAME_PORT: String(gamePort),
        MAX_PLAYERS: String(maxPlayers),
        PASSWORDS: JSON.stringify({ ...settings, world: settings.world ?? "" }),
      };
    }),
  };
}

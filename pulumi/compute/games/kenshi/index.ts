import * as pulumi from "@pulumi/pulumi";
import type { GameDefinition } from "..";

export function kenshi(cfg: pulumi.Config): GameDefinition {
  const gamePort = cfg.getNumber("gamePort") ?? 7777; // Shared Wastelands Join by Address default
  const maxPlayers = cfg.getNumber("maxPlayers") ?? 8;
  if (!Number.isInteger(gamePort) || gamePort < 1024 || gamePort > 65535) {
    throw new Error("kenshi:gamePort must be an integer from 1024 to 65535.");
  }
  if (!Number.isInteger(maxPlayers) || maxPlayers < 1 || maxPlayers > 256) {
    throw new Error("kenshi:maxPlayers must be an integer from 1 to 256.");
  }

  const passwords = pulumi.all({
    world: cfg.getSecret("serverPassword") ?? null,
    owner: cfg.getSecret("ownerPassword") ?? null,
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
          throw new Error("Kenshi passwords must be 1–128 bytes without control characters or surrounding whitespace.");
        }
      }
      return {
        GAME_PORT: String(gamePort),
        MAX_PLAYERS: String(maxPlayers),
        PASSWORDS: JSON.stringify(settings),
      };
    }),
  };
}

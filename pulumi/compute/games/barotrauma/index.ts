import * as pulumi from "@pulumi/pulumi";
import { ComputeConfig, ConfigValidationError } from "../../config-validation";
import type { GameDefinition } from "..";

export function barotrauma(cfg: ComputeConfig): GameDefinition {
  const gamePort = cfg.integer("gamePort", 27015);
  const queryPort = cfg.integer("queryPort", 27016);
  if (gamePort < 1 || queryPort > 65535 || gamePort >= queryPort) {
    throw new ConfigValidationError("gamePort and queryPort must be valid ports with gamePort below queryPort.");
  }

  const serverName = cfg.get("serverName") ?? "The Asylum";
  const serverPassword = cfg.getSecret("serverPassword") ?? pulumi.secret("asdf");
  const maxPlayers = cfg.integer("maxPlayers", 8);
  if (maxPlayers < 1) {
    throw new ConfigValidationError("barotrauma:maxPlayers must be positive.");
  }
  const publicServer = cfg.boolean("publicServer", true);
  const adminSteamIds = cfg.strings("adminSteamIds", [], "SteamID64 strings");
  if (adminSteamIds.some(id =>
    !/^\d{17}$/.test(id) ||
    BigInt(id) <= 76561197960265728n || BigInt(id) > 76561202255233023n)) {
    throw new ConfigValidationError("adminSteamIds must be an array of quoted SteamID64 strings for individual accounts.");
  }

  // Both settings are quoted in a systemd EnvironmentFile.
  const unsafe = /["\\\r\n$`]/;
  if (unsafe.test(serverName)) {
    throw new ConfigValidationError("serverName can't contain quotes, backslashes, $, backticks or newlines.");
  }

  return {
    name: "barotrauma",
    user: "baro",
    ports: [{ protocol: "udp", port: gamePort }, { protocol: "udp", port: queryPort }],
    connectPort: gamePort,
    values: serverPassword.apply(password => {
      if (unsafe.test(password)) {
        throw new ConfigValidationError("serverPassword can't contain quotes, backslashes, $, backticks or newlines.");
      }
      return {
        SERVER_NAME: serverName,
        SERVER_PASSWORD: password,
        MAX_PLAYERS: String(maxPlayers),
        PUBLIC_SERVER: String(publicServer),
        ADMIN_STEAM_IDS: adminSteamIds.join(" "),
        GAME_PORT: String(gamePort),
        QUERY_PORT: String(queryPort),
      };
    }),
  };
}

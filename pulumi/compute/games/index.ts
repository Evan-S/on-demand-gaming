import * as pulumi from "@pulumi/pulumi";
import { ComputeConfig, ConfigValidationError } from "../config-validation";
import { barotrauma } from "./barotrauma";
import { kenshi } from "./kenshi";
import { shutdownPort } from "../guest-shutdown";

export interface GamePort {
  protocol: "tcp" | "udp";
  port: number;
}

export interface GameDefinition {
  name: string;
  user: string;
  defaultPlan?: string;
  ports: GamePort[];
  connectPort?: number;
  values: pulumi.Input<Record<string, string>>;
}

export interface Game extends GameDefinition {
  plan?: string;
  saveProfile: string;
}

export function selectGame(name: string | undefined): Game {
  if (!name) {
    throw new ConfigValidationError("Choose a game for this launch, e.g. GAME=barotrauma pulumi up.");
  }

  const cfg = new ComputeConfig(name);
  let game: GameDefinition;
  switch (name) {
    case "barotrauma": game = barotrauma(cfg); break;
    case "kenshi": game = kenshi(cfg); break;
    default: throw new ConfigValidationError(`Unsupported game. Choose barotrauma or kenshi.`);
  }
  if (game.ports.some(({ protocol, port }) => protocol === "tcp" && port === shutdownPort)) {
    throw new ConfigValidationError(`${name} can't use TCP port ${shutdownPort}. It's reserved for the shutdown listener.`);
  }
  const saveProfile = cfg.get("saveProfile") ?? "default";
  if (!/^[a-z0-9][a-z0-9-]{0,62}$/.test(saveProfile)) {
    throw new ConfigValidationError(`${name}:saveProfile must be 1–63 lowercase letters, digits, or hyphens and start with a letter or digit.`);
  }
  return {
    ...game,
    plan: cfg.get("plan") ?? game.defaultPlan,
    saveProfile,
  };
}

import * as pulumi from "@pulumi/pulumi";
import { barotrauma } from "./barotrauma";
import { kenshi } from "./kenshi";

export interface GamePort {
  protocol: "tcp" | "udp";
  port: number;
}

export interface GameDefinition {
  name: string;
  user: string;
  ports: GamePort[];
  connectPort?: number;
  values: pulumi.Input<Record<string, string>>;
}

export interface Game extends GameDefinition {
  saveProfile: string;
}

export function selectGame(name: string | undefined): Game {
  if (!name) {
    throw new Error("Choose a game for this launch, e.g. GAME=barotrauma pulumi up.");
  }

  const cfg = new pulumi.Config(name);
  let game: GameDefinition;
  switch (name) {
    case "barotrauma": game = barotrauma(cfg); break;
    case "kenshi": game = kenshi(cfg); break;
    default: throw new Error(`Unsupported game "${name}". Choose barotrauma or kenshi.`);
  }
  return { ...game, saveProfile: cfg.get("saveProfile") ?? "default" };
}

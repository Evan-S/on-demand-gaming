import * as pulumi from "@pulumi/pulumi";

// The bot forwards only this marked line to admins. Never include raw config values.
export class ConfigValidationError extends pulumi.RunError {
  constructor(message: string) {
    super(`CONFIG_VALIDATION: ${message}`);
  }
}

export class ComputeConfig extends pulumi.Config {
  integer(key: string, fallback: number): number {
    const raw = this.get(key);
    if (raw === undefined) return fallback;
    if (!/^-?\d+$/.test(raw) || !Number.isSafeInteger(Number(raw))) {
      throw new ConfigValidationError(`${this.name}:${key} must be an integer.`);
    }
    return Number(raw);
  }

  boolean(key: string, fallback: boolean): boolean {
    try {
      return this.getBoolean(key) ?? fallback;
    } catch {
      throw new ConfigValidationError(`${this.name}:${key} must be true or false.`);
    }
  }

  strings(key: string, fallback: string[], element = "strings"): string[] {
    const raw = this.get(key);
    if (raw === undefined) return fallback;
    const error = new ConfigValidationError(`${this.name}:${key} must be a JSON array of quoted ${element}.`);
    let list: unknown;
    try {
      list = JSON.parse(raw);
    } catch {
      throw error;
    }
    if (!Array.isArray(list) || list.some(value => typeof value !== "string")) throw error;
    return list;
  }
}

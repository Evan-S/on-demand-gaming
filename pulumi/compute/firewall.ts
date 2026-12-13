import * as vultr from "@ediri/vultr";
import type { Game, GamePort } from "./games";
import { shutdownPort } from "./guest-shutdown";

function allowGamePort(group: vultr.FirewallGroup, game: string, { protocol, port }: GamePort) {
  return (["v4", "v6"] as const).map(ipType =>
    new vultr.FirewallRule(`${game}-${protocol}-${port}-${ipType}`, {
      firewallGroupId: group.id,
      protocol,
      ipType,
      subnet: ipType === "v4" ? "0.0.0.0" : "::",
      subnetSize: 0,
      port: String(port),
      notes: game,
    }),
  );
}

export function createFirewall(stackName: string, adminCidrs: string[], game: Game) {
  const group = new vultr.FirewallGroup("game-server", { description: `${stackName} firewall` });
  const rules = adminCidrs.map((cidr, i) => {
    const [subnet, size] = cidr.split("/");
    return new vultr.FirewallRule(`ssh-${i}`, {
      firewallGroupId: group.id,
      protocol: "tcp",
      ipType: "v4",
      subnet,
      subnetSize: Number(size ?? 32),
      port: "22",
      notes: "ssh",
    });
  });
  for (const port of game.ports) {
    rules.push(...allowGamePort(group, game.name, port));
  }
  // The shutdown token is what protects this port so we don't have to specify the deployer's address.
  rules.push(new vultr.FirewallRule("shutdown-listener", {
    firewallGroupId: group.id,
    protocol: "tcp",
    ipType: "v4",
    subnet: "0.0.0.0",
    subnetSize: 0,
    port: String(shutdownPort),
    notes: "graceful shutdown",
  }));
  return { group, rules };
}

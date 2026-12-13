// Destroying a server: Vultr's halt is a hard power-off, so the attachment's delete first asks
// the guest's listener to stop the game and unmount the volume, then halts and detaches.
import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import fs from "node:fs";
import net from "node:net";
import os from "node:os";
import path from "node:path";
import { AttachmentProvider } from "../block-storage-attachment";
import { cloudInitFile, hasPython } from "./helpers";

const attachment = {
  storageId: "vol",
  instanceId: "inst",
  guestAddress: "192.0.2.1:47730",
  shutdownToken: "token",
};

/**
 * Replaces fetch with a fake Vultr API and guest listener. Returns the list of requests that
 * change something, e.g. "POST /instances/inst/halt", in the order they were made.
 */
function fakeVultr({ attachedTo = "inst", power = "running", guest = "stops" }: {
  attachedTo?: string;
  power?: "running" | "stopped";
  /** "stops" answers 200, "fails" answers 500, "unreachable" refuses the connection. */
  guest?: "stops" | "fails" | "unreachable";
} = {}): string[] {
  const actions: string[] = [];
  const json = (body: object) => new Response(JSON.stringify(body), { status: 200 });
  globalThis.fetch = (async (url: string, init: RequestInit = {}) => {
    const method = init.method ?? "GET";
    const { host, pathname } = new URL(url);
    if (host === "192.0.2.1:47730") {
      const { Authorization } = init.headers as Record<string, string>;
      actions.push(`guest ${method} ${pathname} (${Authorization})`);
      if (guest === "unreachable") throw new TypeError("fetch failed");
      return new Response("", { status: guest === "stops" ? 200 : 500 });
    }
    const route = `${method} ${pathname.replace(/^\/v2/, "")}`;
    switch (route) {
      case "GET /blocks/vol": return json({ block: { attached_to_instance: attachedTo } });
      case "GET /instances/inst": return json({ instance: { power_status: power } });
      case "POST /instances/inst/halt": power = "stopped"; break;
      case "POST /blocks/vol/detach": attachedTo = ""; break;
      default: throw new Error(`Unexpected request: ${route}`);
    }
    actions.push(route);
    return new Response(null, { status: 204 });
  }) as typeof fetch;
  return actions;
}

describe("Destroying the storage attachment", () => {
  const realFetch = globalThis.fetch;
  before(() => { process.env.VULTR_API_KEY = "test-key"; });
  afterEach(() => { globalThis.fetch = realFetch; });

  it("asks the guest to stop the game before halting and detaching", async () => {
    const actions = fakeVultr();

    await new AttachmentProvider().delete("id", attachment);

    assert.deepEqual(actions, [
      "guest POST /shutdown (Bearer token)",
      "POST /instances/inst/halt",
      "POST /blocks/vol/detach",
    ]);
  });

  it("still halts when the guest can't be reached or fails to stop", async () => {
    for (const guest of ["unreachable", "fails"] as const) {
      const actions = fakeVultr({ guest });

      await new AttachmentProvider().delete("id", attachment);

      assert.deepEqual(actions.slice(1), ["POST /instances/inst/halt", "POST /blocks/vol/detach"], guest);
    }
  });

  it("goes straight to the halt for servers deployed before the listener existed", async () => {
    const actions = fakeVultr();

    await new AttachmentProvider().delete("id", { storageId: "vol", instanceId: "inst" });

    assert.deepEqual(actions, ["POST /instances/inst/halt", "POST /blocks/vol/detach"]);
  });

  it("detaches a stopped instance without contacting the guest", async () => {
    const actions = fakeVultr({ power: "stopped" });

    await new AttachmentProvider().delete("id", attachment);

    assert.deepEqual(actions, ["POST /blocks/vol/detach"]);
  });

  it("does nothing when the volume is attached to a different instance", async () => {
    const actions = fakeVultr({ attachedTo: "someone-else" });

    await new AttachmentProvider().delete("id", attachment);

    assert.deepEqual(actions, []);
  });
});

// The listener itself, run locally with a stand-in for the stop command.
describe("The guest's shutdown listener", () => {
  const cleanups: (() => void)[] = [];
  before(function () {
    if (!hasPython()) this.skip();
  });
  afterEach(() => { cleanups.splice(0).forEach(cleanup => cleanup()); });

  async function freePort(): Promise<number> {
    const server = net.createServer().listen(0, "127.0.0.1");
    await new Promise(resolve => server.once("listening", resolve));
    const { port } = server.address() as net.AddressInfo;
    await new Promise(resolve => server.close(resolve));
    return port;
  }

  /** Starts the listener with `stopCommand` as its stop command, and waits until it answers. */
  async function startListener(stopCommand: string) {
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), "shutdown-listener-"));
    const script = path.join(dir, "listener.py");
    fs.writeFileSync(script, cloudInitFile("cloud-init.yaml", "/usr/local/sbin/game-shutdown-listener"));
    fs.writeFileSync(path.join(dir, "token"), "secret\n");
    const port = await freePort();
    const child = spawn("python3", ["-I", script, String(port), path.join(dir, "token"), "sh", "-c", stopCommand],
      { cwd: dir, stdio: "ignore" });
    cleanups.push(() => { child.kill(); fs.rmSync(dir, { recursive: true }); });

    const post = (urlPath: string, authorization?: string) => fetch(`http://127.0.0.1:${port}${urlPath}`, {
      method: "POST",
      headers: authorization ? { Authorization: authorization } : {},
    });
    for (let attempt = 0; ; attempt++) {
      try {
        await post("/");
        break;
      } catch (error) {
        if (attempt > 50) throw error;
        await new Promise(resolve => setTimeout(resolve, 100));
      }
    }
    return { post, ran: () => fs.existsSync(path.join(dir, "stopped")) };
  }

  it("only runs the stop command for the right token and path", async () => {
    const listener = await startListener("touch stopped");

    assert.equal((await listener.post("/shutdown")).status, 403);
    assert.equal((await listener.post("/shutdown", "Bearer wrong")).status, 403);
    assert.equal((await listener.post("/other", "Bearer secret")).status, 403);
    assert.equal(listener.ran(), false, "a rejected request must not stop the game");

    assert.equal((await listener.post("/shutdown", "Bearer secret")).status, 200);
    assert.equal(listener.ran(), true);
  });

  it("reports a failed stop command", async () => {
    const listener = await startListener("echo 'umount: target is busy' >&2; exit 1");

    const response = await listener.post("/shutdown", "Bearer secret");

    assert.equal(response.status, 500);
    assert.match(await response.text(), /target is busy/);
  });
});

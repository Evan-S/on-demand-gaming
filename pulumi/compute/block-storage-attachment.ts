import * as pulumi from "@pulumi/pulumi";

interface Attachment {
  storageId: string;
  instanceId: string;
}

interface BlockResponse {
  block: { attached_to_instance: string };
}

interface InstanceResponse {
  instance: { power_status: string };
}

async function vultrRequest<T>(path: string, method = "GET", body?: object): Promise<T | undefined> {
  const apiKey = process.env.VULTR_API_KEY;
  if (!apiKey) {
    throw new Error("VULTR_API_KEY is required to manage the block storage attachment.");
  }

  const response = await globalThis.fetch(`https://api.vultr.com/v2${path}`, {
    method,
    headers: { Authorization: `Bearer ${apiKey}`, "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
    signal: AbortSignal.timeout(15_000),
  });
  if (response.status === 404 && method === "GET") {
    return undefined;
  }
  if (!response.ok) {
    throw new Error(`Vultr ${method} ${path} failed (HTTP ${response.status}): ${await response.text()}`);
  }
  return method === "GET" ? await response.json() as T : undefined;
}

async function attachedInstance(storageId: string): Promise<string | undefined> {
  const response = await vultrRequest<BlockResponse>(`/blocks/${storageId}`);
  return response?.block.attached_to_instance;
}

async function waitFor(description: string, done: () => Promise<boolean>): Promise<void> {
  const deadline = Date.now() + 300_000;
  while (Date.now() < deadline) {
    if (await done()) {
      return;
    }
    await new Promise((resolve) => setTimeout(resolve, 3_000));
  }
  throw new Error(`Timed out waiting for ${description}.`);
}

class AttachmentProvider implements pulumi.dynamic.ResourceProvider<Attachment, Attachment> {
  async diff(_id: string, old: Attachment, desired: Attachment) {
    const replaces = (["storageId", "instanceId"] as const)
      .filter((key) => old[key] !== desired[key]);
    return { changes: replaces.length > 0, replaces, deleteBeforeReplace: true };
  }

  async create(inputs: Attachment) {
    const { storageId, instanceId } = inputs;
    const attached = await attachedInstance(storageId);
    if (attached === undefined) {
      throw new Error(`Block storage ${storageId} does not exist.`);
    }
    if (attached && attached !== instanceId) {
      throw new Error(`Block storage ${storageId} is already attached to instance ${attached}.`);
    }
    if (!attached) {
      await vultrRequest(`/blocks/${storageId}/attach`, "POST", { instance_id: instanceId, live: true });
      await waitFor(`volume ${storageId} to attach`, async () => await attachedInstance(storageId) === instanceId);
    }
    return { id: `${storageId}/${instanceId}`, outs: inputs };
  }

  async read(id: string, props?: Attachment) {
    if (props && await attachedInstance(props.storageId) === props.instanceId) {
      return { id, props };
    }
    return {};
  }

  async delete(_id: string, { storageId, instanceId }: Attachment) {
    if (await attachedInstance(storageId) !== instanceId) {
      return;
    }

    // Shut down the guest before detaching its mounted filesystem.
    const instancePath = `/instances/${instanceId}`;
    const instance = await vultrRequest<InstanceResponse>(instancePath);
    if (instance && instance.instance.power_status !== "stopped") {
      await vultrRequest(`${instancePath}/halt`, "POST");
      await waitFor(`instance ${instanceId} to stop`, async () => {
        const current = await vultrRequest<InstanceResponse>(instancePath);
        return !current || current.instance.power_status === "stopped";
      });
    }

    if (await attachedInstance(storageId) === instanceId) {
      await vultrRequest(`/blocks/${storageId}/detach`, "POST", { live: true });
      await waitFor(`volume ${storageId} to detach`, async () => await attachedInstance(storageId) !== instanceId);
    }
  }
}

export class BlockStorageAttachment extends pulumi.dynamic.Resource {
  constructor(name: string, args: pulumi.Inputs & {
    storageId: pulumi.Input<string>;
    instanceId: pulumi.Input<string>;
  }) {
    super(new AttachmentProvider(), name, args);
  }
}

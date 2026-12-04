// Renders library sounds off the main thread, so a long music loop never
// stalls the big screen's animations. See load.ts.
import { handleRender, type RenderRequest } from './render';

const scope = self as unknown as { onmessage: ((e: MessageEvent<RenderRequest>) => void) | null; postMessage(m: unknown, transfer: Transferable[]): void };
scope.onmessage = (e) => {
  const reply = handleRender(e.data);
  scope.postMessage(reply, reply.data ? [reply.data.buffer] : []);
};

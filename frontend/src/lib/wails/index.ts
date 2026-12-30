/**
 * Typed access to Wails-generated bindings and event subscription.
 * The frontend reaches Go exclusively through this layer (principle II).
 */

import { Events } from "@wailsio/runtime";
import {
  List,
  AddTorrent,
  Pause,
  Resume,
  Retry,
  SetDownloadFolder,
  GetDownloadFolder,
  ChooseDownloadFolder,
} from "../../../bindings/torrento/app/queueservice.js";
import type { QueueItem } from "../../../bindings/torrento/internal/domain/queue/models.js";

export {
  List,
  AddTorrent,
  Pause,
  Resume,
  Retry,
  SetDownloadFolder,
  GetDownloadFolder,
  ChooseDownloadFolder,
};

export type { QueueItem };

// Event constant
export const QueueUpdateEvent = "queue:update";

/** Payload shape of the queue:update event. */
export interface QueueUpdatePayload {
  id: string;
  status: string;
  progressPercent: number;
}

/**
 * Subscribe to queue:update events.
 * Returns an unsubscribe function.
 */
export function onQueueUpdate(cb: (data: QueueUpdatePayload) => void): () => void {
  const unsub = Events.On(QueueUpdateEvent, (ev) => {
    cb(ev.data as QueueUpdatePayload);
  });
  return unsub;
}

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
  Remove,
  RemoveBatch,
  SetDownloadFolder,
  GetDownloadFolder,
  ChooseDownloadFolder,
  GetMaxActiveDownloads,
  SetMaxActiveDownloads,
} from "../../../bindings/torrento/app/queueservice.js";
import type { QueueItem } from "../../../bindings/torrento/internal/domain/queue/models.js";

export {
  List,
  AddTorrent,
  Pause,
  Resume,
  Retry,
  Remove,
  RemoveBatch,
  SetDownloadFolder,
  GetDownloadFolder,
  ChooseDownloadFolder,
  GetMaxActiveDownloads,
  SetMaxActiveDownloads,
};

export type { QueueItem };

// Event constants
export const QueueUpdateEvent = "queue:update";
export const QueueRemovedEvent = "queue:removed";

/** Payload shape of the queue:update event. */
export interface QueueUpdatePayload {
  id: string;
  status: string;
  progressPercent: number;
}

/** Payload shape of the queue:removed event. */
export interface QueueRemovedPayload {
  ids: string[];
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

/**
 * Subscribe to queue:removed events.
 * Returns an unsubscribe function.
 */
export function onQueueRemoved(cb: (data: QueueRemovedPayload) => void): () => void {
  const unsub = Events.On(QueueRemovedEvent, (ev) => {
    cb(ev.data as QueueRemovedPayload);
  });
  return unsub;
}

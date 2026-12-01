import { writable } from 'svelte/store';
import { notificationApi, BASE, type NotificationItem } from '../api';

export const unreadCount = writable<number>(0);
export const latestNotification = writable<NotificationItem | null>(null);

let sseSource: EventSource | null = null;
let reconnectTimer: any = null;

export async function fetchUnreadCount() {
  try {
    const res = await notificationApi.getUnreadCount();
    unreadCount.set(res.unreadCount);
  } catch {
    // ignore
  }
}

export async function connectNotificationStream() {
  closeNotificationStream();

  try {
    const { ticket } = await notificationApi.getStreamTicket();
    if (!ticket) return;

    sseSource = new EventSource(`${BASE}/api/notifications/stream?ticket=${ticket}`);

    sseSource.addEventListener('notification', (e) => {
      try {
        const data = JSON.parse(e.data);
        if (data.unread_count !== undefined) {
          unreadCount.set(data.unread_count);
        }
        if (data.notification) {
          latestNotification.set(data.notification);
        }
      } catch {
        // ignore
      }
    });

    sseSource.onerror = () => {
      closeNotificationStream();
      clearTimeout(reconnectTimer);
      reconnectTimer = setTimeout(() => {
        connectNotificationStream();
        fetchUnreadCount();
      }, 5000);
    };
  } catch {
    clearTimeout(reconnectTimer);
    reconnectTimer = setTimeout(() => {
      connectNotificationStream();
    }, 10000);
  }
}

export function closeNotificationStream() {
  if (sseSource) {
    sseSource.close();
    sseSource = null;
  }
  clearTimeout(reconnectTimer);
}

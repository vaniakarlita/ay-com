import { writable } from 'svelte/store';
import { BASE, messageApi, type ChatMessage } from '../api';

export type ChatWSEvent =
  | { type: 'message'; message: ChatMessage }
  | { type: 'unsend'; conversationId: string; messageId: string }
  | { type: 'conversation_updated'; conversationId: string };

export const wsConnected = writable<boolean>(false);

let socket: WebSocket | null = null;
let reconnectTimer: ReturnType<typeof setTimeout> | null = null;
let retryCount = 0;
let intentionallyClosed = false;
let hasConnectedOnce = false;

const eventListeners = new Set<(ev: ChatWSEvent) => void>();
const reconnectListeners = new Set<() => void>();

export function onChatEvent(fn: (ev: ChatWSEvent) => void): () => void {
  eventListeners.add(fn);
  return () => eventListeners.delete(fn);
}

export function onChatReconnect(fn: () => void): () => void {
  reconnectListeners.add(fn);
  return () => reconnectListeners.delete(fn);
}

function getWSBase(): string {
  if (BASE.startsWith('https://')) return BASE.replace('https://', 'wss://');
  if (BASE.startsWith('http://')) return BASE.replace('http://', 'ws://');
  return BASE;
}

export async function connectChatWS() {
  if (socket && (socket.readyState === WebSocket.OPEN || socket.readyState === WebSocket.CONNECTING)) {
    return;
  }
  intentionallyClosed = false;

  try {
    const { ticket } = await messageApi.getWSTicket();
    if (intentionallyClosed) return;

    const wsUrl = `${getWSBase()}/api/messages/ws?ticket=${encodeURIComponent(ticket)}`;
    const ws = new WebSocket(wsUrl);
    socket = ws;

    ws.onopen = () => {
      wsConnected.set(true);
      const isReconnect = hasConnectedOnce;
      hasConnectedOnce = true;
      retryCount = 0;
      if (isReconnect) {
        for (const fn of reconnectListeners) fn();
      }
    };

    ws.onmessage = (e) => {
      try {
        const parsed = JSON.parse(e.data) as ChatWSEvent;
        for (const fn of eventListeners) fn(parsed);
      } catch {
        return;
      }
    };

    ws.onclose = () => {
      wsConnected.set(false);
      socket = null;
      if (!intentionallyClosed) {
        scheduleReconnect();
      }
    };

    ws.onerror = () => {
      ws.close();
    };
  } catch {
    wsConnected.set(false);
    if (!intentionallyClosed) {
      scheduleReconnect();
    }
  }
}

function scheduleReconnect() {
  if (reconnectTimer) clearTimeout(reconnectTimer);
  const delay = Math.min(30000, 1000 * Math.pow(2, retryCount));
  retryCount++;
  reconnectTimer = setTimeout(() => {
    connectChatWS();
  }, delay);
}

export function closeChatWS() {
  intentionallyClosed = true;
  if (reconnectTimer) {
    clearTimeout(reconnectTimer);
    reconnectTimer = null;
  }
  if (socket) {
    socket.close();
    socket = null;
  }
  wsConnected.set(false);
}

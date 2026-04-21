'use client';

import { useEffect, useRef, useState } from 'react';

/**
 * useWS opens a single WebSocket connection and (re)subscribes to the given
 * channels on every (re)connect. It also drives application-level keepalives:
 * the client sends `{action:"ping"}` every 25 s and treats the absence of any
 * frame for `staleAfter` ms as a dead connection (forces close → reconnect).
 *
 * The hub on the server side accepts both `subscribe`/`unsubscribe` actions and
 * limits per-client channel count, so callers should keep the channel list
 * focused on what each page actually needs.
 */
export type WSMessage<T = any> = { channel: string; payload: T };

const PING_INTERVAL_MS = 25_000;
const STALE_AFTER_MS = 60_000;

export function useWS<T = any>(channels: string[], onMsg?: (m: WSMessage<T>) => void) {
  const [connected, setConnected] = useState(false);
  const ref = useRef<WebSocket | null>(null);
  const tries = useRef(0);
  const channelsKey = channels.join(',');
  const lastSeen = useRef<number>(Date.now());

  useEffect(() => {
    let stop = false;
    let reconnectTimer: any;
    let pingTimer: any;
    let staleTimer: any;
    let prevChannels: string[] = [];

    const connect = () => {
      if (stop) return;
      const url = wsURL();
      const sock = new WebSocket(url);
      ref.current = sock;
      lastSeen.current = Date.now();

      sock.onopen = () => {
        tries.current = 0;
        setConnected(true);
        if (channels.length) {
          sock.send(JSON.stringify({ action: 'subscribe', channels }));
          prevChannels = channels.slice();
        }
        // application-level keepalive — Gorilla's pong handler will refresh the
        // server-side read deadline whenever this round-trips.
        pingTimer = setInterval(() => {
          if (sock.readyState === WebSocket.OPEN) {
            try {
              sock.send(JSON.stringify({ action: 'ping' }));
            } catch {
              /* ignore */
            }
          }
        }, PING_INTERVAL_MS);
        // dead-connection detector — forces a reconnect if no frames arrive.
        staleTimer = setInterval(() => {
          if (Date.now() - lastSeen.current > STALE_AFTER_MS) {
            try { sock.close(); } catch { /* ignore */ }
          }
        }, 5_000);
      };
      sock.onclose = () => {
        setConnected(false);
        clearInterval(pingTimer);
        clearInterval(staleTimer);
        if (stop) return;
        const wait = Math.min(15_000, 500 * Math.pow(2, tries.current++));
        reconnectTimer = setTimeout(connect, wait);
      };
      sock.onerror = () => sock.close();
      sock.onmessage = (ev) => {
        lastSeen.current = Date.now();
        try {
          const m: WSMessage<T> = JSON.parse(ev.data);
          // hub heartbeat replies — refresh staleness, no payload to forward.
          if (m.channel === 'pong' || m.channel === 'system') return;
          onMsg?.(m);
        } catch {
          /* ignore malformed frame */
        }
      };
    };

    connect();
    return () => {
      stop = true;
      clearTimeout(reconnectTimer);
      clearInterval(pingTimer);
      clearInterval(staleTimer);
      // best-effort unsubscribe so the server can free per-client state quickly.
      try {
        if (ref.current?.readyState === WebSocket.OPEN && prevChannels.length) {
          ref.current.send(JSON.stringify({ action: 'unsubscribe', channels: prevChannels }));
        }
      } catch {
        /* ignore */
      }
      ref.current?.close();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [channelsKey]);

  return { connected };
}

/** subscribe to a single address feed (`address:<addr>`). */
export function useAddressWS<T = any>(addr: string | null | undefined, onMsg?: (m: WSMessage<T>) => void) {
  const channels = addr ? [`address:${addr.toLowerCase()}`] : [];
  return useWS<T>(channels, onMsg);
}

function wsURL(): string {
  const explicit = process.env.NEXT_PUBLIC_WS_URL;
  if (explicit) return explicit;
  // Fall back to the API origin's /ws endpoint.
  const api = process.env.NEXT_PUBLIC_API_URL || 'http://localhost:8080';
  if (typeof window !== 'undefined') {
    try {
      const u = new URL(api);
      const proto = u.protocol === 'https:' ? 'wss:' : 'ws:';
      return `${proto}//${u.host}/ws`;
    } catch {
      /* fallthrough */
    }
  }
  return 'ws://localhost:8080/ws';
}

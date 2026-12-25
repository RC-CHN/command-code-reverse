import { useEffect, useRef, useState } from "react";
import { APIError, Client, errorMessage } from "../api";
import { appendSample, type ActivitySample } from "../format";
import type { Endpoint, Snapshot } from "../types";

export function useConsole(
  client: Client,
  initial: Snapshot,
  onUnauthorized: () => void,
) {
  const [endpoint, setEndpoint] = useState<Endpoint>("llm");
  const [data, setData] = useState(initial);
  const [paused, setPaused] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [samples, setSamples] = useState<ActivitySample[]>([]);
  const pausedRef = useRef(paused),
    refreshRef = useRef<() => void>(() => {});
  useEffect(() => {
    pausedRef.current = paused;
  }, [paused]);
  useEffect(() => {
    let active = true,
      busy = false,
      first = true,
      instance = initial.instanceId;
    const controller = new AbortController();
    async function load() {
      if (busy) return;
      busy = true;
      setLoading(true);
      try {
        const next = await client.get<Snapshot>(
          `stats?endpoint=${endpoint}`,
          controller.signal,
        );
        if (!active) return;
        const changed = instance !== next.instanceId;
        instance = next.instanceId;
        if (changed)
          setNotice("实例已切换，统计与额度缓存已重置。本面板不跨 Pod 聚合。");
        setData(next);
        setError("");
        const reset = changed || first;
        first = false;
        setSamples((prev) =>
          appendSample(reset ? [] : prev, next.now, next.totals.requests),
        );
      } catch (e) {
        if (!active) return;
        if (e instanceof APIError && e.status === 401) onUnauthorized();
        else setError(errorMessage(e));
      } finally {
        busy = false;
        if (active) setLoading(false);
      }
    }
    refreshRef.current = () => {
      void load();
    };
    void load();
    const poll = () => {
      if (!pausedRef.current && !document.hidden) void load();
    };
    const timer = setInterval(poll, 5000);
    document.addEventListener("visibilitychange", poll);
    return () => {
      active = false;
      controller.abort();
      clearInterval(timer);
      document.removeEventListener("visibilitychange", poll);
    };
  }, [client, endpoint, initial.instanceId, onUnauthorized]);
  return {
    data,
    endpoint,
    setEndpoint,
    paused,
    setPaused,
    loading,
    error,
    notice,
    samples,
    refresh: () => refreshRef.current(),
  };
}

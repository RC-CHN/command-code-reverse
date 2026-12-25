import { afterEach, expect, it, vi } from "vitest";
import { APIError, Client } from "./api";
afterEach(() => vi.unstubAllGlobals());
it("uses relative API paths without an empty bearer token and keeps explicit keys in headers only", async () => {
  vi.stubGlobal("document", {
    baseURI: "https://example.test/prefix/dashboard/",
  });
  const fetch = vi
    .fn()
    .mockResolvedValue(new Response('{"authRequired":false}'));
  vi.stubGlobal("fetch", fetch);
  await new Client().get("config");
  expect(String(fetch.mock.calls[0][0])).toBe(
    "https://example.test/prefix/dashboard/api/config",
  );
  expect(fetch.mock.calls[0][1].headers).toEqual({});
  fetch.mockResolvedValue(new Response("{}"));
  await new Client("test-key").get("stats");
  expect(fetch.mock.calls[1][1].headers).toEqual({
    Authorization: "Bearer test-key",
  });
  fetch.mockResolvedValue(new Response("{}", { status: 401 }));
  await expect(new Client().get("stats")).rejects.toBeInstanceOf(APIError);
});

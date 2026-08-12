export type Router = {
  id: string;
  name: string;
  url: string;
  username: string;
  wanIp: string;
  lanIp: string;
  wanInterface: string;
  lanInterface: string;
  mgmtCidr: string;
  insecureTls: boolean;
  createdAt: string;
  updatedAt: string;
};

export type Mapping = {
  service: string;
  publicPort: number;
  privatePort: number;
  protocol: string;
  ruleId: string;
  comment: string;
  disabled: boolean;
};

export type Host = {
  name: string;
  privateIp: string;
  mappings: Mapping[];
};

export type Inventory = {
  hosts: Host[];
  unmanaged: { id: string; comment: string; summary: string }[];
  masquerade: boolean;
};

export type PlannedRule = {
  kind: string;
  comment: string;
  summary: string;
};

export type RouterStatus = {
  reachable: boolean;
  identity?: string;
  version?: string;
  configured: boolean;
  needsBootstrap: boolean;
  missing?: string[];
  error?: string;
  masquerade: boolean;
  mgmtList: boolean;
  mgmtAccept: boolean;
  mgmtDrop: boolean;
  hostCount: number;
  unmanagedCount: number;
  planned?: PlannedRule[];
};

export type RouterSyncResult = {
  router: Router;
  status: RouterStatus;
  updated: string[];
};

export type HostsSyncResult = {
  inventory: Inventory;
  reconciledPending: number;
};

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    credentials: "include",
    headers: { "Content-Type": "application/json", ...(init?.headers || {}) },
    ...init,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error((data as { error?: string }).error || res.statusText);
  }
  return data as T;
}

export const api = {
  me: () => request<{ user: string }>("/api/me"),
  login: (username: string, password: string) =>
    request<{ user: string }>("/api/login", {
      method: "POST",
      body: JSON.stringify({ username, password }),
    }),
  logout: () => request("/api/logout", { method: "POST" }),
  listRouters: () => request<Router[]>("/api/routers"),
  createRouter: (body: Record<string, unknown>) =>
    request<Router>("/api/routers", { method: "POST", body: JSON.stringify(body) }),
  updateRouter: (id: string, body: Record<string, unknown>) =>
    request<Router>(`/api/routers/${id}`, { method: "PATCH", body: JSON.stringify(body) }),
  deleteRouter: (id: string) => request(`/api/routers/${id}`, { method: "DELETE" }),
  moveRouter: (id: string, index: number) =>
    request<Router[]>(`/api/routers/${id}/move`, {
      method: "POST",
      body: JSON.stringify({ index }),
    }),
  testRouter: (id: string) =>
    request<{ ok: boolean; identity: string; version: string }>(`/api/routers/${id}/test`, {
      method: "POST",
    }),
  syncRouter: (id: string) =>
    request<RouterSyncResult>(`/api/routers/${id}/sync`, { method: "POST" }),
  routerStatus: (id: string) => request<RouterStatus>(`/api/routers/${id}/status`),
  bootstrap: (id: string, body: { dryRun?: boolean; disableTelnet?: boolean }) =>
    request<RouterStatus>(`/api/routers/${id}/bootstrap`, {
      method: "POST",
      body: JSON.stringify(body),
    }),
  inventory: (id: string) => request<Inventory>(`/api/routers/${id}/hosts`),
  syncHosts: (id: string) =>
    request<HostsSyncResult>(`/api/routers/${id}/hosts/sync`, { method: "POST" }),
  createHost: (id: string, body: unknown) =>
    request<Host>(`/api/routers/${id}/hosts`, { method: "POST", body: JSON.stringify(body) }),
  getHost: (id: string, name: string) => request<Host>(`/api/routers/${id}/hosts/${encodeURIComponent(name)}`),
  patchHost: (id: string, name: string, body: unknown) =>
    request<Host>(`/api/routers/${id}/hosts/${encodeURIComponent(name)}`, {
      method: "PATCH",
      body: JSON.stringify(body),
    }),
  deleteHost: (id: string, name: string) =>
    request(`/api/routers/${id}/hosts/${encodeURIComponent(name)}`, { method: "DELETE" }),
  moveHost: (id: string, name: string, index: number) =>
    request<Inventory>(`/api/routers/${id}/hosts/${encodeURIComponent(name)}/move`, {
      method: "POST",
      body: JSON.stringify({ index }),
    }),
  addMapping: (id: string, name: string, body: unknown) =>
    request<Host>(`/api/routers/${id}/hosts/${encodeURIComponent(name)}/mappings`, {
      method: "POST",
      body: JSON.stringify(body),
    }),
  deleteMapping: (id: string, name: string, service: string) =>
    request<Host>(
      `/api/routers/${id}/hosts/${encodeURIComponent(name)}/mappings/${encodeURIComponent(service)}`,
      { method: "DELETE" }
    ),
  moveMapping: (id: string, name: string, service: string, index: number) =>
    request<Host>(
      `/api/routers/${id}/hosts/${encodeURIComponent(name)}/mappings/${encodeURIComponent(service)}/move`,
      { method: "POST", body: JSON.stringify({ index }) }
    ),
};

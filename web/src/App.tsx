import { useEffect, useMemo, useState } from "react";
import { Link, Navigate, Route, Routes, useLocation, useNavigate, useParams } from "react-router-dom";
import { api, type Host, type Inventory, type Mapping, type Router, type RouterStatus } from "./api";
import {
  Badge,
  Button,
  ButtonLink,
  DataTable,
  DragHandle,
  ErrorBox,
  Field,
  Input,
  Modal,
  PageHeader,
  Panel,
  Select,
  Td,
  Th,
  cx,
  useRowDragReorder,
} from "./ui";

type RouterForm = {
  name: string;
  url: string;
  username: string;
  password: string;
  wanIp: string;
  lanIp: string;
  wanInterface: string;
  lanInterface: string;
  mgmtCidr: string;
  insecureTls: boolean;
};

const emptyRouterForm = (): RouterForm => ({
  name: "",
  url: "https://",
  username: "admin",
  password: "",
  wanIp: "",
  lanIp: "",
  wanInterface: "ether1",
  lanInterface: "ether2",
  mgmtCidr: "",
  insecureTls: true,
});

function useAuth() {
  const [user, setUser] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    api
      .me()
      .then((m) => setUser(m.user))
      .catch(() => setUser(null))
      .finally(() => setLoading(false));
  }, []);

  return { user, setUser, loading };
}

export default function App() {
  const { user, setUser, loading } = useAuth();
  const [routers, setRouters] = useState<Router[]>([]);
  const [selectedId, setSelectedId] = useState<string>(() => localStorage.getItem("selectedRouter") || "");

  const refreshRouters = async () => {
    const list = await api.listRouters();
    setRouters(list);
    if ((!selectedId || !list.some((r) => r.id === selectedId)) && list.length) {
      setSelectedId(list[0].id);
      localStorage.setItem("selectedRouter", list[0].id);
    }
    if (list.length === 0) {
      setSelectedId("");
      localStorage.removeItem("selectedRouter");
    }
  };

  useEffect(() => {
    if (!user) return;
    refreshRouters().catch(() => setRouters([]));
  }, [user]);

  useEffect(() => {
    if (selectedId) localStorage.setItem("selectedRouter", selectedId);
  }, [selectedId]);

  if (loading) {
    return <div className="grid min-h-screen place-items-center text-mute">Yükleniyor…</div>;
  }

  if (!user) {
    return <LoginPage onLogin={(u) => setUser(u)} />;
  }

  return (
    <div className="grid min-h-screen grid-rows-[auto_1fr]">
      <header className="sticky top-0 z-10 flex flex-wrap items-center gap-5 border-b border-line bg-bg/85 px-6 py-3.5 backdrop-blur-md">
        <div className="text-[1.05rem] font-bold tracking-wide">
          MikroTik <span className="text-accent">NAT Panel</span>
        </div>
        <nav className="flex flex-1 gap-3">
          <NavLink to="/">Cihazlar</NavLink>
          <NavLink to="/forwards">Yönlendirmeler</NavLink>
        </nav>
        <div className="flex items-center gap-3">
          <Select
            className="min-w-[180px]"
            value={selectedId}
            onChange={(e) => setSelectedId(e.target.value)}
            aria-label="Aktif MikroTik"
          >
            <option value="">Cihaz seç…</option>
            {routers.map((r) => (
              <option key={r.id} value={r.id}>
                {r.name}
              </option>
            ))}
          </Select>
          <span className="text-mute">{user}</span>
          <Button
            variant="ghost"
            onClick={async () => {
              await api.logout();
              setUser(null);
            }}
          >
            Çıkış
          </Button>
        </div>
      </header>
      <main className="mx-auto w-full max-w-[1100px] p-6 max-md:p-4">
        <Routes>
          <Route
            path="/"
            element={
              <DevicesPage
                routerId={selectedId}
                routers={routers}
                onRefresh={refreshRouters}
                onSelect={setSelectedId}
              />
            }
          />
          <Route path="/forwards" element={<ForwardsPage routerId={selectedId} routers={routers} />} />
          <Route path="/forwards/new" element={<NewForwardPage routerId={selectedId} />} />
          <Route path="/forwards/:name" element={<ForwardDetailPage routerId={selectedId} />} />
          <Route path="/servers/*" element={<Navigate to="/forwards" replace />} />
          <Route path="/hosts/*" element={<Navigate to="/forwards" replace />} />
          <Route path="/routers" element={<Navigate to="/" replace />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </main>
    </div>
  );
}

function NavLink({ to, children }: { to: string; children: React.ReactNode }) {
  const loc = useLocation();
  const active = to === "/" ? loc.pathname === "/" : loc.pathname.startsWith(to);
  return (
    <Link
      to={to}
      className={cx(
        "rounded-md px-2.5 py-1.5 text-mute hover:bg-soft hover:text-ink",
        active && "bg-soft text-ink"
      )}
    >
      {children}
    </Link>
  );
}

function LoginPage({ onLogin }: { onLogin: (u: string) => void }) {
  const [username, setUsername] = useState("admin");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  return (
    <div className="grid min-h-screen place-items-center p-6">
      <Panel className="w-full max-w-[400px] animate-[rise_0.35s_ease]">
        <h1 className="m-0 mb-1 text-2xl font-semibold">MikroTik NAT Panel</h1>
        <p className="mb-5 mt-0 text-mute">NAT port yönlendirmelerini tek panelden yönetin.</p>
        <form
          className="grid gap-3.5"
          onSubmit={async (e) => {
            e.preventDefault();
            setBusy(true);
            setError("");
            try {
              const res = await api.login(username, password);
              onLogin(res.user);
            } catch (err) {
              setError(err instanceof Error ? err.message : "Giriş başarısız");
            } finally {
              setBusy(false);
            }
          }}
        >
          <Field label="Kullanıcı">
            <Input value={username} onChange={(e) => setUsername(e.target.value)} autoComplete="username" />
          </Field>
          <Field label="Şifre">
            <Input
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              autoComplete="current-password"
            />
          </Field>
          {error && <ErrorBox>{error}</ErrorBox>}
          <Button variant="primary" disabled={busy}>
            {busy ? "Giriş…" : "Giriş yap"}
          </Button>
        </form>
      </Panel>
    </div>
  );
}

function DevicesPage({
  routerId,
  routers,
  onRefresh,
  onSelect,
}: {
  routerId: string;
  routers: Router[];
  onRefresh: () => Promise<void>;
  onSelect: (id: string) => void;
}) {
  const [statuses, setStatuses] = useState<Record<string, RouterStatus>>({});
  const [error, setError] = useState("");
  const [showAdd, setShowAdd] = useState(false);
  const [bootId, setBootId] = useState<string | null>(null);
  const [syncingId, setSyncingId] = useState<string | null>(null);
  const selected = routers.find((r) => r.id === routerId);
  const selectedStatus = routerId ? statuses[routerId] : undefined;
  const routerDrag = useRowDragReorder(async (from, to) => {
    const item = routers[from];
    if (!item) return;
    try {
      await api.moveRouter(item.id, to);
      await onRefresh();
    } catch (e) {
      alert(e instanceof Error ? e.message : "Sıralama başarısız");
    }
  });

  useEffect(() => {
    routers.forEach((r) => {
      api
        .routerStatus(r.id)
        .then((st) => setStatuses((prev) => ({ ...prev, [r.id]: st })))
        .catch(() => undefined);
    });
  }, [routers]);

  useEffect(() => {
    if (!routerId) return;
    setError("");
    api
      .routerStatus(routerId)
      .then((st) => setStatuses((prev) => ({ ...prev, [routerId]: st })))
      .catch((e) => setError(e.message));
  }, [routerId]);

  const syncRouter = async (id: string) => {
    setSyncingId(id);
    setError("");
    try {
      const res = await api.syncRouter(id);
      await onRefresh();
      setStatuses((p) => ({ ...p, [id]: res.status }));
    } catch (e) {
      setError(e instanceof Error ? e.message : "Senkronizasyon başarısız");
    } finally {
      setSyncingId(null);
    }
  };

  return (
    <div className="grid gap-4">
      <PageHeader
        title="Cihazlar"
        subtitle="MikroTik envanteri, durum ve baseline yapılandırma."
        action={<Button variant="primary" onClick={() => setShowAdd(true)}>MikroTik ekle</Button>}
      />

      <Panel>
        <DataTable>
          <thead>
            <tr>
              <Th></Th>
              <Th>Ad</Th>
              <Th>WAN</Th>
              <Th>LAN</Th>
              <Th>Durum</Th>
              <Th />
            </tr>
          </thead>
          <tbody>
            {routers.map((r, i) => {
              const st = statuses[r.id];
              const active = r.id === routerId;
              const row = routerDrag.rowProps(i);
              return (
                <tr
                  key={r.id}
                  {...row}
                  className={cx(active && "bg-accent/10", row.className)}
                >
                  <Td>
                    <DragHandle {...routerDrag.handleProps(i)} />
                  </Td>
                  <Td>
                    <strong>{r.name}</strong>
                    <div className="font-mono text-sm text-mute">{r.url}</div>
                  </Td>
                  <Td mono>{r.wanIp}</Td>
                  <Td mono>{r.lanIp || "—"}</Td>
                  <Td>{st ? <StatusBadge status={st} /> : <span className="text-mute">…</span>}</Td>
                  <Td>
                    <div className="flex flex-wrap gap-2.5">
                      <Button onClick={() => onSelect(r.id)}>{active ? "Seçili" : "Seç"}</Button>
                      <Button
                        onClick={async () => {
                          try {
                            await api.testRouter(r.id);
                            const s = await api.routerStatus(r.id);
                            setStatuses((p) => ({ ...p, [r.id]: s }));
                          } catch (e) {
                            alert(e instanceof Error ? e.message : "Test başarısız");
                          }
                        }}
                      >
                        Test
                      </Button>
                      <Button disabled={syncingId === r.id} onClick={() => syncRouter(r.id)}>
                        {syncingId === r.id ? "Senkronize…" : "Senkronize"}
                      </Button>
                      {st?.needsBootstrap && (
                        <Button variant="primary" onClick={() => setBootId(r.id)}>
                          Yapılandır
                        </Button>
                      )}
                      <Button
                        variant="danger"
                        onClick={async () => {
                          if (!confirm(`${r.name} silinsin mi?`)) return;
                          await api.deleteRouter(r.id);
                          await onRefresh();
                        }}
                      >
                        Sil
                      </Button>
                    </div>
                  </Td>
                </tr>
              );
            })}
            {routers.length === 0 && (
              <tr>
                <Td colSpan={6} className="text-mute">
                  Henüz MikroTik yok. Sağ üstten ekleyin.
                </Td>
              </tr>
            )}
          </tbody>
        </DataTable>
      </Panel>

      {selected && (
        <Panel className="grid gap-4">
          <div>
            <h2 className="m-0 mb-1 text-lg font-semibold">{selected.name}</h2>
            <p className="m-0 font-mono text-mute">
              WAN {selected.wanIp}
              {selected.lanIp ? ` · LAN ${selected.lanIp}` : ""} · {selected.url}
            </p>
          </div>
          {error && <ErrorBox>{error}</ErrorBox>}
          {selectedStatus && (
            <>
              <div className="flex flex-wrap items-center gap-2.5">
                <StatusBadge status={selectedStatus} />
                {selectedStatus.identity && (
                  <span className="text-mute">
                    Identity: <span className="font-mono">{selectedStatus.identity}</span>
                  </span>
                )}
                {selectedStatus.version && (
                  <span className="text-mute">
                    ROS: <span className="font-mono">{selectedStatus.version}</span>
                  </span>
                )}
              </div>
              <div className="flex flex-wrap gap-2.5">
                <Button disabled={syncingId === selected.id} onClick={() => syncRouter(selected.id)}>
                  {syncingId === selected.id ? "Senkronize…" : "Senkronize"}
                </Button>
                <Badge>Yönlendirme: {selectedStatus.hostCount}</Badge>
                <Badge>Yönetilmeyen kural: {selectedStatus.unmanagedCount}</Badge>
                <Badge tone={selectedStatus.masquerade ? "ok" : "warn"}>
                  Masquerade {selectedStatus.masquerade ? "var" : "yok"}
                </Badge>
              </div>
              {selectedStatus.needsBootstrap && (
                <div className="flex flex-wrap items-center gap-2.5">
                  <span className="text-mute">Baseline FW/NAT eksik.</span>
                  <Button variant="primary" onClick={() => setBootId(selected.id)}>
                    Yapılandır
                  </Button>
                </div>
              )}
              {selectedStatus.missing && selectedStatus.missing.length > 0 && (
                <ul className="m-0 list-disc pl-4 text-mute">
                  {selectedStatus.missing.map((m) => (
                    <li key={m}>{m}</li>
                  ))}
                </ul>
              )}
            </>
          )}
        </Panel>
      )}

      {showAdd && (
        <AddRouterModal
          onClose={() => setShowAdd(false)}
          onCreated={async (id) => {
            setShowAdd(false);
            await onRefresh();
            onSelect(id);
          }}
        />
      )}

      {bootId && (
        <BootstrapModal
          routerId={bootId}
          onClose={() => setBootId(null)}
          onDone={async () => {
            const s = await api.routerStatus(bootId);
            setStatuses((p) => ({ ...p, [bootId]: s }));
            setBootId(null);
            await onRefresh();
          }}
        />
      )}
    </div>
  );
}

function AddRouterModal({
  onClose,
  onCreated,
}: {
  onClose: () => void;
  onCreated: (id: string) => Promise<void>;
}) {
  const [form, setForm] = useState<RouterForm>(emptyRouterForm);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  return (
    <Modal onClose={onClose} wide>
      <div className="grid gap-4">
        <div>
          <h2 className="m-0 mb-2 text-xl font-semibold">MikroTik ekle</h2>
          <p className="m-0 text-mute">REST erişimi olan bir cihaz kaydedin. Credential’lar şifreli saklanır.</p>
        </div>
        <form
          className="grid gap-4"
          onSubmit={async (e) => {
            e.preventDefault();
            setBusy(true);
            setError("");
            try {
              const created = await api.createRouter(form);
              await onCreated(created.id);
            } catch (err) {
              setError(err instanceof Error ? err.message : "Kayıt başarısız");
            } finally {
              setBusy(false);
            }
          }}
        >
          <div className="grid grid-cols-[repeat(auto-fit,minmax(220px,1fr))] gap-3.5">
            {(
              [
                ["name", "Ad", "text"],
                ["url", "URL", "text"],
                ["username", "Kullanıcı", "text"],
                ["password", "Şifre", "password"],
                ["wanIp", "WAN IP", "text"],
                ["lanIp", "LAN IP", "text"],
                ["wanInterface", "WAN interface", "text"],
                ["lanInterface", "LAN interface", "text"],
                ["mgmtCidr", "MGMT CIDR", "text"],
              ] as const
            ).map(([key, label, type]) => (
              <Field key={key} label={label}>
                <Input
                  type={type}
                  value={String(form[key])}
                  onChange={(e) => setForm({ ...form, [key]: e.target.value })}
                  required={key !== "mgmtCidr"}
                  autoComplete={type === "password" ? "new-password" : "off"}
                />
              </Field>
            ))}
          </div>
          <label className="flex items-center gap-2 text-mute">
            <input
              type="checkbox"
              checked={form.insecureTls}
              onChange={(e) => setForm({ ...form, insecureTls: e.target.checked })}
            />
            Self-signed TLS kabul et
          </label>
          {error && <ErrorBox>{error}</ErrorBox>}
          <div className="flex flex-wrap gap-2.5">
            <Button type="button" onClick={onClose}>
              İptal
            </Button>
            <Button variant="primary" disabled={busy}>
              {busy ? "Ekleniyor…" : "Ekle"}
            </Button>
          </div>
        </form>
      </div>
    </Modal>
  );
}

function StatusBadge({ status }: { status: RouterStatus }) {
  if (!status.reachable) return <Badge tone="err">Ulaşılamıyor</Badge>;
  if (status.needsBootstrap) return <Badge tone="warn">Yapılandırılmalı</Badge>;
  return <Badge tone="ok">Hazır</Badge>;
}

function BootstrapModal({
  routerId,
  onClose,
  onDone,
}: {
  routerId: string;
  onClose: () => void;
  onDone: () => Promise<void>;
}) {
  const [plan, setPlan] = useState<RouterStatus | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [disableTelnet, setDisableTelnet] = useState(true);

  useEffect(() => {
    api
      .bootstrap(routerId, { dryRun: true })
      .then(setPlan)
      .catch((e) => setError(e.message));
  }, [routerId]);

  return (
    <Modal onClose={onClose}>
      <div className="grid gap-4">
        <div>
          <h2 className="m-0 mb-2 text-xl font-semibold">Baseline yapılandırma</h2>
          <p className="m-0 text-mute">MGMT filter, address-list ve WAN masquerade kuralları eklenecek.</p>
        </div>
        {error && <ErrorBox>{error}</ErrorBox>}
        {plan && (
          <ul className="m-0 list-disc pl-4 text-mute">
            {(plan.planned || []).map((p) => (
              <li key={p.comment}>
                <span className="font-mono">{p.kind}</span> — {p.summary}
              </li>
            ))}
            {(plan.planned || []).length === 0 && <li>Eklenecek kural yok (zaten yapılandırılmış).</li>}
          </ul>
        )}
        <label className="flex items-center gap-2 text-mute">
          <input type="checkbox" checked={disableTelnet} onChange={(e) => setDisableTelnet(e.target.checked)} />
          Telnet servisini kapat
        </label>
        <div className="flex flex-wrap gap-2.5">
          <Button onClick={onClose}>İptal</Button>
          <Button
            variant="primary"
            disabled={busy || !plan || (plan.planned || []).length === 0}
            onClick={async () => {
              setBusy(true);
              setError("");
              try {
                await api.bootstrap(routerId, { dryRun: false, disableTelnet });
                await onDone();
              } catch (e) {
                setError(e instanceof Error ? e.message : "Hata");
              } finally {
                setBusy(false);
              }
            }}
          >
            {busy ? "Uygulanıyor…" : "Uygula"}
          </Button>
        </div>
      </div>
    </Modal>
  );
}

function ForwardsPage({ routerId, routers }: { routerId: string; routers: Router[] }) {
  const [inv, setInv] = useState<Inventory | null>(null);
  const [error, setError] = useState("");
  const [syncing, setSyncing] = useState(false);
  const [showMap, setShowMap] = useState(false);
  const navigate = useNavigate();
  const wanIp = routers.find((r) => r.id === routerId)?.wanIp ?? "";
  const hosts = inv?.hosts || [];
  const hostDrag = useRowDragReorder(async (from, to) => {
    const item = hosts[from];
    if (!item) return;
    try {
      setInv(await api.moveHost(routerId, item.name, to));
    } catch (e) {
      setError(e instanceof Error ? e.message : "Sıralama başarısız");
    }
  });

  useEffect(() => {
    if (!routerId) return;
    api
      .inventory(routerId)
      .then(setInv)
      .catch((e) => setError(e.message));
  }, [routerId]);

  const syncHosts = async () => {
    if (!routerId) return;
    setSyncing(true);
    setError("");
    try {
      const res = await api.syncHosts(routerId);
      setInv(res.inventory);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Senkronizasyon başarısız");
    } finally {
      setSyncing(false);
    }
  };

  if (!routerId) {
    return <p className="text-mute">Önce üstten bir MikroTik seçin.</p>;
  }

  return (
    <div className="grid gap-4">
      <PageHeader
        title="Yönlendirmeler"
        subtitle="NAT dst-nat kurallarından türetilen port yönlendirme grupları. Satırları sürükleyerek sıralayın."
        action={
          <div className="flex flex-wrap gap-2.5">
            <Button disabled={syncing} onClick={syncHosts}>
              {syncing ? "Senkronize…" : "Senkronize"}
            </Button>
            <ButtonLink variant="primary" to="/forwards/new">
              Yönlendirme ekle
            </ButtonLink>
          </div>
        }
      />
      {error && <ErrorBox>{error}</ErrorBox>}
      <Panel>
        <DataTable>
          <thead>
            <tr>
              <Th></Th>
              <Th>Ad</Th>
              <Th>Dahili IP</Th>
              <Th>Portlar</Th>
              <Th />
            </tr>
          </thead>
          <tbody>
            {hosts.map((h, i) => {
              const row = hostDrag.rowProps(i);
              return (
                <tr
                  key={h.name}
                  {...row}
                  className={cx("cursor-pointer hover:bg-soft/50", row.className)}
                  onClick={() => navigate(`/forwards/${h.name}`)}
                >
                  <Td>
                    <div onClick={(e) => e.stopPropagation()}>
                      <DragHandle {...hostDrag.handleProps(i)} />
                    </div>
                  </Td>
                  <Td mono>{h.name}</Td>
                  <Td mono>{h.privateIp}</Td>
                  <Td>{h.mappings.length}</Td>
                  <Td>
                    <Link to={`/forwards/${h.name}`} onClick={(e) => e.stopPropagation()}>
                      Detay
                    </Link>
                  </Td>
                </tr>
              );
            })}
            {inv && inv.hosts.length === 0 && (
              <tr>
                <Td colSpan={5} className="text-mute">
                  Yönlendirme yok. Yeni yönlendirme ekleyin.
                </Td>
              </tr>
            )}
          </tbody>
        </DataTable>
      </Panel>
      {inv && inv.unmanaged.length > 0 && (
        <Panel>
          <h3 className="mt-0">Yönetilmeyen kurallar</h3>
          <ul className="m-0 list-disc pl-4 text-mute">
            {inv.unmanaged.map((u) => (
              <li key={u.id}>
                <span className="font-mono">{u.comment || u.id}</span> — {u.summary}
              </li>
            ))}
          </ul>
        </Panel>
      )}

      <div className="flex justify-center pb-2">
        <Button disabled={!inv || hosts.length === 0} onClick={() => setShowMap(true)}>
          Port haritası
        </Button>
      </div>

      {showMap && inv && (
        <ForwardsMapModal hosts={hosts} wanIp={wanIp} onClose={() => setShowMap(false)} />
      )}
    </div>
  );
}

function formatEndpointMapping(wanIp: string, privateIp: string, m: Mapping) {
  const proto = (m.protocol || "tcp").toUpperCase();
  const external = wanIp ? `${wanIp}:${m.publicPort}` : `:${m.publicPort}`;
  return `${external} → ${privateIp}:${m.privatePort} (${proto})`;
}

function buildForwardMapText(hosts: Host[], wanIp: string): string {
  const lines: string[] = [];
  if (wanIp) {
    lines.push(`WAN ${wanIp}`);
    lines.push("");
  }
  for (const h of hosts) {
    lines.push(`${h.name}\t${h.privateIp}`);
    if (h.mappings.length === 0) {
      lines.push("  — port yok");
    } else {
      for (const m of h.mappings) {
        lines.push(`  ${m.service}\t${formatEndpointMapping(wanIp, h.privateIp, m)}`);
      }
    }
    lines.push("");
  }
  return lines.join("\n").trimEnd();
}

function ForwardsMapModal({
  hosts,
  wanIp,
  onClose,
}: {
  hosts: Host[];
  wanIp: string;
  onClose: () => void;
}) {
  const [copied, setCopied] = useState(false);
  const totalMappings = useMemo(
    () => hosts.reduce((n, h) => n + h.mappings.length, 0),
    [hosts]
  );
  const mapText = useMemo(() => buildForwardMapText(hosts, wanIp), [hosts, wanIp]);

  const copyMap = async () => {
    try {
      await navigator.clipboard.writeText(mapText);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      setCopied(false);
    }
  };

  return (
    <Modal onClose={onClose} wide>
      <div className="grid max-h-[80vh] gap-4">
        <div>
          <h2 className="m-0 mb-1 text-xl font-semibold">Port haritası</h2>
          <p className="m-0 text-mute">
            {wanIp && (
              <>
                WAN <span className="font-mono text-ink">{wanIp}</span>
                {" · "}
              </>
            )}
            {hosts.length} sunucu · {totalMappings} port kuralı
          </p>
        </div>

        <div className="overflow-auto rounded-lg border border-line">
          <DataTable>
            <thead className="sticky top-0 bg-elev">
              <tr>
                <Th>Sunucu</Th>
                <Th>Servis</Th>
                <Th>Port yönlendirme</Th>
              </tr>
            </thead>
            <tbody>
              {hosts.flatMap((h) =>
                h.mappings.length === 0
                  ? [
                    <tr key={`${h.name}-empty`}>
                      <Td mono className="font-semibold text-ink">
                        {h.name}
                      </Td>
                      <Td colSpan={3} className="text-mute">
                        Port yok
                      </Td>
                    </tr>,
                  ]
                  : h.mappings.map((m) => (
                    <tr key={m.ruleId || `${h.name}-${m.service}`}>
                      <Td mono className="font-semibold text-ink">
                        {h.name}
                      </Td>
                      <Td>{m.service}</Td>
                      <Td mono>{formatEndpointMapping(wanIp, h.privateIp, m)}</Td>
                    </tr>
                  ))
              )}
            </tbody>
          </DataTable>
        </div>

        <details className="text-sm text-mute">
          <summary className="cursor-pointer select-none text-ink">Metin özeti</summary>
          <pre className="mt-2 max-h-48 overflow-auto rounded-lg border border-line bg-input p-3 font-mono text-xs leading-relaxed text-ink">
            {mapText}
          </pre>
        </details>

        <div className="flex flex-wrap gap-2.5">
          <Button type="button" onClick={copyMap}>
            {copied ? "Kopyalandı" : "Metni kopyala"}
          </Button>
          <Button type="button" onClick={onClose}>
            Kapat
          </Button>
        </div>
      </div>
    </Modal>
  );
}

function ProtocolSelect({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  return (
    <Select value={value} onChange={(e) => onChange(e.target.value)}>
      <option value="tcp">TCP</option>
      <option value="udp">UDP</option>
    </Select>
  );
}

function NewForwardPage({ routerId }: { routerId: string }) {
  const navigate = useNavigate();
  const [name, setName] = useState("");
  const [privateIp, setPrivateIp] = useState("");
  const [error, setError] = useState("");

  if (!routerId) return <p className="text-mute">MikroTik seçin.</p>;

  return (
    <div className="grid gap-4">
      <PageHeader
        title="Yönlendirme ekle"
        subtitle="Önce ad ve dahili IP kaydedilir. Port kurallarını detay sayfasından ekleyebilirsiniz."
      />
      <Panel>
        <form
          className="grid gap-4"
          onSubmit={async (e) => {
            e.preventDefault();
            setError("");
            try {
              await api.createHost(routerId, {
                name,
                privateIp,
                mappings: [],
              });
              navigate(`/forwards/${name}`);
            } catch (err) {
              setError(err instanceof Error ? err.message : "Oluşturma başarısız");
            }
          }}
        >
          <div className="grid grid-cols-[repeat(auto-fit,minmax(220px,1fr))] gap-3.5">
            <Field label="Ad">
              <Input value={name} onChange={(e) => setName(e.target.value)} required placeholder="cp-4" />
            </Field>
            <Field label="Dahili IP">
              <Input
                value={privateIp}
                onChange={(e) => setPrivateIp(e.target.value)}
                required
                placeholder="10.0.0.10"
              />
            </Field>
          </div>
          {error && <ErrorBox>{error}</ErrorBox>}
          <div className="flex flex-wrap gap-2.5">
            <ButtonLink to="/forwards">İptal</ButtonLink>
            <Button variant="primary">Oluştur</Button>
          </div>
        </form>
      </Panel>
    </div>
  );
}

function ForwardDetailPage({ routerId }: { routerId: string }) {
  const { name = "" } = useParams();
  const navigate = useNavigate();
  const [host, setHost] = useState<Host | null>(null);
  const [error, setError] = useState("");
  const [editName, setEditName] = useState("");
  const [privateIp, setPrivateIp] = useState("");
  const [svc, setSvc] = useState("");
  const [pub, setPub] = useState(0);
  const [priv, setPriv] = useState(0);
  const [proto, setProto] = useState("tcp");
  const mappingDrag = useRowDragReorder(async (from, to) => {
    const item = host?.mappings[from];
    if (!item || !host) return;
    try {
      setHost(await api.moveMapping(routerId, name, item.service, to));
    } catch (err) {
      setError(err instanceof Error ? err.message : "Sıralama başarısız");
    }
  });

  const load = async (hostName = name) => {
    const h = await api.getHost(routerId, hostName);
    setHost(h);
    setEditName(h.name);
    setPrivateIp(h.privateIp);
  };

  useEffect(() => {
    if (!routerId || !name) return;
    load().catch((e) => setError(e.message));
  }, [routerId, name]);

  const title = useMemo(() => name, [name]);

  if (!routerId) return <p className="text-mute">MikroTik seçin.</p>;
  if (!host && !error) return <p className="text-mute">Yükleniyor…</p>;

  return (
    <div className="grid gap-4">
      <PageHeader
        title={title}
        subtitle="Port yönlendirme yönetimi"
        mono
        action={
          <Button
            variant="danger"
            onClick={async () => {
              if (!confirm(`${name} ve tüm yönlendirmeleri silinsin mi?`)) return;
              try {
                await api.deleteHost(routerId, name);
                navigate("/forwards");
              } catch (err) {
                setError(err instanceof Error ? err.message : "Silme başarısız");
              }
            }}
          >
            Sil
          </Button>
        }
      />
      {error && <ErrorBox>{error}</ErrorBox>}
      {host && (
        <>
          <Panel>
            <form
              className="grid gap-4"
              onSubmit={async (e) => {
                e.preventDefault();
                setError("");
                try {
                  const h = await api.patchHost(routerId, name, { name: editName, privateIp });
                  setHost(h);
                  if (h.name !== name) {
                    navigate(`/forwards/${h.name}`, { replace: true });
                  }
                } catch (err) {
                  setError(err instanceof Error ? err.message : "Güncelleme başarısız");
                }
              }}
            >
              <div className="grid grid-cols-[repeat(auto-fit,minmax(220px,1fr))] gap-3.5">
                <Field label="Ad">
                  <Input value={editName} onChange={(e) => setEditName(e.target.value)} required />
                </Field>
                <Field label="Dahili IP">
                  <Input value={privateIp} onChange={(e) => setPrivateIp(e.target.value)} required />
                </Field>
              </div>
              <Button variant="primary" className="justify-self-start">
                Kaydet
              </Button>
            </form>
          </Panel>

          <Panel>
            <DataTable>
              <thead>
                <tr>
                  <Th></Th>
                  <Th>Servis</Th>
                  <Th>Dış port</Th>
                  <Th>Dahili port</Th>
                  <Th>Proto</Th>
                  <Th />
                </tr>
              </thead>
              <tbody>
                {host.mappings.length === 0 && (
                  <tr>
                    <Td colSpan={6} className="text-mute">
                      Henüz port kuralı yok. Aşağıdan ekleyebilirsiniz.
                    </Td>
                  </tr>
                )}
                {host.mappings.map((m, i) => {
                  const row = mappingDrag.rowProps(i);
                  return (
                    <tr key={m.ruleId} {...row} className={row.className}>
                      <Td>
                        <DragHandle {...mappingDrag.handleProps(i)} />
                      </Td>
                      <Td>{m.service}</Td>
                      <Td mono>{m.publicPort}</Td>
                      <Td mono>{m.privatePort}</Td>
                      <Td mono>{(m.protocol || "tcp").toUpperCase()}</Td>
                      <Td>
                        <Button
                          variant="danger"
                          onClick={async () => {
                            if (!confirm(`${m.service} silinsin mi?`)) return;
                            try {
                              const h = await api.deleteMapping(routerId, name, m.service);
                              setHost(h);
                              setPrivateIp(h.privateIp);
                              setEditName(h.name);
                              setError("");
                            } catch (err) {
                              setError(err instanceof Error ? err.message : "Silme başarısız");
                            }
                          }}
                        >
                          Sil
                        </Button>
                      </Td>
                    </tr>
                  );
                })}
              </tbody>
            </DataTable>
          </Panel>

          <Panel>
            <form
              className="grid gap-4"
              onSubmit={async (e) => {
                e.preventDefault();
                try {
                  await api.addMapping(routerId, name, {
                    service: svc,
                    publicPort: pub,
                    privatePort: priv,
                    protocol: proto,
                  });
                  setSvc("");
                  setPub(0);
                  setPriv(0);
                  setProto("tcp");
                  await load();
                } catch (err) {
                  setError(err instanceof Error ? err.message : "Ekleme başarısız");
                }
              }}
            >
              <h3 className="m-0">Port ekle</h3>
              <div className="grid grid-cols-[repeat(auto-fit,minmax(220px,1fr))] gap-3.5">
                <Field label="Servis">
                  <Input value={svc} onChange={(e) => setSvc(e.target.value)} required placeholder="HTTP" />
                </Field>
                <Field label="Dış port">
                  <Input type="number" value={pub || ""} onChange={(e) => setPub(Number(e.target.value))} required />
                </Field>
                <Field label="Dahili port">
                  <Input type="number" value={priv || ""} onChange={(e) => setPriv(Number(e.target.value))} required />
                </Field>
                <Field label="Proto">
                  <ProtocolSelect value={proto} onChange={setProto} />
                </Field>
              </div>
              <Button variant="primary" className="justify-self-start">
                Ekle
              </Button>
            </form>
          </Panel>
        </>
      )}
    </div>
  );
}

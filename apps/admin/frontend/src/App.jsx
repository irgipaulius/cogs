import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  Chart as ChartJS,
  CategoryScale,
  LinearScale,
  PointElement,
  LineElement,
  Title,
  Tooltip,
  Legend,
  Filler,
} from 'chart.js';
import { Line } from 'react-chartjs-2';
import { AppDetailView, RETRY_TIP, DELETE_CONFIRM, deployModeLabel } from './appDetail.jsx';
import { AddAppModal, AddAppTrigger } from './AddAppModal.jsx';
import { CogsMark, CogsLogo } from './CogsMark.jsx';

ChartJS.register(CategoryScale, LinearScale, PointElement, LineElement, Title, Tooltip, Legend, Filler);

const PERMS = ['metrics.read', 'logs.read', 'sql.read', 'sql.write', 'redeploy', 'users.manage'];
const MAX_POINTS = 900;
const CHART_GRID = 'rgba(255, 255, 255, 0.06)';
const CHART_TICK = 'rgba(244, 244, 245, 0.45)';

function parseHash() {
  const raw = (window.location.hash || '#overview').slice(1);
  if (raw.startsWith('app/')) {
    const rest = raw.slice(4);
    const slash = rest.indexOf('/');
    if (slash === -1) {
      return { panel: 'app', app: rest, appTab: 'hosting' };
    }
    return { panel: 'app', app: rest.slice(0, slash), appTab: rest.slice(slash + 1) || 'hosting' };
  }
  return { panel: raw || 'overview', app: null, appTab: null };
}

async function api(path, opts = {}) {
  const r = await fetch(path, {
    credentials: 'include',
    headers: { 'Content-Type': 'application/json', ...(opts.headers || {}) },
    ...opts,
  });
  const ct = r.headers.get('content-type') || '';
  const isJSON = ct.includes('json');
  const body = isJSON ? await r.json().catch(() => null) : await r.text();
  if (r.status === 401) throw new Error('Session expired — sign in again.');
  if (!r.ok) {
    if (body && typeof body === 'object' && body.error) {
      throw new Error(body.error);
    }
    if (typeof body === 'string' && body.includes('<!DOCTYPE html>')) {
      throw new Error(
        'Admin API unreachable (502). Check cogs-admin is running and the tunnel is healthy.',
      );
    }
    const msg = typeof body === 'string' ? body.trim().slice(0, 400) : JSON.stringify(body);
    throw new Error(msg || `Request failed (${r.status})`);
  }
  return body ?? {};
}

function fmtBytes(n) {
  if (!n) return '—';
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KiB`;
  return `${(n / (1024 * 1024)).toFixed(1)} MiB`;
}

function StreamingChart({ title, labels, data, color }) {
  const chartRef = useRef(null);
  const dataset = useMemo(
    () => ({
      labels,
      datasets: [
        {
          label: title,
          data,
          borderColor: color,
          backgroundColor: `${color}33`,
          fill: true,
          tension: 0.25,
          pointRadius: 0,
          borderWidth: 2,
        },
      ],
    }),
    [title, labels, data, color],
  );
  return (
    <div className="card chart-card">
      <h3>{title}</h3>
      <div className="chart-wrap">
        <Line
          ref={chartRef}
          data={dataset}
          options={{
            responsive: true,
            maintainAspectRatio: false,
            animation: false,
            interaction: { intersect: false, mode: 'index' },
            plugins: { legend: { display: false } },
            scales: {
              x: { display: false },
              y: {
                grid: { color: CHART_GRID },
                ticks: { color: CHART_TICK, font: { size: 10, family: 'JetBrains Mono' } },
                border: { display: false },
              },
            },
          }}
        />
      </div>
    </div>
  );
}

function PageHeader({ title, subtitle }) {
  return (
    <header className="page-head">
      <h2>{title}</h2>
      {subtitle && <p>{subtitle}</p>}
    </header>
  );
}

export default function App() {
  const [{ panel, app: selectedApp, appTab }, setRoute] = useState(parseHash);
  const [me, setMe] = useState(null);
  const [sessionBooting, setSessionBooting] = useState(true);
  const [loginErr, setLoginErr] = useState('');
  const [board, setBoard] = useState(null);
  const [cpuHist, setCpuHist] = useState([]);
  const [memHist, setMemHist] = useState([]);
  const [timeLabels, setTimeLabels] = useState([]);
  const [users, setUsers] = useState([]);
  const [audit, setAudit] = useState([]);
  const [sqlText, setSqlText] = useState('SELECT name FROM sqlite_master WHERE type=\'table\'');
  const [sqlResult, setSqlResult] = useState(null);
  const [sqlError, setSqlError] = useState('');
  const [sqlLoading, setSqlLoading] = useState(false);
  const [tables, setTables] = useState([]);
  const [addAppOpen, setAddAppOpen] = useState(false);
  const [reconcileApps, setReconcileApps] = useState([]);
  const [actionErr, setActionErr] = useState('');
  const [authStatus, setAuthStatus] = useState(null);

  useEffect(() => {
    const onHash = () => setRoute(parseHash());
    window.addEventListener('hashchange', onHash);
    return () => window.removeEventListener('hashchange', onHash);
  }, []);

  const go = (hash) => {
    window.location.hash = hash;
    setRoute(parseHash());
  };

  const loadMe = useCallback(async () => {
    try {
      setMe(await api('/api/me'));
    } catch {
      setMe(null);
    } finally {
      setSessionBooting(false);
    }
  }, []);

  useEffect(() => {
    loadMe();
  }, [loadMe]);

  // Live sample from the metrics stream: append one chart point.
  const applySample = useCallback((sample) => {
    if (!sample?.host) return;
    const label = new Date(sample.at || Date.now()).toLocaleTimeString();
    setTimeLabels((l) => [...l, label].slice(-MAX_POINTS));
    setCpuHist((d) => [...d, sample.host.cpu_percent ?? 0].slice(-MAX_POINTS));
    setMemHist((d) => [...d, sample.host.mem_used_mb ?? 0].slice(-MAX_POINTS));
    setBoard((b) => ({
      ...(b || {}),
      latest: sample,
      telemetry: sample.telemetry ?? b?.telemetry ?? {},
    }));
  }, []);

  // Downsampled chart backfill from /api/metrics/history; replaces the series.
  const applyHistory = useCallback((h) => {
    const pts = h?.points || [];
    setTimeLabels(pts.map((p) => new Date(p.t).toLocaleTimeString()));
    setCpuHist(pts.map((p) => p.cpu));
    setMemHist(pts.map((p) => p.mem));
    if (h?.latest) {
      setBoard((b) => ({
        ...(b || {}),
        latest: h.latest,
        telemetry: h.latest.telemetry ?? b?.telemetry ?? {},
      }));
    }
  }, []);

  const applyDashboard = useCallback((d) => {
    setBoard((b) => ({ ...(b || {}), ...d }));
  }, []);

  // Load history once, then follow /api/metrics/stream. EventSource resumes
  // by itself after drops (Last-Event-ID); "reset" means the server can't
  // resume our cursor, so reload history and start over.
  useEffect(() => {
    if (!me) return undefined;
    let es = null;
    let retry = null;
    let stopped = false;
    const parse = (fn) => (ev) => {
      try {
        fn(JSON.parse(ev.data));
      } catch {
        /* ignore malformed event */
      }
    };
    const connect = async () => {
      es?.close();
      let since = '';
      try {
        const h = await api('/api/metrics/history');
        if (stopped) return;
        applyHistory(h);
        since = h.cursor || '';
      } catch {
        /* the stream still delivers live samples */
      }
      if (stopped) return;
      es = new EventSource(`/api/metrics/stream${since ? `?since=${encodeURIComponent(since)}` : ''}`);
      es.addEventListener('sample', parse(applySample));
      es.addEventListener('dashboard', parse(applyDashboard));
      es.addEventListener('reset', () => connect());
      es.onerror = () => {
        // A refused or failed request closes the source for good; try again later.
        if (es.readyState === EventSource.CLOSED && !stopped) {
          clearTimeout(retry);
          retry = setTimeout(connect, 10000);
        }
      };
    };
    connect();
    return () => {
      stopped = true;
      clearTimeout(retry);
      es?.close();
    };
  }, [me, applyHistory, applySample, applyDashboard]);

  useEffect(() => {
    if (!me?.is_root || panel !== 'apps') return;
    const es = new EventSource('/api/reconcile/stream');
    const onApps = (ev) => {
      try {
        setReconcileApps(JSON.parse(ev.data));
      } catch {
        /* ignore */
      }
    };
    es.addEventListener('apps', onApps);
    return () => es.close();
  }, [me, panel]);

  useEffect(() => {
    if (!me?.is_root) return;
    api('/api/auth/status')
      .then(setAuthStatus)
      .catch(() => setAuthStatus(null));
  }, [me, addAppOpen]);

  useEffect(() => {
    if (panel !== 'people' || !me) return;
    if (!me.is_root && !me.grants?.some((g) => g.permission === 'users.manage')) return;
    api('/api/users')
      .then((data) => setUsers(Array.isArray(data) ? data : []))
      .catch(() => setUsers([]));
    if (me.is_root) {
      api('/api/audit')
        .then((data) => setAudit(Array.isArray(data) ? data : []))
        .catch(() => setAudit([]));
    }
  }, [panel, me]);

  const reconcileByID = useMemo(() => {
    const m = {};
    (reconcileApps || []).forEach((a) => {
      if (a?.id) m[a.id] = a;
    });
    return m;
  }, [reconcileApps]);

  const RECONCILE_STAGES = [
    'source',
    'validate',
    'build_workspace',
    'secrets',
    'cf_resources',
    'tunnel',
    'worker',
    'dns',
    'build_release',
    'migrate',
    'activate',
    'gc',
  ];

  const reconcileStageLabel = (appRow) => {
    const labels = {
      source: 'Fetching source',
      validate: 'Validating config',
      build_workspace: 'Build workspace',
      secrets: 'Secrets',
      cf_resources: 'D1 / R2 / KV',
      tunnel: 'Cloudflare tunnel',
      worker: 'Worker & routes',
      dns: 'DNS & ingress',
      build_release: 'Building release',
      migrate: 'Database migrate',
      activate: 'Activating release',
      gc: 'Cleanup',
    };
    const cur = appRow.current_stage || 'source';
    const idx = RECONCILE_STAGES.indexOf(cur);
    const n = idx >= 0 ? idx + 1 : 1;
    return `${labels[cur] || cur} (${n}/${RECONCILE_STAGES.length})`;
  };

  const activeReconcile = useMemo(
    () =>
      (reconcileApps || []).filter(
        (a) =>
          a.present &&
          (!a.converged || a.reconcile_status === 'running'),
      ),
    [reconcileApps],
  );

  const appsList = useMemo(() => {
    const names = new Set();
    (board?.latest?.apps || []).forEach((a) => names.add(a.name));
    Object.keys(board?.deploy_meta || {}).forEach((n) => names.add(n));
    (board?.registry?.apps || []).forEach((a) => names.add(a.app_name));
    (reconcileApps || []).forEach((a) => {
      if (a.present && a.id) names.add(a.id);
    });
    return [...names].filter((n) => n !== 'admin').sort();
  }, [board, reconcileApps]);

  async function triggerReconcile(name) {
    setActionErr('');
    try {
      await api(`/api/apps/${encodeURIComponent(name)}/reconcile`, { method: 'POST' });
    } catch (err) {
      setActionErr(String(err.message || err));
    }
  }

  async function removeApp(name) {
    if (!window.confirm(DELETE_CONFIRM(name))) return;
    setActionErr('');
    try {
      await api(`/api/apps/${encodeURIComponent(name)}/remove`, { method: 'POST' });
    } catch (err) {
      setActionErr(String(err.message || err));
    }
  }

  const appMeta = (name) => board?.deploy_meta?.[name] || {};
  const appMetrics = (name) => (board?.latest?.apps || []).find((a) => a.name === name) || {};
  const appTel = (name) => board?.telemetry?.[name] || {};

  const dbForApp = (name) => (board?.registry?.apps || []).find((a) => a.app_name === name);

  async function onLogin(e) {
    e.preventDefault();
    setLoginErr('');
    const fd = new FormData(e.target);
    try {
      await api('/api/login', {
        method: 'POST',
        body: JSON.stringify({ username: fd.get('username'), password: fd.get('password') }),
      });
      await loadMe();
    } catch (err) {
      setLoginErr(String(err.message || err));
    }
  }

  async function redeploy(name) {
    if (!confirm(`Redeploy ${name}?`)) return;
    await api('/api/redeploy', { method: 'POST', body: JSON.stringify({ app: name }) });
    alert('Redeploy triggered — check deploy history');
  }

  async function rollback(name) {
    if (!confirm(`Roll back ${name} to the previous backend release?`)) return;
    await api('/api/rollback', { method: 'POST', body: JSON.stringify({ app: name }) });
    alert('Rollback complete');
  }

  const deployEvents = board?.deploy_events || [];

  async function runSQL(name, write) {
    const db = dbForApp(name);
    if (!db) {
      setSqlError('No database registered for this app.');
      setSqlResult(null);
      return;
    }
    setSqlLoading(true);
    setSqlError('');
    try {
      setSqlResult(
        await api('/api/sql', {
          method: 'POST',
          body: JSON.stringify({ db_id: db.id, app: name, sql: sqlText, write }),
        }),
      );
    } catch (err) {
      setSqlResult(null);
      setSqlError(String(err.message || err));
    } finally {
      setSqlLoading(false);
    }
  }

  async function loadTables(name) {
    const db = dbForApp(name);
    if (!db) return;
    setTables(
      await api(`/api/sql/tables?db_id=${encodeURIComponent(db.id)}&app=${encodeURIComponent(name)}`),
    );
  }

  if (sessionBooting) {
    return (
      <div className="login-wrap session-loading">
        <CogsMark size={56} spin label="Loading session…" />
      </div>
    );
  }

  if (!me) {
    return (
      <div className="login-wrap">
        <form className="login-box" onSubmit={onLogin}>
          <div className="login-brand">
            <CogsLogo className="login-logo" />
          </div>
          {loginErr && <div className="err">{loginErr}</div>}
          <label>Username</label>
          <input name="username" autoComplete="username" required />
          <label>Password</label>
          <input name="password" type="password" autoComplete="current-password" required />
          <button type="submit" className="btn btn-primary">
            Sign in
          </button>
        </form>
      </div>
    );
  }

  const signOut = () => api('/api/logout', { method: 'POST' }).then(() => setMe(null));

  return (
    <div className="shell">
      <div className="brand-cell hide-mobile">
        <CogsLogo className="brand-logo" />
      </div>
      <header className="topbar">
        <CogsLogo className="brand-logo brand-logo--mobile hide-desktop" />
        <div className="topbar-spacer hide-mobile" aria-hidden="true" />
        <div className="topbar-user hide-mobile">
          <span>{me.username}</span>
          {me.is_root && <span className="role">Root</span>}
          <button type="button" className="btn btn-ghost" onClick={signOut}>
            Sign out
          </button>
        </div>
        <div className="topbar-user hide-desktop">
          {me.is_root && <span className="role">Root</span>}
          <button type="button" className="btn btn-ghost" onClick={signOut}>
            Out
          </button>
        </div>
      </header>
      <nav className="nav" aria-label="Main">
        <span className="nav-label hide-mobile">Navigate</span>
        <button type="button" className={panel === 'overview' ? 'active' : ''} onClick={() => go('overview')}>
          Overview
        </button>
        <button type="button" className={panel === 'apps' || panel === 'app' ? 'active' : ''} onClick={() => go('apps')}>
          Apps
        </button>
        {(me.is_root || me.grants?.some((g) => g.permission === 'users.manage')) && (
          <button type="button" className={panel === 'people' ? 'active' : ''} onClick={() => go('people')}>
            People
          </button>
        )}
        <div className="nav-footer hide-mobile">
          <div className="username">{me.username}</div>
          <button type="button" className="btn btn-ghost" onClick={signOut}>
            Sign out
          </button>
        </div>
      </nav>
      <main className="main">
        {panel === 'overview' && (
          <>
            <PageHeader title="Overview" subtitle="Live host telemetry and request activity" />
            <div className="grid2">
              <StreamingChart title="Host CPU %" labels={timeLabels} data={cpuHist} color="#f4f4f5" />
              <StreamingChart title="Memory used (MiB)" labels={timeLabels} data={memHist} color="#5eead4" />
            </div>
            <div className="card">
              <h3>Network (all apps)</h3>
              <div className="grid3">
                {appsList.map((name) => {
                  const t = appTel(name);
                  return (
                    <div key={name} className="mini-stat">
                      <strong>{name}</strong>
                      <span>{t.requests_total ?? 0} req</span>
                      <span>{t.in_flight ?? 0} in flight (peak {t.peak_in_flight ?? 0})</span>
                      <span>{t.unique_ips ?? 0} IPs this session</span>
                    </div>
                  );
                })}
              </div>
            </div>
          </>
        )}

        {panel === 'apps' && (
          <>
            <PageHeader title="Apps" subtitle="Workspace services and runtime health" />
            {me.is_root && (
              <>
                <AddAppTrigger onClick={() => setAddAppOpen(true)} />
                <AddAppModal
                  open={addAppOpen}
                  onClose={() => setAddAppOpen(false)}
                  api={api}
                  authStatus={authStatus}
                  onAdded={() => {
                    api('/api/auth/status').then(setAuthStatus);
                  }}
                />
              </>
            )}
            {actionErr && <p className="err">{actionErr}</p>}
            <div className="app-grid">
              {activeReconcile
                .filter((a) => a.reconcile_status === 'running' || !a.converged)
                .map((row) => {
                const failed = row.reconcile_status === 'failed' || (!row.converged && row.last_error);
                const running = row.reconcile_status === 'running';
                return (
                  <div
                    key={row.id}
                    className={`app-card app-card--install${failed && !running ? ' app-card--install-failed' : ''}`}
                  >
                    <div className="app-card-head">
                      <h4>{row.id}</h4>
                      <span className={`status-pill ${failed && !running ? 'down' : 'installing'}`}>
                        {running ? 'Reconciling' : failed ? 'Failed' : 'Pending'}
                      </span>
                    </div>
                    {running && (
                      <div className="install-progress">
                        <CogsMark size={22} spin />
                        <span>{reconcileStageLabel(row)}</span>
                      </div>
                    )}
                    {failed && !running && (
                      <>
                        <p className="err">{row.last_error || 'Reconcile failed'}</p>
                        {row.current_commit &&
                          row.last_good_commit &&
                          row.current_commit === row.last_good_commit && (
                            <p className="muted">
                              Build failed (still serving {row.last_good_commit.slice(0, 7)})
                            </p>
                          )}
                        <div className="install-actions">
                          <button
                            type="button"
                            className="btn btn-ghost btn-sm"
                            onClick={() =>
                              api(`/api/apps/${encodeURIComponent(row.id)}/reconcile/log`).then((d) => {
                                const w = window.open('', '_blank');
                                if (w) {
                                  w.document.title = `Reconcile ${row.id}`;
                                  w.document.body.innerHTML = `<pre>${(d.log || '').replace(/</g, '&lt;')}</pre>`;
                                }
                              }).catch((ex) => setActionErr(ex.message))
                            }
                          >
                            View log
                          </button>
                          <button
                            type="button"
                            className="btn btn-primary btn-sm"
                            title={RETRY_TIP}
                            onClick={() => triggerReconcile(row.id)}
                          >
                            Retry now
                          </button>
                          {me.is_root && row.id !== 'admin' && (
                            <button type="button" className="btn btn-ghost btn-sm" onClick={() => removeApp(row.id)}>
                              Delete
                            </button>
                          )}
                        </div>
                        <p className="muted">Retries automatically every few minutes.</p>
                      </>
                    )}
                  </div>
                );
              })}
              {appsList
                .filter(
                  (name) =>
                    !activeReconcile.some(
                      (a) => a.id === name && a.reconcile_status === 'running',
                    ),
                )
                .map((name) => {
                const m = appMetrics(name);
                const meta = appMeta(name);
                const t = appTel(name);
                const live = !!m.running;
                const prov = board?.provision?.[name];
                const rec = reconcileByID[name];
                const notReady = prov && !prov.ready;
                const unhealthy = live && prov?.status === 'unhealthy';
                return (
                  <div
                    key={name}
                    role="button"
                    tabIndex={0}
                    className="app-card"
                    onClick={() => go(`app/${name}/hosting`)}
                    onKeyDown={(e) => {
                      if (e.target === e.currentTarget && (e.key === 'Enter' || e.key === ' ')) go(`app/${name}/hosting`);
                    }}
                  >
                    <div className="app-card-head">
                      <h4>{name}</h4>
                      <span className={`status-pill ${notReady || unhealthy ? 'down' : live ? 'live' : 'down'}`}>
                        {notReady ? 'Reconciling' : unhealthy ? 'Unhealthy' : live ? 'Live' : 'Offline'}
                      </span>
                    </div>
                    {(notReady || unhealthy) && prov.reasons?.[0] && (
                      <p className="err">{prov.reasons[0]}</p>
                    )}
                    {rec?.public_url && <p className="url">{rec.public_url}</p>}
                    <div className="app-card-stat">
                      <span>
                        {live ? (m.pid ? `PID ${m.pid}` : 'Health check OK') : 'Not responding'}
                      </span>
                      <span>
                        CPU {m.cpu_percent?.toFixed?.(1) ?? '—'}% · RSS {m.rss_mb?.toFixed?.(1) ?? '—'} MiB
                      </span>
                      <span>
                        DB {fmtBytes(m.db_bytes)} · blobs {fmtBytes(m.blob_bytes)}
                      </span>
                      <span>
                        {t.requests_total ?? 0} requests · {t.in_flight ?? 0} active
                      </span>
                    </div>
                    {meta.public_url && <p className="url">{meta.public_url}</p>}
                    {meta.deploy_mode && <p className="muted">{deployModeLabel(meta.deploy_mode)}</p>}
                    {meta.last_status && <p className="muted">Deploy {meta.last_status}</p>}
                    {meta.last_error && <p className="err">{meta.last_error.slice(0, 80)}</p>}
                    {meta.deploy_count > 0 && meta.last_deploy_at && (
                      <p className="muted">Last deploy {new Date(meta.last_deploy_at).toLocaleString()}</p>
                    )}
                    {me.is_root && name !== 'admin' && (
                      <div className="install-actions">
                        <button
                          type="button"
                          className="btn btn-ghost btn-sm"
                          onClick={(e) => {
                            e.stopPropagation();
                            removeApp(name);
                          }}
                        >
                          Delete
                        </button>
                      </div>
                    )}
                  </div>
                );
              })}
            </div>
          </>
        )}

        {panel === 'app' && selectedApp && (
          <AppDetailView
            app={selectedApp}
            tab={appTab || 'hosting'}
            go={go}
            appMeta={appMeta}
            appMetrics={appMetrics}
            api={api}
            me={me}
            redeploy={redeploy}
            rollback={rollback}
            deployEvents={deployEvents}
            provision={board?.provision?.[selectedApp]}
            sqlText={sqlText}
            setSqlText={setSqlText}
            tables={tables}
            loadTables={loadTables}
            runSQL={runSQL}
            sqlResult={sqlResult}
            sqlError={sqlError}
            sqlLoading={sqlLoading}
          />
        )}

        {panel === 'people' && (
          <>
            <PageHeader title="People" subtitle="Administrators, grants, and audit trail" />
            <div className="card">
              <h3>Users</h3>
              <div className="table-wrap">
                <table>
                  <thead>
                    <tr>
                      <th>User</th>
                      <th>Root</th>
                      <th>Grants</th>
                    </tr>
                  </thead>
                  <tbody>
                    {(Array.isArray(users) ? users : []).map((u) => (
                      <tr key={u.id}>
                        <td>{u.username}</td>
                        <td>{u.is_root ? 'yes' : 'no'}</td>
                        <td>
                          {(Array.isArray(u.grants) ? u.grants : [])
                            .map((g) => `${g.app_name}:${g.permission}`)
                            .join(', ') || '—'}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
            {me.is_root && (
              <div className="card">
                <h3>Audit</h3>
                <div className="table-wrap">
                  <table>
                    <tbody>
                      {(Array.isArray(audit) ? audit : []).map((a) => (
                        <tr key={a.id}>
                          <td>{a.created_at}</td>
                          <td>{a.username}</td>
                          <td>{a.action}</td>
                          <td>{a.detail}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              </div>
            )}
            <CreateUserForm
              apps={appsList}
              onCreated={() =>
                api('/api/users').then((data) => setUsers(Array.isArray(data) ? data : []))
              }
            />
          </>
        )}
      </main>
    </div>
  );
}

function CreateUserForm({ onCreated, apps }) {
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [grants, setGrants] = useState([]);
  const safeApps = apps || [];

  async function submit(e) {
    e.preventDefault();
    const { id } = await api('/api/users', {
      method: 'POST',
      body: JSON.stringify({ username, password }),
    });
    if (grants.length) {
      await api(`/api/users/${id}/grants`, { method: 'PUT', body: JSON.stringify({ grants }) });
    }
    setUsername('');
    setPassword('');
    setGrants([]);
    onCreated();
  }

  function toggleGrant(app, perm) {
    setGrants((g) => {
      const has = g.some((x) => x.app_name === app && x.permission === perm);
      if (has) return g.filter((x) => !(x.app_name === app && x.permission === perm));
      return [...g, { app_name: app, permission: perm }];
    });
  }

  return (
    <form className="card" onSubmit={submit}>
      <h3>Create admin</h3>
      <input placeholder="Username" value={username} onChange={(e) => setUsername(e.target.value)} required />
      <input placeholder="Password" type="password" value={password} onChange={(e) => setPassword(e.target.value)} required />
      <div className="grant-grid">
        {safeApps.map((a) => (
          <div key={a}>
            <strong>{a}</strong>
            {PERMS.map((p) => {
              const on = grants.some((x) => x.app_name === a && x.permission === p);
              return (
                <button
                  key={p}
                  type="button"
                  className={`chip${on ? ' selected' : ''}`}
                  onClick={() => toggleGrant(a, p)}
                >
                  {p}
                </button>
              );
            })}
          </div>
        ))}
      </div>
      <button type="submit" className="btn btn-primary">
        Create
      </button>
    </form>
  );
}


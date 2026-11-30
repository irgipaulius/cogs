// One card per app: an in-flight or unconverged reconcile replaces the runtime card.
export function isInstallCard(row) {
  return !!row && row.present && (row.reconcile_status === 'running' || !row.converged);
}

export function installRows(reconcileApps) {
  return (reconcileApps || []).filter(isInstallCard);
}

export function runtimeAppNames(appsList, installing) {
  const hide = new Set((installing || []).map((a) => a.id));
  return (appsList || []).filter((name) => !hide.has(name));
}

const state = {
  data: null,
  selectedBrowserId: "",
  busy: false,
  refreshing: false,
  fetchingState: false,
  renderedBrowsersKey: "",
};

const apiToken = document.querySelector('meta[name="app-token"]')?.content || "";
const locationWrap = document.getElementById("locationWrap");
const locationText = document.getElementById("locationText");
const refreshBtn = document.getElementById("refreshBtn");
const vpnTimeEl = document.getElementById("vpnTime");
const vpnTzEl = document.getElementById("vpnTz");
const localTimeEl = document.getElementById("localTime");
const browserList = document.getElementById("browserList");
const ctaBtn = document.getElementById("ctaBtn");
const stopIcon = document.getElementById("stopIcon");
const ctaLabel = document.getElementById("ctaLabel");
const errorText = document.getElementById("errorText");

const localTZ = Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";

function apiHeaders(extra = {}) {
  return {
    "X-App-Token": apiToken,
    ...extra,
  };
}

async function readJSONSafe(res) {
  const ct = res.headers.get("content-type") || "";
  if (ct.includes("application/json")) {
    return await res.json();
  }
  const text = (await res.text()).trim();
  throw new Error(text || `HTTP ${res.status}`);
}

function formatClock(date, tz, withSeconds) {
  try {
    const opts = {
      timeZone: tz,
      hour: "2-digit",
      minute: "2-digit",
      hour12: false,
    };
    if (withSeconds) opts.second = "2-digit";
    return new Intl.DateTimeFormat("ru-RU", opts).format(date);
  } catch {
    return withSeconds ? "--:--:--" : "--:--";
  }
}

function updateClocks() {
  const now = new Date();
  localTimeEl.textContent = `ПК ${formatClock(now, localTZ, false)}`;
  const vpnTZ = state.data?.geo?.timezone;
  if (vpnTZ) {
    vpnTimeEl.textContent = formatClock(now, vpnTZ, true);
    vpnTzEl.textContent = vpnTZ;
  } else {
    vpnTimeEl.textContent = "--:--:--";
    vpnTzEl.textContent = "";
  }
}

function renderBrowsers(browsers, runningId) {
  if (!browsers || browsers.length === 0) {
    if (state.renderedBrowsersKey !== "__empty__") {
      state.renderedBrowsersKey = "__empty__";
      browserList.innerHTML = "";
      const empty = document.createElement("div");
      empty.className = "segments-empty";
      empty.textContent = "Браузеры не найдены";
      browserList.appendChild(empty);
    }
    return;
  }

  if (runningId) {
    state.selectedBrowserId = runningId;
  } else if (!state.selectedBrowserId || !browsers.some((b) => b.id === state.selectedBrowserId)) {
    state.selectedBrowserId = browsers[0].id;
  }

  const key = browsers.map((b) => `${b.id}:${b.name}`).join("|");
  if (state.renderedBrowsersKey !== key) {
    state.renderedBrowsersKey = key;
    browserList.innerHTML = "";
    for (const b of browsers) {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "segment-btn";
      btn.dataset.browserId = b.id;
      btn.textContent = b.name;
      btn.addEventListener("click", () => {
        if (state.data?.runningBrowserId) return;
        state.selectedBrowserId = b.id;
        syncBrowserButtons(state.data?.runningBrowserId || "");
      });
      browserList.appendChild(btn);
    }
  }

  syncBrowserButtons(runningId);
}

function syncBrowserButtons(runningId) {
  const disabled = Boolean(runningId) || state.busy;
  for (const btn of browserList.querySelectorAll(".segment-btn")) {
    const id = btn.dataset.browserId || "";
    btn.classList.toggle("selected", id === state.selectedBrowserId);
    btn.disabled = disabled;
  }
}

function render() {
  const d = state.data;
  if (!d) return;

  const geo = d.geo;
  const hasGeo = Boolean(geo && geo.ip && geo.timezone);
  const running = Boolean(d.runningBrowserId);

  locationText.classList.remove("error");
  if (hasGeo) {
    const place = geo.city
      ? [geo.city, geo.countryCode || geo.country].filter(Boolean).join(", ")
      : (geo.country || geo.countryCode || geo.ip);
    locationText.textContent = place;
    locationWrap.title = geo.ip;
  } else if (d.lastError) {
    locationText.classList.add("error");
    locationText.textContent = "Offline";
    locationWrap.title = "";
  } else {
    locationText.textContent = "...";
    locationWrap.title = "";
  }

  renderBrowsers(d.browsers || [], d.runningBrowserId || "");

  if (running) {
    stopIcon.classList.remove("hidden");
    ctaLabel.textContent = "Остановить";
    ctaBtn.classList.add("running");
    ctaBtn.disabled = state.busy;
  } else {
    stopIcon.classList.add("hidden");
    ctaLabel.textContent = state.busy ? "..." : "Запустить";
    ctaBtn.classList.remove("running");
    ctaBtn.disabled = state.busy || !(d.browsers && d.browsers.length > 0);
  }

  if (d.lastError) {
    errorText.textContent = d.lastError;
    errorText.classList.remove("hidden");
  } else {
    errorText.textContent = "";
    errorText.classList.add("hidden");
  }

  updateClocks();
}

async function fetchState() {
  if (state.busy || state.fetchingState) return;
  state.fetchingState = true;
  try {
    const res = await fetch("/api/state", {
      cache: "no-store",
      headers: apiHeaders(),
    });
    if (!res.ok || state.busy) return;
    state.data = await readJSONSafe(res);
    render();
  } catch {
  } finally {
    state.fetchingState = false;
  }
}

refreshBtn.addEventListener("click", async () => {
  if (state.refreshing) return;
  state.refreshing = true;
  refreshBtn.disabled = true;
  refreshBtn.classList.add("spinning");
  const startedAt = Date.now();
  try {
    const res = await fetch("/api/refresh", {
      method: "POST",
      headers: apiHeaders(),
    });
    const payload = await readJSONSafe(res);
    if (!state.busy) {
      state.data = payload;
      render();
    }
  } catch (err) {
    if (state.data && !state.busy) {
      state.data.lastError = err instanceof Error ? err.message : String(err);
      render();
    }
  } finally {
    const elapsed = Date.now() - startedAt;
    const delay = Math.max(0, 300 - elapsed);
    setTimeout(() => {
      refreshBtn.classList.remove("spinning");
      refreshBtn.disabled = false;
      state.refreshing = false;
    }, delay);
  }
});

ctaBtn.addEventListener("click", async () => {
  if (state.busy || !state.data) return;
  state.busy = true;
  render();
  try {
    const running = Boolean(state.data.runningBrowserId);
    const url = running ? "/api/stop" : "/api/launch";
    const opts = {
      method: "POST",
      headers: apiHeaders({ "Content-Type": "application/json" }),
    };
    if (!running) {
      opts.body = JSON.stringify({ browserId: state.selectedBrowserId });
    }
    const res = await fetch(url, opts);
    state.data = await readJSONSafe(res);
  } catch (err) {
    if (state.data) {
      state.data.lastError = err instanceof Error ? err.message : String(err);
    }
  } finally {
    state.busy = false;
    render();
  }
});

const eventSource = new EventSource(`/api/events?token=${encodeURIComponent(apiToken)}`);
const closeEvents = () => eventSource.close();
window.addEventListener("pagehide", closeEvents);
window.addEventListener("beforeunload", closeEvents);

updateClocks();
setInterval(updateClocks, 1000);
fetchState();
setInterval(fetchState, 2000);

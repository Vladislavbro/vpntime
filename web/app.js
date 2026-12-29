const state = {
  data: null,
  selectedBrowserId: "",
  busy: false,
  refreshing: false,
  fetchingState: false,
  renderedBrowsersKey: "",
  requestId: 0,
};

const apiToken = document.querySelector('meta[name="app-token"]')?.content || "";
const updateBtn = document.getElementById("updateBtn");
const updateArrowIcon = document.getElementById("updateArrowIcon");
const updateSpinIcon = document.getElementById("updateSpinIcon");
const updateLabel = document.getElementById("updateLabel");
const vpnTimeEl = document.getElementById("vpnTime");
const vpnTzEl = document.getElementById("vpnTz");
const browserList = document.getElementById("browserList");
const ctaBtn = document.getElementById("ctaBtn");
const stopIcon = document.getElementById("stopIcon");
const ctaLabel = document.getElementById("ctaLabel");
const errorText = document.getElementById("errorText");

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

function formatClock(date, tz) {
  try {
    return new Intl.DateTimeFormat("ru-RU", {
      timeZone: tz,
      hour: "2-digit",
      minute: "2-digit",
      second: "2-digit",
      hour12: false,
    }).format(date);
  } catch {
    return "--:--:--";
  }
}

function updateClocks() {
  const now = new Date();
  const vpnTZ = state.busy && !state.data?.runningBrowserId ? "" : state.data?.geo?.timezone;
  if (vpnTZ) {
    vpnTimeEl.textContent = formatClock(now, vpnTZ);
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
      empty.textContent = "No browsers found";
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

function locationWarning(d) {
  if (state.busy && !d.runningBrowserId) return "";
  if (d.geoUnavailable) {
    const checked = d.lastGeoSuccess && new Date(d.lastGeoSuccess).toLocaleTimeString();
    if (d.runningBrowserId) {
      return "Location unavailable. The browser may still use the previous time zone.";
    }
    return checked
      ? "Location unavailable. Last checked at " + checked + ". Try Start again."
      : "Could not check the location. Check your connection and try Start again.";
  }
  if (d.geo && d.geo.hasCoordinates === false) {
    return "Time zone only. Coordinates are unavailable.";
  }
  return "";
}

function render() {
  const d = state.data;
  if (!d) return;

  const running = Boolean(d.runningBrowserId);

  renderBrowsers(d.browsers || [], d.runningBrowserId || "");

  if (running) {
    stopIcon.classList.remove("hidden");
    ctaLabel.textContent = "Stop";
    ctaBtn.classList.add("running");
    ctaBtn.disabled = state.busy;
  } else {
    stopIcon.classList.add("hidden");
    ctaLabel.textContent = state.busy ? "Checking location…" : "Start";
    ctaBtn.classList.remove("running");
    ctaBtn.disabled = state.busy || !(d.browsers && d.browsers.length > 0);
  }

  const errMsg = state.busy ? "" : locationWarning(d) || d.lastError || d.updateError || "";
  if (errMsg) {
    errorText.textContent = errMsg;
    errorText.classList.remove("hidden");
  } else {
    errorText.textContent = "";
    errorText.classList.add("hidden");
  }

  renderUpdateButton(d);
  updateClocks();
}

function renderUpdateButton(d) {
  const avail = d.updateAvailable || "";
  const status = d.updateStatus || "";
  if (!avail && !status) {
    updateBtn.classList.add("hidden");
    return;
  }

  updateBtn.classList.remove("hidden");
  const isUpdating = status === "updating" || status === "restarting";
  updateBtn.disabled = isUpdating;
  updateArrowIcon.classList.toggle("hidden", isUpdating);
  updateSpinIcon.classList.toggle("hidden", !isUpdating);

  if (status === "restarting") {
    updateLabel.textContent = "Restarting...";
    updateBtn.title = "Restarting with the new version";
  } else if (status === "updating") {
    updateLabel.textContent = "Updating...";
    updateBtn.title = "Downloading and verifying update";
  } else {
    updateLabel.textContent = avail;
    updateBtn.title = "Update to " + avail;
  }
}

async function fetchState() {
  if (state.busy || state.fetchingState) return;
  state.fetchingState = true;
  const requestId = state.requestId;
  try {
    const res = await fetch("/api/state", {
      cache: "no-store",
      headers: apiHeaders(),
    });
    if (!res.ok) return;
    const data = await readJSONSafe(res);
    if (state.busy || state.refreshing || requestId !== state.requestId) return;
    state.data = data;
    render();
  } catch {
  } finally {
    state.fetchingState = false;
  }
}

async function refreshGeoOnFocus() {
  if (state.refreshing || state.busy) return;
  state.refreshing = true;
  const requestId = ++state.requestId;
  try {
    const res = await fetch("/api/refresh", {
      method: "POST",
      headers: apiHeaders(),
    });
    if (!res.ok) return;
    const data = await readJSONSafe(res);
    if (state.busy || requestId !== state.requestId) return;
    state.data = data;
    render();
  } catch {
  } finally {
    state.refreshing = false;
  }
}

window.addEventListener("focus", refreshGeoOnFocus);
document.addEventListener("visibilitychange", () => {
  if (document.visibilityState === "visible") {
    refreshGeoOnFocus();
  }
});

updateBtn.addEventListener("click", async () => {
  if (!state.data) return;
  const st = state.data.updateStatus || "";
  if (st === "updating" || st === "restarting") return;
  try {
    const res = await fetch("/api/update", {
      method: "POST",
      headers: apiHeaders(),
    });
    state.data = await readJSONSafe(res);
    render();
  } catch (err) {
    if (state.data) {
      state.data.updateError = err instanceof Error ? err.message : String(err);
      render();
    }
  }
});

ctaBtn.addEventListener("click", async () => {
  if (state.busy || !state.data) return;
  state.busy = true;
  // Late polling and focus responses must not undo the result of Start or Stop.
  ++state.requestId;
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

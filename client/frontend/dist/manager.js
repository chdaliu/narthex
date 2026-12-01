"use strict";

(() => {
  const $ = (sel, root = document) => root.querySelector(sel);
  const tokenMeta = $('meta[name="narthex-client-token"]');
  const clientToken = tokenMeta ? tokenMeta.content : "";

  let state = null;
  let toastTimer = null;
  let loginProfileID = "";

  const el = {
    lang: $("#lang"),
    profiles: $("#profiles"),
    hint: $("#hint"),
    back: $("#back"),
    localPanel: $("#local-panel"),
    localBody: $("#local-body"),
    localStatus: $("#local-status"),
    form: $("#add-form"),
    name: $("#name"),
    url: $("#url"),
    insecure: $("#insecure"),
    version: $("#version"),
    toast: $("#toast"),
    setupModal: $("#setup-modal"),
    setupForm: $("#setup-form"),
    setupResult: $("#setup-result"),
    setupPort: $("#setup-port"),
    setupLAN: $("#setup-lan"),
    setupUsername: $("#setup-username"),
    setupPassword: $("#setup-password"),
    setupAutostartRow: $("#setup-autostart-row"),
    setupAutostart: $("#setup-autostart"),
    setupPwHint: $("#setup-pw-hint"),
    setupSubmit: $("#setup-submit"),
    loginModal: $("#login-modal"),
    loginForm: $("#login-form"),
    loginTitle: $("#login-title"),
    loginHint: $("#login-hint"),
    loginUsername: $("#login-username"),
    loginPassword: $("#login-password"),
    loginError: $("#login-error"),
    loginSubmit: $("#login-submit"),
  };

  function t(key) {
    return (state && state.strings && state.strings[key]) || key;
  }

  function esc(v) {
    return String(v == null ? "" : v)
      .replaceAll("&", "&amp;")
      .replaceAll("<", "&lt;")
      .replaceAll(">", "&gt;")
      .replaceAll('"', "&quot;")
      .replaceAll("'", "&#39;");
  }

  function toast(message, bad = false) {
    el.toast.textContent = message;
    el.toast.className = "toast" + (bad ? " bad" : "");
    el.toast.hidden = false;
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => { el.toast.hidden = true; }, 4500);
  }

  async function api(path, body) {
    const res = await fetch("/__client/api/" + path, {
      method: body === undefined ? "GET" : "POST",
      headers: {
        "Content-Type": "application/json",
        "X-Narthex-Client": clientToken,
      },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(data.error || t("error"));
    return data;
  }

  function applyI18n() {
    document.documentElement.lang = state.lang;
    document.querySelectorAll("[data-i18n]").forEach((node) => {
      node.textContent = t(node.dataset.i18n);
    });
    document.querySelectorAll("[data-i18n-placeholder]").forEach((node) => {
      node.placeholder = t(node.dataset.i18nPlaceholder);
    });
    el.lang.value = state.lang;
    el.version.textContent = state.version || "—";
  }

  function pillClass(local) {
    if (!local) return "pill";
    if (local.external) return "pill warn";
    return local.running ? "pill on" : "pill";
  }

  function localStatusText(local) {
    if (!local) return "";
    if (local.external) return t("serviceExternal");
    return local.running ? t("serviceRunning") : t("serviceStopped");
  }

  function renderLocal() {
    const local = state.local || {};
    if (!local.supported) {
      el.localPanel.hidden = true;
      return;
    }
    el.localPanel.hidden = false;
    el.localStatus.textContent = local.configured ? localStatusText(local) : "";
    el.localStatus.className = pillClass(local);
    el.localStatus.hidden = !local.configured;

    if (!local.configured) {
      el.localBody.innerHTML = `
        <p class="muted">${esc(t("localServiceHint"))}</p>
        <div class="service-actions">
          <button class="btn primary" data-action="setup-local">${esc(t("setupLocal"))}</button>
        </div>`;
      return;
    }

    let html = `
      <div class="service-grid">
        <div><div class="service-label">${esc(t("serviceURL"))}</div><div class="service-value"><code id="local-url">${esc(local.url || "")}</code></div></div>
        <div><div class="service-label">${esc(t("port"))}</div><div class="service-value"><code>${esc(local.port)}</code></div></div>
        <div><div class="service-label">${esc(t("username"))}</div><div class="service-value"><code>${esc(local.username || "narthex")}</code></div></div>
      </div>`;
    if (local.lan && local.lanUrls && local.lanUrls.length) {
      html += `<div class="lan-list">${esc(t("lanHint"))}${local.lanUrls.map((u) => `<code>${esc(u)}</code>`).join("")}</div>`;
    }
    if (local.error) {
      html += `<div class="local-error">${esc(local.error)}</div>`;
    }

    const actions = [];
    if (local.running) {
      if (!local.external) {
        actions.push(`<button class="btn ghost" data-action="stop-local">${esc(t("stopLocal"))}</button>`);
        actions.push(`<button class="btn ghost" data-action="restart-local">${esc(t("restart"))}</button>`);
      } else if (local.autostartInstalled) {
        actions.push(`<button class="btn ghost" data-action="restart-local">${esc(t("restart"))}</button>`);
      }
      actions.push(`<button class="btn primary" data-action="open-local">${esc(t("openDashboard"))}</button>`);
    } else if (!local.brewManaged) {
      actions.push(`<button class="btn primary" data-action="start-local">${esc(t("start"))}</button>`);
    }
    if (!local.external) {
      actions.push(`<button class="btn ghost" data-action="setup-local">${esc(t("reconfigure"))}</button>`);
    }
    const canToggleAutostart = local.autostartSupported && !local.brewManaged && (!local.external || local.autostartInstalled);
    if (canToggleAutostart) {
      actions.push(`<label class="switch"><input id="local-autostart" type="checkbox"${local.autostartInstalled ? " checked" : ""}> ${esc(t("startAtLogin"))}</label>`);
    } else if (local.brewManaged) {
      actions.push(`<span class="small muted">${esc(t("autostartBrewManaged"))}</span>`);
    }
    html += `<div class="service-actions">${actions.join("")}</div>`;

    if (local.password) {
      html += `<div class="local-credentials">
        <div class="service-label">${esc(t("password"))}</div>
        <code id="local-password">${esc(local.password)}</code>
        <button class="btn ghost small" data-copy="local-password">${esc(t("copy"))}</button>
        <p class="small muted" style="margin-top:8px">${esc(t("credentialsHint"))}</p>
      </div>`;
    }
    el.localBody.innerHTML = html;
  }

  function serverActions(p) {
    const actions = [];
    if (p.active) {
      actions.push(`<button class="btn primary small" data-action="open-remote">${esc(t("openDashboard"))}</button>`);
    }
    actions.push(`<button class="btn ghost small" data-action="connect" data-id="${esc(p.id)}">${esc(p.active ? t("logIn") : t("connect"))}</button>`);
    actions.push(`<button class="btn ghost small" data-action="forget" data-id="${esc(p.id)}">${esc(t("forget"))}</button>`);
    actions.push(`<button class="btn danger small" data-action="delete" data-id="${esc(p.id)}">${esc(t("delete"))}</button>`);
    return actions.join("");
  }

  function serverCard(p) {
    const online = p.online;
    return `
      <article class="server${p.active ? " active" : ""}">
        <span class="dot${online ? " online" : ""}"></span>
        <div class="server-body">
          <div class="server-name">${esc(p.name)}${p.active ? ` <span class="tag">${esc(t("active"))}</span>` : ""}</div>
          <div class="server-url">${esc(p.url)}</div>
          <div class="server-meta">${esc(online ? t("online") : t("offline"))}</div>
        </div>
        <div class="server-actions">${serverActions(p)}</div>
      </article>`;
  }

  function renderProfiles() {
    const profiles = state.profiles || [];
    if (profiles.length === 0) {
      el.profiles.innerHTML = `<p class="empty">${esc(t("noServers"))}</p>`;
      return;
    }
    el.profiles.innerHTML = profiles.map(serverCard).join("");
  }

  function render() {
    applyI18n();
    const subtitle = $(".sub");
    if (subtitle) {
      subtitle.textContent = state.local && state.local.supported ? t("subtitle") : t("mobileSubtitle");
    }
    el.back.hidden = !state.active;
    el.hint.hidden = !(state.local && state.local.supported && state.local.running && state.local.external);
    if (!el.hint.hidden) el.hint.textContent = t("serviceExternal");
    renderLocal();
    renderProfiles();
  }

  async function reload() {
    try {
      const res = await fetch("/__client/api/state");
      state = await res.json();
      render();
    } catch (e) {
      toast(e.message || t("error"), true);
    }
  }

  function closeModal(id) {
    const node = document.getElementById(id);
    if (node) node.hidden = true;
  }

  async function openLocal() {
    await api("select", { id: "local" });
    location.href = "/";
  }

  async function startLocal() {
    if (state.local && state.local.autostartInstalled) {
      await api("local/restart", {});
    } else {
      await api("local/start", {});
    }
    await openLocal();
  }

  async function stopLocal() {
    await api("local/stop", {});
    await reload();
  }

  async function restartLocal() {
    await api("local/restart", {});
    await reload();
    toast(t("serviceRunning"));
  }

  async function connectRemote(id) {
    await api("select", { id });
    const session = await api("session");
    if (session.authed) {
      location.href = "/";
      return;
    }
    openLogin(id);
  }

  function findProfile(id) {
    return (state.profiles || []).find((p) => p.id === id);
  }

  function openLogin(id) {
    const profile = findProfile(id);
    loginProfileID = id;
    el.loginTitle.textContent = profile ? `${t("loginTitle")} · ${profile.name}` : t("loginTitle");
    el.loginHint.textContent = profile ? profile.url : t("loginHint");
    el.loginUsername.value = "";
    el.loginPassword.value = "";
    el.loginError.hidden = true;
    el.loginSubmit.disabled = false;
    el.loginModal.hidden = false;
    setTimeout(() => el.loginUsername.focus(), 50);
  }

  function openSetup() {
    const local = state.local || {};
    el.setupPort.value = local.port || 9090;
    el.setupLAN.checked = local.configured ? !!local.lan : true;
    el.setupUsername.value = local.username || "narthex";
    el.setupPassword.value = "";
    el.setupPwHint.textContent = local.configured ? t("passwordHintKeep") : t("passwordHintNew");
    el.setupAutostart.checked = !!local.autostartInstalled;
    el.setupAutostartRow.hidden = !local.autostartSupported || !!local.brewManaged;
    el.setupAutostartRow.style.display = local.autostartSupported && !local.brewManaged ? "" : "none";
    el.setupForm.hidden = false;
    $("#setup-hint").hidden = false;
    el.setupResult.hidden = true;
    el.setupResult.innerHTML = "";
    el.setupSubmit.disabled = false;
    el.setupModal.hidden = false;
    setTimeout(() => el.setupPort.focus(), 50);
  }

  function showSetupResult(result, autostartError) {
    el.setupForm.hidden = true;
    $("#setup-hint").hidden = true;
    el.setupResult.hidden = false;
    let html = `<h3>${esc(t("setupSuccess"))}</h3>`;
    html += `<div class="row">${esc(t("serviceURL"))}: <code>${esc(result.url || "")}</code></div>`;
    if (result.username) {
      html += `<div class="row">${esc(t("username"))}: <code>${esc(result.username)}</code></div>`;
    }
    if (result.lanUrls && result.lanUrls.length) {
      html += `<div class="row">${esc(t("lanHint"))}<br>${result.lanUrls.map((u) => `<code>${esc(u)}</code>`).join("<br>")}</div>`;
    }
    if (result.password) {
      html += `<div class="row">${esc(t("password"))}: <code id="setup-password-value">${esc(result.password)}</code>
        <button class="btn ghost small" data-copy="setup-password-value">${esc(t("copy"))}</button></div>`;
      html += `<p class="small muted">${esc(t("credentialsHint"))}</p>`;
    }
    if (autostartError) {
      html += `<p class="error">${esc(autostartError)}</p>`;
    }
    html += `<div class="result-actions">
      <button class="btn primary" data-action="open-local">${esc(t("openDashboard"))}</button>
      <button class="btn ghost" data-close="setup-modal">${esc(t("close"))}</button>
    </div>`;
    el.setupResult.innerHTML = html;
  }

  async function submitSetup(e) {
    e.preventDefault();
    el.setupSubmit.disabled = true;
    const port = Number(el.setupPort.value);
    const lan = el.setupLAN.checked;
    const username = el.setupUsername.value.trim();
    const password = el.setupPassword.value;
    let autostartError = "";
    const localBefore = state.local || {};
    try {
      const result = await api("local/setup", { port, lan, username, password });
      if (localBefore.autostartSupported && !localBefore.brewManaged) {
        try {
          if (el.setupAutostart.checked) {
            await api("local/autostart", { enabled: true });
          } else if (localBefore.autostartInstalled) {
            await api("local/autostart", { enabled: false });
          }
        } catch (err) {
          autostartError = err.message || t("error");
        }
      }
      await reload();
      showSetupResult(result, autostartError);
    } catch (err) {
      toast(err.message || t("error"), true);
      el.setupSubmit.disabled = false;
    }
  }

  async function submitLogin(e) {
    e.preventDefault();
    el.loginSubmit.disabled = true;
    el.loginError.hidden = true;
    try {
      await api("login", {
        id: loginProfileID,
        username: el.loginUsername.value,
        password: el.loginPassword.value,
      });
      location.href = "/";
    } catch (err) {
      el.loginError.textContent = err.message || t("loginFailed");
      el.loginError.hidden = false;
      el.loginSubmit.disabled = false;
    }
  }

  async function setAutostart(enabled, checkbox) {
    checkbox.disabled = true;
    try {
      await api("local/autostart", { enabled });
      await reload();
      toast(t("saved"));
    } catch (err) {
      checkbox.checked = !enabled;
      toast(err.message || t("error"), true);
    } finally {
      checkbox.disabled = false;
    }
  }

  async function copyFrom(id) {
    const node = document.getElementById(id);
    if (!node) return;
    const text = node.textContent || "";
    try {
      await navigator.clipboard.writeText(text);
      toast(t("copied"));
    } catch (e) {
      const ta = document.createElement("textarea");
      ta.value = text;
      ta.style.position = "fixed";
      ta.style.opacity = "0";
      document.body.appendChild(ta);
      ta.select();
      const ok = document.execCommand("copy");
      ta.remove();
      toast(ok ? t("copied") : t("error"), !ok);
    }
  }

  document.addEventListener("click", async (e) => {
    const closer = e.target.closest("[data-close]");
    if (closer) {
      closeModal(closer.dataset.close);
      return;
    }
    const copy = e.target.closest("[data-copy]");
    if (copy) {
      e.preventDefault();
      await copyFrom(copy.dataset.copy);
      return;
    }
    const btn = e.target.closest("button[data-action]");
    if (!btn) return;
    const action = btn.dataset.action;
    const id = btn.dataset.id || "";
    btn.disabled = true;
    try {
      switch (action) {
        case "setup-local":
          openSetup();
          break;
        case "start-local":
          await startLocal();
          break;
        case "stop-local":
          await stopLocal();
          break;
        case "restart-local":
          await restartLocal();
          break;
        case "open-local":
          await openLocal();
          break;
        case "open-remote":
          location.href = "/";
          break;
        case "connect":
          await connectRemote(id);
          break;
        case "forget":
          await api("forget", { id });
          toast(t("forgotten"));
          await reload();
          break;
        case "delete":
          if (!confirm(t("deleteConfirm"))) break;
          await api("profiles/delete", { id });
          toast(t("removed"));
          await reload();
          break;
      }
    } catch (err) {
      toast(err.message || t("error"), true);
    } finally {
      btn.disabled = false;
    }
  });

  document.addEventListener("change", (e) => {
    if (e.target && e.target.id === "local-autostart") {
      setAutostart(e.target.checked, e.target);
    }
  });

  el.form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const submit = el.form.querySelector('button[type="submit"]');
    submit.disabled = true;
    try {
      const out = await api("profiles", {
        name: el.name.value.trim(),
        url: el.url.value.trim(),
        insecure: el.insecure.checked,
      });
      el.form.reset();
      await reload();
      await connectRemote(out.id);
    } catch (err) {
      toast(err.message || t("invalidURL"), true);
    } finally {
      submit.disabled = false;
    }
  });

  el.setupForm.addEventListener("submit", submitSetup);
  el.loginForm.addEventListener("submit", submitLogin);

  el.lang.addEventListener("change", async () => {
    try {
      const out = await api("language", { lang: el.lang.value });
      state.lang = out.lang;
      state.strings = out.strings;
      render();
    } catch (err) {
      toast(err.message || t("error"), true);
    }
  });

  reload().then(() => {
    if (location.hash === "#setup" && state && state.local && state.local.supported) {
      openSetup();
    }
  });
})();

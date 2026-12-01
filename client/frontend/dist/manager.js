"use strict";

(() => {
  const $ = (sel, root = document) => root.querySelector(sel);
  const tokenMeta = $('meta[name="narthex-client-token"]');
  const clientToken = tokenMeta ? tokenMeta.content : "";

  let state = null;
  let toastTimer = null;

  const el = {
    lang: $("#lang"),
    profiles: $("#profiles"),
    hint: $("#hint"),
    back: $("#back"),
    form: $("#add-form"),
    name: $("#name"),
    url: $("#url"),
    insecure: $("#insecure"),
    version: $("#version"),
    toast: $("#toast"),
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
    toastTimer = setTimeout(() => { el.toast.hidden = true; }, 4200);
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

  function localStatus() {
    const local = state.local || {};
    if (local.running) return t("running");
    if (local.external) return t("serverRunning");
    return t("stopped");
  }

  function serverActions(p) {
    const isLocal = p.kind === "local";
    const local = state.local || {};
    const actions = [];
    if (!p.active) {
      actions.push(`<button class="btn primary small" data-action="connect" data-id="${esc(p.id)}">${esc(t("connect"))}</button>`);
    }
    if (isLocal) {
      if (state.local && state.local.supported && local.running) {
        actions.push(`<button class="btn ghost small" data-action="stop-local">${esc(t("stopLocal"))}</button>`);
      } else if (state.local && state.local.supported && !local.running && !local.external) {
        actions.push(`<button class="btn ghost small" data-action="start-local">${esc(t("startLocal"))}</button>`);
      }
    } else {
      actions.push(`<button class="btn ghost small" data-action="forget" data-id="${esc(p.id)}">${esc(t("forget"))}</button>`);
      actions.push(`<button class="btn danger small" data-action="delete" data-id="${esc(p.id)}">${esc(t("delete"))}</button>`);
    }
    return actions.join("");
  }

  function serverCard(p) {
    const isLocal = p.kind === "local";
    const local = state.local || {};
    const online = p.online;
    const active = p.active;
    const name = isLocal ? t("localDevice") : p.name;
    const url = isLocal && local.url ? local.url : p.url;
    let meta = online ? t("online") : t("offline");
    if (isLocal) {
      meta = local.external && !local.running ? t("serverRunning") : localStatus();
      if (local.error) meta = local.error;
    }
    const password = isLocal && local.password
      ? `<p class="local-password">${esc(t("password"))}: <code>${esc(local.password)}</code> — ${esc(t("passwordHint"))}</p>`
      : "";
    return `
      <article class="server${active ? " active" : ""}">
        <span class="dot${online ? " online" : ""}"></span>
        <div class="server-body">
          <div class="server-name">${esc(name)}${active ? ` <span class="tag">${esc(t("active"))}</span>` : ""}</div>
          <div class="server-url">${esc(url)}</div>
          <div class="server-meta">${esc(meta)}</div>
          ${password}
        </div>
        <div class="server-actions">${serverActions(p)}</div>
      </article>`;
  }

  function render() {
    applyI18n();
    el.back.hidden = !state.active;
    el.hint.hidden = !(state.local && state.local.supported && state.local.external);
    if (!el.hint.hidden) el.hint.textContent = t("serverRunning");

    const profiles = state.profiles || [];
    if (profiles.length === 0) {
      el.profiles.innerHTML = `<p class="empty">${esc(t("noServers"))}</p>`;
      return;
    }
    // Local device first, then remote servers.
    const sorted = [...profiles].sort((a, b) => (a.kind === "local" ? -1 : b.kind === "local" ? 1 : 0));
    el.profiles.innerHTML = sorted.map(serverCard).join("");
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

  async function selectProfile(id) {
    await api("select", { id });
    location.href = "/";
  }

  el.profiles.addEventListener("click", async (e) => {
    const btn = e.target.closest("button[data-action]");
    if (!btn) return;
    const action = btn.dataset.action;
    const id = btn.dataset.id || "";
    btn.disabled = true;
    try {
      if (action === "connect") {
        await selectProfile(id);
      } else if (action === "delete") {
        if (!confirm(t("deleteConfirm"))) { btn.disabled = false; return; }
        await api("profiles/delete", { id });
        toast(t("removed"));
        await reload();
      } else if (action === "forget") {
        await api("forget", { id });
        toast(t("forgotten"));
        await reload();
      } else if (action === "start-local") {
        await api("local/start", {});
        await selectProfile("local");
      } else if (action === "stop-local") {
        await api("local/stop", {});
        await reload();
      }
    } catch (err) {
      toast(err.message || t("error"), true);
      btn.disabled = false;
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
      await selectProfile(out.id);
    } catch (err) {
      toast(err.message || t("invalidURL"), true);
      submit.disabled = false;
    }
  });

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

  reload();
})();

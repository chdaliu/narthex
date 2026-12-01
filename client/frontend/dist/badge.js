"use strict";

(() => {
  const meta = document.querySelector('meta[name="narthex-client-token"]');
  const token = meta ? meta.content : "";
  if (!token) return;
  let badgeStrings = {};

  const style = document.createElement("style");
  style.textContent = `
  .narthex-client-badge {
    position: fixed;
    left: max(14px, env(safe-area-inset-left));
    bottom: max(14px, env(safe-area-inset-bottom));
    z-index: 60;
    display: inline-flex;
    align-items: center;
    gap: 7px;
    padding: 9px 12px;
    border-radius: 999px;
    border: 1px solid rgba(255,255,255,.16);
    background: rgba(16, 20, 30, .72);
    color: #eef2f8;
    font: 600 12px/1 -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
    backdrop-filter: blur(14px);
    -webkit-backdrop-filter: blur(14px);
    box-shadow: 0 10px 30px rgba(0,0,0,.4);
    cursor: pointer;
  }
  .narthex-client-badge img { width: 15px; height: 15px; opacity: .9; }
  .narthex-client-badge:hover { background: rgba(30, 38, 54, .86); }
  `;
  document.head.appendChild(style);

  const btn = document.createElement("button");
  btn.type = "button";
  btn.className = "narthex-client-badge";
  btn.title = "Narthex";
  btn.innerHTML = '<img src="/assets/icons/server.svg" alt=""><span></span>';
  document.body.appendChild(btn);

  fetch("/__client/api/state")
    .then((r) => r.json())
    .then((s) => {
      badgeStrings = s.strings || {};
      const label = badgeStrings.badge || "";
      btn.title = label;
      btn.querySelector("span").textContent = label;
      if (s.local && s.local.password) showPassword(s);
    })
    .catch(() => { /* keep the switcher button even if the status call fails */ });

  btn.addEventListener("click", () => { location.href = "/__client/"; });

  function showPassword(state) {
    const strings = state.strings || {};
    const box = document.createElement("div");
    box.style.cssText = "position:fixed;top:max(14px,env(safe-area-inset-top));left:50%;transform:translateX(-50%);z-index:70;max-width:min(92vw,520px);background:rgba(18,22,32,.96);border:1px solid rgba(110,168,255,.45);border-radius:14px;padding:12px 40px 12px 14px;color:#eef2f8;font:13px/1.45 system-ui;box-shadow:0 16px 44px rgba(0,0,0,.5)";
    const title = document.createElement("strong");
    title.textContent = (strings.password || "Dashboard password") + ": ";
    const code = document.createElement("code");
    code.textContent = state.local.password;
    code.style.cssText = "background:rgba(0,0,0,.35);border-radius:6px;padding:2px 6px";
    const hint = document.createElement("div");
    hint.textContent = strings.passwordHint || "Use this password if you open the dashboard in a browser.";
    hint.style.cssText = "color:#9aa6b8;margin-top:4px;font-size:12px";
    const close = document.createElement("button");
    close.textContent = "×";
    close.setAttribute("aria-label", "close");
    close.style.cssText = "position:absolute;top:6px;right:8px;background:none;border:0;color:#9aa6b8;font-size:20px;cursor:pointer";
    close.onclick = () => box.remove();
    box.append(title, code, hint, close);
    document.body.appendChild(box);
  }

  // The dashboard's "Open" links target the Narthex gateway (or the app's
  // own port). In the client those URLs would open without the session
  // cookie the Go proxy holds, so ask the client for a one-time browser
  // hand-off instead.
  document.addEventListener("click", async (e) => {
    const a = e.target.closest("a.open-btn, a.detail-link");
    if (!a) return;
    e.preventDefault();
    e.stopPropagation();
    const card = a.closest(".card");
    const body = {
      cardId: card ? card.dataset.id || "" : "",
      url: a.getAttribute("href") || "",
    };
    if (!body.cardId && (!body.url || body.url === "#")) return;
    try {
      const res = await fetch("/__client/api/open", {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
          "X-Narthex-Client": token,
        },
        body: JSON.stringify(body),
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(data.error || "open failed");
    } catch (err) {
      const msg = err && err.message ? err.message : badgeStrings.openUnavailable || "";
      const box = document.createElement("div");
      box.textContent = msg;
      box.style.cssText = "position:fixed;left:50%;bottom:80px;transform:translateX(-50%);background:rgba(30,10,10,.95);color:#ffd0d0;border:1px solid rgba(255,123,123,.5);padding:10px 14px;border-radius:10px;z-index:70;font:13px system-ui;max-width:90vw";
      document.body.appendChild(box);
      setTimeout(() => box.remove(), 4000);
    }
  }, true);
})();

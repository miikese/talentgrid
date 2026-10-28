const API = ""; // same origin — the Go server serves this file and the API together

// ---------- tiny state ----------
const state = {
  get token() {
    return localStorage.getItem("tg_token") || "";
  },
  set token(v) {
    v
      ? localStorage.setItem("tg_token", v)
      : localStorage.removeItem("tg_token");
  },
  get role() {
    return localStorage.getItem("tg_role") || "";
  },
  set role(v) {
    v ? localStorage.setItem("tg_role", v) : localStorage.removeItem("tg_role");
  },
  loggedIn() {
    return !!this.token;
  },
};

async function api(path, opts = {}) {
  const headers = {
    "Content-Type": "application/json",
    ...(opts.headers || {}),
  };
  if (state.loggedIn()) headers["Authorization"] = "Bearer " + state.token;
  const res = await fetch(API + path, { ...opts, headers });
  let body = null;
  const text = await res.text();
  if (text) {
    try {
      body = JSON.parse(text);
    } catch {
      body = { error: text };
    }
  }
  if (!res.ok) {
    const err = new Error((body && body.error) || "HTTP " + res.status);
    err.status = res.status;
    throw err;
  }
  return body;
}

function esc(s) {
  return String(s ?? "").replace(
    /[&<>"']/g,
    (c) =>
      ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[
        c
      ],
  );
}
function msgHtml(text, kind) {
  return text
    ? `<div class="msg ${kind}" role="${kind === "error" ? "alert" : "status"}">${esc(text)}</div>`
    : "";
}

// ---------- nav / routing ----------
const ROUTES = [
  "browse",
  "login",
  "register",
  "profile",
  "requests",
  "support",
  "talent",
];
let current = { route: "browse", param: null };

function renderNav() {
  const nav = document.getElementById("nav");
  let items = [
    ["browse", "Browse Talent"],
    ["jobs", "Find Jobs"],
    ["employer", "Post a Job"],
    ["shortlist", "My shortlist"],
    ["support", "Support"],
  ];
  if (state.loggedIn()) {
    items.splice(1, 0, ["profile", "My Profile"], ["requests", "Requests"]);

    if (state.role === "talent")
      items.splice(1, 0, ["applications", "My applications"]);
    if (state.role === "admin")
      items.splice(1, 0, ["admin", "Admin dashboard"]);
    items.push(["logout", "Log out"]);
  } else {
    items.push(["login", "Log in"], ["register", "Register"]);
  }
  nav.innerHTML = items
    .map(
      ([r, label]) =>
        `<button data-r="${r}" class="${current.route === r ? "active" : ""}">${label}</button>`,
    )
    .join("");
  nav.querySelectorAll("button").forEach(
    (b) =>
      (b.onclick = () => {
        if (b.dataset.r === "logout") {
          logout();
        } else {
          go(b.dataset.r);
        }
      }),
  );
}

let pendingRedirect = null;
function go(route, param = null) {
  if (pendingRedirect) {
    clearTimeout(pendingRedirect);
    pendingRedirect = null;
  }
  current = { route, param };
  location.hash = route + (param ? "/" + encodeURIComponent(param) : "");
  renderNav();
  render();
}
function logout() {
  state.token = "";
  state.role = "";
  go("browse");
}

function render() {
  const app = document.getElementById("app");
  app.innerHTML = '<div class="spinner">Loading…</div>';
  const fn =
    {
      browse: renderBrowse,
      login: renderLogin,
      register: renderRegister,
      profile: renderProfile,
      requests: renderRequests,
      support: renderSupport,
      shortlist: renderShortlist,
      talent: renderTalentDetail,
      jobs: renderJobs,
      job: renderJobDetail,
      employer: renderEmployer,
      "job-edit": renderJobEditor,
      applications: renderApplications,
      applicants: renderApplicants,
      admin: renderAdmin,
    }[current.route] || renderBrowse;
  fn(app).catch((e) => {
    app.innerHTML = msgHtml(e.message, "error");
  });
}

// ================= BROWSE =================
const readLocal = (key, fallback) => {
  try {
    return JSON.parse(localStorage.getItem(key)) ?? fallback;
  } catch {
    return fallback;
  }
};
const storeLocal = (key, value) => {
  try {
    localStorage.setItem(key, JSON.stringify(value));
    return true;
  } catch {
    return false;
  }
};
let shortlist = readLocal("tg_shortlist", []);
if (!Array.isArray(shortlist)) shortlist = [];
shortlist = shortlist
  .filter((id) => typeof id === "string" && /^[0-9a-f-]{36}$/i.test(id))
  .slice(0, 12);
let savedSearches = readLocal("tg_searches", []);
if (!Array.isArray(savedSearches)) savedSearches = [];
savedSearches = savedSearches
  .filter(
    (s) =>
      s &&
      typeof s.name === "string" &&
      s.filters &&
      typeof s.filters === "object",
  )
  .slice(0, 8);
let browseState = {
  sector: "",
  skill: "",
  location: "",
  availability: "",
  remote: "",
  sort: "profile",
  q: "",
  page: 1,
};
const initials = (name) =>
  name
    .trim()
    .split(/\s+/)
    .map((n) => n[0])
    .slice(0, 2)
    .join("")
    .toUpperCase();
const rateText = (p) =>
  p.rate_min == null && p.rate_max == null
    ? "Discuss your project"
    : `${p.rate_min == null ? "" : Number(p.rate_min).toLocaleString()}${p.rate_min != null && p.rate_max != null ? " – " : ""}${p.rate_max == null ? "" : Number(p.rate_max).toLocaleString()}${p.rate_type ? " / " + p.rate_type : ""}`;
function toggleShortlist(id, button) {
  const exists = shortlist.includes(id);
  if (!exists && shortlist.length >= 12) {
    alert("Your shortlist holds 12 people. Remove someone before adding more.");
    return;
  }
  const next = exists ? shortlist.filter((x) => x !== id) : [...shortlist, id];
  if (!storeLocal("tg_shortlist", next)) {
    alert("Browser storage is unavailable. Your shortlist could not be saved.");
    return;
  }
  shortlist = next;
  if (button) {
    button.textContent = exists ? "＋ Shortlist" : "✓ Shortlisted";
    button.setAttribute("aria-pressed", String(!exists));
  }
}
function talentCard(t) {
  return `<article class="talent-card"><div class="talent-card-top"><span class="person-avatar">${esc(initials(t.full_name))}</span><span class="availability ${esc(t.availability)}"><i></i>${esc({ open: "Open to work", engaged: "Currently engaged", unavailable: "Unavailable" }[t.availability] || t.availability)}</span></div><p class="sector-label">${esc(t.sector?.name || "Independent professional")}</p><h3><button class="profile-link" data-profile="${esc(t.id)}">${esc(t.full_name)}</button></h3><p class="meta">⌖ ${esc(t.location || "Location not listed")} · ${esc(t.remote_pref || "Work preference not listed")}</p><p class="talent-bio">${esc(t.bio || "This professional is building their profile. View their details to learn more.")}</p><div class="skills">${(
    t.skills || []
  )
    .slice(0, 4)
    .map((k) => `<span class="chip">${esc(k.name)}</span>`)
    .join(
      "",
    )}${t.skills.length > 4 ? `<span class="chip">+${t.skills.length - 4}</span>` : ""}</div><div class="talent-card-bottom"><span><small>Listed rate · currency to confirm</small><strong>${esc(rateText(t))}</strong></span><button class="shortlist-button" data-save="${esc(t.id)}" aria-pressed="${shortlist.includes(t.id)}">${shortlist.includes(t.id) ? "✓ Shortlisted" : "＋ Shortlist"}</button></div></article>`;
}
function bindCards(box) {
  box
    .querySelectorAll("[data-profile]")
    .forEach((b) => (b.onclick = () => go("talent", b.dataset.profile)));
  box
    .querySelectorAll("[data-save]")
    .forEach((b) => (b.onclick = () => toggleShortlist(b.dataset.save, b)));
}
async function renderBrowse(app) {
  const sectors = await api("/api/sectors");
  app.innerHTML = `<section class="browse-hero"><div><p class="eyebrow"><span></span>Independent talent. Real possibilities.</p><h1>Your next great project<br>starts with <em>the right people.</em></h1><p>From the first idea to the final detail. Discover professionals<br class="desktop-break"> with the skills, experience and care your work deserves.</p><div class="hero-actions"><button class="btn" id="find-talent">Find your people ↗</button><button class="btn secondary" id="join-grid">Share your talent</button></div><div class="hero-note">✦ Across sectors &nbsp; · &nbsp; Direct connections &nbsp; · &nbsp; Your choice</div></div><div class="hero-art" aria-hidden="true"><span class="orbit">✦</span><div class="art-tag tag-one">A skill worth sharing.</div><div class="art-tag tag-two">An idea worth building.</div><span class="art-small">GOOD WORK STARTS HERE</span></div></section><section class="discovery"><div class="section-heading"><div><p class="eyebrow">MAKE SOMETHING GOOD</p><h2>Meet your next collaborator.</h2></div><span class="meta">Profiles are supplied by members.</span></div><form class="filter-card" id="search-form"><div class="search-row"><label class="search-field"><span>⌕</span><input id="f-q" aria-label="Search talent" placeholder="A name, a skill, a possibility…" value="${esc(browseState.q)}" maxlength="100"></label><label class="search-field"><span>⌖</span><input id="f-location" aria-label="Location" placeholder="City or state" value="${esc(browseState.location)}" maxlength="100"></label><button class="btn" type="submit">Search talent ↗</button></div><div class="sector-chips"><button type="button" class="chip clickable ${browseState.sector ? "" : "active"}" data-slug="">All sectors</button>${sectors.map((s) => `<button type="button" class="chip clickable ${browseState.sector === s.slug ? "active" : ""}" data-slug="${esc(s.slug)}">${esc(s.name)}</button>`).join("")}</div><div class="advanced-filters"><label>Availability<select id="f-availability"><option value="">Any availability</option><option value="open">Open to work</option><option value="engaged">Engaged</option><option value="unavailable">Unavailable</option></select></label><label>Work style<select id="f-remote"><option value="">Any work style</option>${["remote", "onsite", "hybrid", "any"].map((v) => `<option value="${v}">${v}</option>`).join("")}</select></label><label>Must-have skills<input id="f-skills" placeholder="e.g. Python, Project Management" value="${esc(browseState.skill)}" maxlength="300"></label><label>Sort by<select id="f-sort"><option value="profile">Profile completeness</option><option value="recent">Recently joined</option><option value="name">Name A–Z</option></select></label></div><div class="filter-footer"><small>Skill filters match every listed skill. Profile completeness is not a verification badge.</small><button class="text-button" type="button" id="reset-filters">Reset filters</button><button class="text-button" type="button" id="save-search">Save search</button></div></form><div class="saved-search-row">${savedSearches.map((s, i) => `<button data-search="${i}">↗ ${esc(s.name)}</button>`).join("")}</div><div id="result-label" class="results-label" aria-live="polite"></div><div id="results" aria-busy="true"><p class="spinner">Finding your people…</p></div></section><section class="invitation"><div><p class="eyebrow">YOUR NEXT STEP</p><h2>Good at something?<br>Let the right people find you.</h2><p>Build a profile, share your experience, and decide who you connect with.</p></div><button class="btn" id="build-profile">${state.loggedIn() ? "Manage your profile" : "Create your profile"} ↗</button></section>`;
  document.getElementById("find-talent").onclick = () =>
    document
      .getElementById("search-form")
      .scrollIntoView({ behavior: "smooth" });
  document.getElementById("join-grid").onclick = () =>
    go(state.loggedIn() ? "profile" : "register");
  document.getElementById("build-profile").onclick = () =>
    go(state.loggedIn() ? "profile" : "register");
  for (const [id, key] of [
    ["f-availability", "availability"],
    ["f-remote", "remote"],
    ["f-sort", "sort"],
  ])
    document.getElementById(id).value = browseState[key];
  const readFilters = () => {
    for (const [id, key] of [
      ["f-q", "q"],
      ["f-location", "location"],
      ["f-availability", "availability"],
      ["f-remote", "remote"],
      ["f-skills", "skill"],
      ["f-sort", "sort"],
    ])
      browseState[key] = document.getElementById(id).value.trim();
    browseState.page = 1;
  };
  document.getElementById("search-form").onsubmit = (e) => {
    e.preventDefault();
    readFilters();
    loadResults();
  };
  app.querySelectorAll("[data-slug]").forEach(
    (c) =>
      (c.onclick = () => {
        readFilters();
        browseState.sector = c.dataset.slug;
        renderBrowse(app);
      }),
  );
  document.getElementById("reset-filters").onclick = () => {
    browseState = {
      sector: "",
      skill: "",
      location: "",
      availability: "",
      remote: "",
      sort: "profile",
      q: "",
      page: 1,
    };
    renderBrowse(app);
  };
  document.getElementById("save-search").onclick = () => {
    readFilters();
    const name = prompt("Name this search (saved on this browser)");
    if (!name?.trim()) return;
    const next = [
      { name: name.trim().slice(0, 60), filters: { ...browseState } },
      ...savedSearches,
    ].slice(0, 8);
    if (storeLocal("tg_searches", next)) {
      savedSearches = next;
      renderBrowse(app);
    } else alert("Browser storage is unavailable.");
  };
  app.querySelectorAll("[data-search]").forEach(
    (b) =>
      (b.onclick = () => {
        browseState = {
          ...browseState,
          ...savedSearches[Number(b.dataset.search)].filters,
          page: 1,
        };
        renderBrowse(app);
      }),
  );
  let resultsRun = 0;
  await loadResults();
  async function loadResults() {
    const run = ++resultsRun;
    const box = document.getElementById("results"),
      label = document.getElementById("result-label");
    box.setAttribute("aria-busy", "true");
    box.innerHTML = '<p class="spinner">Finding your people…</p>';
    const qs = new URLSearchParams();
    Object.entries(browseState).forEach(([key, value]) => {
      if (value) qs.set(key, String(value));
    });
    try {
      const res = await api("/api/talent?" + qs);
      if (run !== resultsRun || !box.isConnected) return;
      label.textContent = `${res.total} ${res.total === 1 ? "professional" : "professionals"} found${qs.get("skill") ? " · Matching all requested skills" : ""}`;
      box.innerHTML = res.data.length
        ? `<div class="talent-grid">${res.data.map(talentCard).join("")}</div><div class="pager"><button class="btn secondary" id="prev" ${res.page <= 1 ? "disabled" : ""}>← Previous</button><span class="meta">Page ${res.page} of ${Math.max(1, Math.ceil(res.total / res.limit))}</span><button class="btn secondary" id="next" ${res.page * res.limit >= res.total ? "disabled" : ""}>Next →</button></div>`
        : `<div class="empty-state"><span>✦</span><h3>${res.total ? "No profiles on this page." : "A little room for new possibilities."}</h3><p>No profiles match this search. Try fewer filters, or become one of the first people to share your talent.</p><button class="btn secondary" id="empty-reset">Explore all talent</button></div>`;
      bindCards(box);
      const prev = box.querySelector("#prev"),
        next = box.querySelector("#next");
      if (prev)
        prev.onclick = () => {
          browseState.page--;
          loadResults();
        };
      if (next)
        next.onclick = () => {
          browseState.page++;
          loadResults();
        };
      const reset = box.querySelector("#empty-reset");
      if (reset)
        reset.onclick = () => document.getElementById("reset-filters").click();
    } catch (e) {
      if (run !== resultsRun || !box.isConnected) return;
      box.innerHTML =
        msgHtml(e.message, "error") +
        '<button class="btn secondary" id="retry-search">Try again</button>';
      box.querySelector("#retry-search").onclick = loadResults;
    } finally {
      if (run === resultsRun && box.isConnected)
        box.setAttribute("aria-busy", "false");
    }
  }
}
async function renderShortlist(app) {
  app.innerHTML = `<div class="section-heading"><div><p class="eyebrow">PEOPLE TO KEEP IN MIND</p><h1>Your shortlist.</h1><p class="meta">Up to 12 people, saved on this browser. Compare up to three at a time.</p></div><button class="btn secondary" id="clear-shortlist">Clear shortlist</button></div><div id="shortlist-result"><p class="spinner">Loading current public profiles…</p></div><div class="device-note">Your shortlist and saved searches are stored on this device. Clearing browser data removes them. <button class="text-button" id="clear-searches">Clear saved searches</button></div>`;
  document.getElementById("clear-shortlist").onclick = () => {
    if (
      confirm("Clear the shortlist on this browser?") &&
      storeLocal("tg_shortlist", [])
    ) {
      shortlist = [];
      renderShortlist(app);
    }
  };
  document.getElementById("clear-searches").onclick = () => {
    if (
      confirm("Clear saved searches on this browser?") &&
      storeLocal("tg_searches", [])
    ) {
      savedSearches = [];
      renderShortlist(app);
    }
  };
  const outcomes = await Promise.all(
    shortlist.map(async (id) => {
      try {
        return { id, profile: await api("/api/users/" + id) };
      } catch (e) {
        return { id, error: e.message };
      }
    }),
  );
  const box = document.getElementById("shortlist-result");
  if (!box) return;
  if (!outcomes.length) {
    box.innerHTML =
      '<div class="empty-state"><span>♡</span><h3>Make room for your next collaborator.</h3><p>Use “Shortlist” while browsing to keep useful profiles close.</p><button class="btn" id="browse-again">Discover talent ↗</button></div>';
    box.querySelector("button").onclick = () => go("browse");
    return;
  }
  box.innerHTML = `<div class="talent-grid">${outcomes.map((o) => (o.profile ? talentCard(o.profile) : `<article class="card"><h3>Profile unavailable</h3><p class="meta">${esc(o.error)}</p><button class="shortlist-button" data-save="${esc(o.id)}">Remove from shortlist</button></article>`)).join("")}</div><section class="comparison"><h2>A closer look, side by side.</h2><div class="compare-controls">${outcomes
    .filter((o) => o.profile)
    .map(
      (o, i) =>
        `<label><input type="checkbox" data-compare="${esc(o.id)}" ${i < 3 ? "checked" : ""}>${esc(o.profile.full_name)}</label>`,
    )
    .join("")}</div><div id="comparison-table"></div></section>`;
  bindCards(box);
  box.querySelectorAll("[data-save]").forEach(
    (b) =>
      (b.onclick = () => {
        toggleShortlist(b.dataset.save);
        renderShortlist(app);
      }),
  );
  const comparison = () => {
    const selected = [...box.querySelectorAll("[data-compare]:checked")].map(
      (x) => outcomes.find((o) => o.id === x.dataset.compare).profile,
    );
    const rows = [
      ["Sector", (p) => p.sector?.name || "Not listed"],
      ["Location", (p) => p.location || "Not listed"],
      ["Availability", (p) => p.availability],
      ["Work style", (p) => p.remote_pref || "Not listed"],
      ["Skills", (p) => p.skills.map((s) => s.name).join(", ") || "Not listed"],
      ["Listed rate (confirm currency)", rateText],
      ["Experience entries", (p) => p.experience.length],
      ["Profile completeness", (p) => p.profile_completeness + "%"],
    ];
    box.querySelector("#comparison-table").innerHTML = selected.length
      ? `<div class="table-scroll"><table><caption>Public profile comparison. Details are supplied by members.</caption><thead><tr><th scope="col">Profile detail</th>${selected.map((p) => `<th scope="col">${esc(p.full_name)}</th>`).join("")}</tr></thead><tbody>${rows.map(([name, fn]) => `<tr><th scope="row">${esc(name)}</th>${selected.map((p) => `<td>${esc(fn(p))}</td>`).join("")}</tr>`).join("")}</tbody></table></div>`
      : '<p class="meta">Choose up to three profiles above.</p>';
  };
  box.querySelectorAll("[data-compare]").forEach(
    (c) =>
      (c.onchange = () => {
        if (box.querySelectorAll("[data-compare]:checked").length > 3) {
          c.checked = false;
          alert("Compare up to three people at a time.");
        }
        comparison();
      }),
  );
  comparison();
}

// ================= TALENT DETAIL =================
async function renderTalentDetail(app) {
  const id = current.param;
  const p = await api("/api/users/" + id);
  app.innerHTML = `
    <div class="card">
      <div class="profile-heading"><span class="person-avatar">${esc(initials(p.full_name))}</span><div><p class="eyebrow">MEET YOUR NEXT COLLABORATOR</p><h2>${esc(p.full_name)}</h2></div></div><div class="button-row"><button class="btn secondary" id="detail-save" aria-pressed="${shortlist.includes(p.id)}">${shortlist.includes(p.id) ? "✓ Shortlisted" : "＋ Shortlist"}</button><button class="btn secondary" id="share-profile">Copy profile link ↗</button></div><div id="share-message" role="status"></div>
      <div class="meta">${p.sector ? esc(p.sector.name) : ""}${p.subsector ? " · " + esc(p.subsector.name) : ""} ${p.location ? "· " + esc(p.location) : ""} · ${esc(p.availability)}</div>
      <p>${esc(p.bio) || '<span class="meta">No bio yet.</span>'}</p>
      <div>${p.skills.map((s) => `<span class="chip">${esc(s.name)}</span>`).join("")}</div>
      <div class="profile-facts"><span><small>Work style</small><strong>${esc(p.remote_pref || "Not listed")}</strong></span><span><small>Listed rate · confirm currency</small><strong>${esc(rateText(p))}</strong></span></div><h3>Experience</h3>
      ${
        p.experience.length === 0
          ? '<p class="meta">No experience listed.</p>'
          : p.experience
              .map(
                (e) => `
          <div class="exp-item">
            <strong>${esc(e.role_title)}</strong> at ${esc(e.company_name)}<br>
            <small>${esc(e.start_date)} – ${e.end_date ? esc(e.end_date) : "Present"} ${e.location ? "· " + esc(e.location) : ""}</small>
            <p>${esc(e.description)}</p>
          </div>`,
              )
              .join("")
      }
      <div id="contact-area"></div>
    </div>
  `;
  document.getElementById("detail-save").onclick = (e) =>
    toggleShortlist(p.id, e.currentTarget);
  document.getElementById("share-profile").onclick = () =>
    navigator.clipboard
      .writeText(location.origin + "/#talent/" + p.id)
      .then(
        () =>
          (document.getElementById("share-message").textContent =
            "Profile link copied."),
      )
      .catch(
        () =>
          (document.getElementById("share-message").textContent =
            "Copy the profile link from the address bar."),
      );
  const area = document.getElementById("contact-area");
  if (!state.loggedIn()) {
    area.innerHTML = `<p class="meta">Log in as a client to request contact.</p>`;
  } else if (state.role !== "client") {
    area.innerHTML = `<p class="meta">Only client accounts can send contact requests.</p>`;
  } else {
    area.innerHTML = `
      <h3>Request Contact</h3>
      <textarea id="req-msg" placeholder="Say hello and explain what you need..."></textarea>
      <button class="btn" id="send-req">Send request</button>
      <div id="req-result"></div>
    `;
    document.getElementById("send-req").onclick = async () => {
      try {
        await api("/api/talent/" + id + "/contact-request", {
          method: "POST",
          body: JSON.stringify({
            message: document.getElementById("req-msg").value,
          }),
        });
        document.getElementById("req-result").innerHTML = msgHtml(
          "Request sent!",
          "ok",
        );
      } catch (e) {
        document.getElementById("req-result").innerHTML = msgHtml(
          e.message,
          "error",
        );
      }
    };
  }
}

// ================= LOGIN =================
async function renderLogin(app) {
  app.innerHTML = `
    <div class="card" style="max-width:420px;margin:0 auto">
      <h2>Log in</h2>
      <div id="login-msg"></div>
      <label for="l-email">Email</label><input id="l-email" type="email" autocomplete="email">
      <label for="l-pass">Password</label><input id="l-pass" type="password" autocomplete="current-password">
      <button class="btn" id="l-submit">Log in</button>
      <button class="btn secondary hidden" id="l-reactivate">Reactivate account</button>
    </div>
  `;
  document.getElementById("l-submit").onclick = async () => {
    const email = document.getElementById("l-email").value.trim();
    const password = document.getElementById("l-pass").value;
    const msgBox = document.getElementById("login-msg");
    const reactivateBtn = document.getElementById("l-reactivate");
    reactivateBtn.classList.add("hidden");
    try {
      const res = await api("/api/users/login", {
        method: "POST",
        body: JSON.stringify({ email, password }),
      });
      state.token = res.token;
      state.role = res.role;
      go(
        res.role === "admin"
          ? "admin"
          : res.role === "client"
            ? "employer"
            : "profile",
      );
    } catch (e) {
      msgBox.innerHTML = msgHtml(e.message, "error");
      if (e.status === 403) {
        reactivateBtn.classList.remove("hidden");
        reactivateBtn.onclick = async () => {
          try {
            const res = await api("/api/users/reactivate", {
              method: "POST",
              body: JSON.stringify({ email, password }),
            });
            state.token = res.token;
            state.role = res.role;
            go(
              res.role === "admin"
                ? "admin"
                : res.role === "client"
                  ? "employer"
                  : "profile",
            );
          } catch (e2) {
            msgBox.innerHTML = msgHtml(e2.message, "error");
          }
        };
      }
    }
  };
}

// ================= REGISTER =================
async function renderRegister(app) {
  app.innerHTML = `
    <div class="card" style="max-width:420px;margin:0 auto">
      <h2>Create an account</h2>
      <div id="reg-msg"></div>
      <label>Full name</label><input id="r-name">
      <label>Email</label><input id="r-email" type="email">
      <label>Password (min 8 characters)</label><input id="r-pass" type="password">
      <label>I am a…</label>
      <select id="r-role"><option value="talent">Talent looking for work</option><option value="client">Employer / client looking to hire</option></select>
      <button class="btn" id="r-submit">Create account</button>
    </div>
  `;
  if (current.param === "employer") {
    document.getElementById("r-role").value = "client";
    app.querySelector("h2").textContent = "Register your employer account";
  }
  document.getElementById("r-submit").onclick = async () => {
    const msgBox = document.getElementById("reg-msg");
    try {
      await api("/api/users/register", {
        method: "POST",
        body: JSON.stringify({
          full_name: document.getElementById("r-name").value.trim(),
          email: document.getElementById("r-email").value.trim(),
          password: document.getElementById("r-pass").value,
          role: document.getElementById("r-role").value,
        }),
      });
      msgBox.innerHTML = msgHtml("Account created! You can log in now.", "ok");
      pendingRedirect = setTimeout(() => {
        if (current.route === "register") go("login");
      }, 900);
    } catch (e) {
      msgBox.innerHTML = msgHtml(e.message, "error");
    }
  };
}

// ================= PROFILE =================
async function renderProfile(app) {
  const p = await api("/api/me");
  const sectors = await api("/api/sectors");
  const mySector = sectors.find((s) => p.sector && s.id === p.sector.id);

  app.innerHTML = `
    <div class="card">
      <h2>My Profile</h2>
      <div class="meta">${esc(p.email)} · ${esc(p.role)}</div>
      <div class="bar"><div style="width:${p.profile_completeness}%"></div></div>
      <div class="meta">${p.profile_completeness}% complete</div>
      <div id="profile-msg"></div>

      <label>Full name</label><input id="p-name" value="${esc(p.full_name)}">
      <label>Bio</label><textarea id="p-bio">${esc(p.bio)}</textarea>
      <div class="row">
        <div><label>Location</label><input id="p-location" value="${esc(p.location)}"></div>
        <div><label>Phone</label><input id="p-phone" value="${esc(p.phone)}"></div>
      </div>
      <div class="row">
        <div><label>Availability</label>
          <select id="p-availability">
            ${["open", "engaged", "unavailable"].map((v) => `<option value="${v}" ${p.availability === v ? "selected" : ""}>${v}</option>`).join("")}
          </select>
        </div>
        <div><label>Remote preference</label>
          <select id="p-remote">
            <option value="">—</option>
            ${["remote", "onsite", "hybrid", "any"].map((v) => `<option value="${v}" ${p.remote_pref === v ? "selected" : ""}>${v}</option>`).join("")}
          </select>
        </div>
      </div>
      <div class="row">
        <div><label>Rate min</label><input id="p-rate-min" type="number" value="${p.rate_min ?? ""}"></div>
        <div><label>Rate max</label><input id="p-rate-max" type="number" value="${p.rate_max ?? ""}"></div>
        <div><label>Rate type</label>
          <select id="p-rate-type">
            <option value="">—</option>
            ${["hourly", "project", "monthly"].map((v) => `<option value="${v}" ${p.rate_type === v ? "selected" : ""}>${v}</option>`).join("")}
          </select>
        </div>
      </div>
      <button class="btn" id="save-profile">Save changes</button>
    </div>

    <div class="card">
      <h3>Sector</h3>
      <div class="row">
        <div><label>Sector</label>
          <select id="sel-sector"><option value="">— choose —</option>
            ${sectors.map((s) => `<option value="${s.id}" ${p.sector && p.sector.id === s.id ? "selected" : ""}>${esc(s.name)}</option>`).join("")}
          </select>
        </div>
        <div><label>Subsector</label><select id="sel-subsector"><option value="">—</option></select></div>
      </div>
      <button class="btn secondary" id="save-sector">Save sector</button>
      <div id="sector-msg"></div>
    </div>

    <div class="card">
      <h3>Skills</h3>
      <div class="skill-grid" id="skill-grid">Loading skills…</div>
      <button class="btn secondary" id="save-skills">Save skills</button>
      <div id="skills-msg"></div>
    </div>

    <div class="card">
      <h3>Work Experience</h3>
      <div id="exp-list">${renderExpList(p.experience)}</div>
      <h4>Add experience</h4>
      <div class="row">
        <div><label>Company</label><input id="e-company"></div>
        <div><label>Role</label><input id="e-role"></div>
      </div>
      <div class="row">
        <div><label>Start date</label><input id="e-start" type="date"></div>
        <div><label>End date (blank = current)</label><input id="e-end" type="date"></div>
        <div><label>Location</label><input id="e-location"></div>
      </div>
      <label>Description</label><textarea id="e-desc"></textarea>
      <button class="btn secondary" id="add-exp">Add experience</button>
      <div id="exp-msg"></div>
    </div>

    <div class="card">
      <h3>Account</h3>
      <label>Current password</label><input id="pw-current" type="password">
      <label>New password</label><input id="pw-new" type="password">
      <button class="btn secondary" id="change-pw">Change password</button>
      <div id="pw-msg"></div>
      <hr style="border-color:var(--border);margin:16px 0">
      <button class="btn danger" id="deactivate">Deactivate account</button>
    </div>
  `;

  // --- save profile ---
  document.getElementById("save-profile").onclick = async () => {
    const box = document.getElementById("profile-msg");
    const toNum = (v) => (v === "" ? null : parseFloat(v));
    try {
      await api("/api/me", {
        method: "PATCH",
        body: JSON.stringify({
          full_name: document.getElementById("p-name").value.trim(),
          bio: document.getElementById("p-bio").value.trim() || null,
          location: document.getElementById("p-location").value.trim() || null,
          phone: document.getElementById("p-phone").value.trim() || null,
          availability: document.getElementById("p-availability").value,
          remote_pref: document.getElementById("p-remote").value || null,
          rate_min: toNum(document.getElementById("p-rate-min").value),
          rate_max: toNum(document.getElementById("p-rate-max").value),
          rate_type: document.getElementById("p-rate-type").value || null,
        }),
      });
      box.innerHTML = msgHtml("Saved!", "ok");
      renderNav();
    } catch (e) {
      box.innerHTML = msgHtml(e.message, "error");
    }
  };

  // --- sector/subsector ---
  const subSel = document.getElementById("sel-subsector");
  function fillSubsectors(sectorId, selectedId) {
    const s = sectors.find((s) => s.id == sectorId);
    subSel.innerHTML =
      '<option value="">—</option>' +
      (s
        ? s.subsectors
            .map(
              (ss) =>
                `<option value="${ss.id}" ${selectedId == ss.id ? "selected" : ""}>${esc(ss.name)}</option>`,
            )
            .join("")
        : "");
  }
  fillSubsectors(
    p.sector ? p.sector.id : "",
    p.subsector ? p.subsector.id : "",
  );
  document.getElementById("sel-sector").onchange = (e) =>
    fillSubsectors(e.target.value, "");
  document.getElementById("save-sector").onclick = async () => {
    const box = document.getElementById("sector-msg");
    const sectorId = document.getElementById("sel-sector").value;
    if (!sectorId) {
      box.innerHTML = msgHtml("Choose a sector first.", "error");
      return;
    }
    const subId = document.getElementById("sel-subsector").value;
    try {
      await api("/api/me/sector", {
        method: "PUT",
        body: JSON.stringify({
          sector_id: parseInt(sectorId),
          subsector_id: subId ? parseInt(subId) : null,
        }),
      });
      box.innerHTML = msgHtml("Sector saved!", "ok");
    } catch (e) {
      box.innerHTML = msgHtml(e.message, "error");
    }
  };

  // --- skills ---
  const allSkills = await api("/api/skills");
  const mySkillIds = new Set(p.skills.map((s) => s.id));
  document.getElementById("skill-grid").innerHTML = allSkills
    .map(
      (s) =>
        `<label><input type="checkbox" value="${s.id}" ${mySkillIds.has(s.id) ? "checked" : ""}> ${esc(s.name)}</label>`,
    )
    .join("");
  document.getElementById("save-skills").onclick = async () => {
    const box = document.getElementById("skills-msg");
    const ids = [...document.querySelectorAll("#skill-grid input:checked")].map(
      (i) => parseInt(i.value),
    );
    try {
      await api("/api/me/skills", {
        method: "PUT",
        body: JSON.stringify({ skill_ids: ids }),
      });
      box.innerHTML = msgHtml("Skills saved!", "ok");
    } catch (e) {
      box.innerHTML = msgHtml(e.message, "error");
    }
  };

  // --- experience add/delete ---
  document.getElementById("add-exp").onclick = async () => {
    const box = document.getElementById("exp-msg");
    try {
      await api("/api/me/experience", {
        method: "POST",
        body: JSON.stringify({
          company_name: document.getElementById("e-company").value.trim(),
          role_title: document.getElementById("e-role").value.trim(),
          location: document.getElementById("e-location").value.trim() || null,
          start_date: document.getElementById("e-start").value,
          end_date: document.getElementById("e-end").value || null,
          description: document.getElementById("e-desc").value.trim() || null,
        }),
      });
      renderProfile(app);
    } catch (e) {
      box.innerHTML = msgHtml(e.message, "error");
    }
  };
  app.querySelectorAll("[data-del-exp]").forEach(
    (btn) =>
      (btn.onclick = async () => {
        try {
          await api("/api/me/experience/" + btn.dataset.delExp, {
            method: "DELETE",
          });
          renderProfile(app);
        } catch (e) {
          document.getElementById("exp-msg").innerHTML = msgHtml(
            e.message,
            "error",
          );
        }
      }),
  );

  // --- password / deactivate ---
  document.getElementById("change-pw").onclick = async () => {
    const box = document.getElementById("pw-msg");
    try {
      await api("/api/me/password", {
        method: "PATCH",
        body: JSON.stringify({
          current_password: document.getElementById("pw-current").value,
          new_password: document.getElementById("pw-new").value,
        }),
      });
      state.token = "";
      state.role = "";
      go("login");
      document.getElementById("login-msg").innerHTML = msgHtml(
        "Password changed. Sign in again with your new password.",
        "ok",
      );
    } catch (e) {
      box.innerHTML = msgHtml(e.message, "error");
    }
  };
  document.getElementById("deactivate").onclick = async () => {
    if (
      !confirm(
        "Deactivate your account? You can reactivate later by logging in with the same email and password.",
      )
    )
      return;
    try {
      await api("/api/me/deactivate", { method: "POST" });
      logout();
    } catch (e) {
      document.getElementById("pw-msg").innerHTML = msgHtml(e.message, "error");
    }
  };
}

function renderExpList(list) {
  if (list.length === 0) return '<p class="meta">No experience added yet.</p>';
  return list
    .map(
      (e) => `
    <div class="exp-item">
      <strong>${esc(e.role_title)}</strong> at ${esc(e.company_name)}
      <button class="btn danger" style="padding:3px 8px;font-size:12px;margin-left:8px" data-del-exp="${e.id}">Delete</button><br>
      <small>${esc(e.start_date)} – ${e.end_date ? esc(e.end_date) : "Present"} ${e.location ? "· " + esc(e.location) : ""}</small>
      <p>${esc(e.description)}</p>
    </div>`,
    )
    .join("");
}

// ================= REQUESTS =================
async function renderRequests(app) {
  const list = await api("/api/me/contact-requests");
  app.innerHTML = `
    <div class="card">
      <h2>${state.role === "client" ? "Requests I've sent" : "Requests I've received"}</h2>
      ${state.role === "talent" ? '<p class="meta">Approving shares your email and profile phone number with that client. Declining keeps them private.</p>' : ""}<div id="req-items">${list.length === 0 ? '<p class="meta">Nothing here yet.</p>' : ""}</div>
    </div>
  `;
  const box = document.getElementById("req-items");
  box.innerHTML = list
    .map(
      (r) => `
    <div class="talent-card">
      <strong>${esc(r.other_party_name)}</strong> — <span class="chip">${esc(r.status)}</span>
      <p>${esc(r.message) || '<span class="meta">No message</span>'}</p>${r.talent_email ? `<div class="contact-details"><strong>Contact shared with you</strong><p>${esc(r.talent_email)}</p>${r.talent_phone ? `<p>${esc(r.talent_phone)}</p>` : ""}</div>` : ""}
      <div class="meta">Sent ${new Date(r.created_at).toLocaleString()}</div>
      ${
        state.role === "talent" && r.status === "pending"
          ? `
        <button class="btn" data-approve="${r.id}">Approve & share my contact</button>
        <button class="btn danger" data-decline="${r.id}">Decline</button>
      `
          : ""
      }
    </div>
  `,
    )
    .join("");
  box
    .querySelectorAll("[data-approve]")
    .forEach((b) => (b.onclick = () => respond(b.dataset.approve, "approved")));
  box
    .querySelectorAll("[data-decline]")
    .forEach((b) => (b.onclick = () => respond(b.dataset.decline, "declined")));
  async function respond(id, status) {
    try {
      await api("/api/me/contact-requests/" + id, {
        method: "PATCH",
        body: JSON.stringify({ status }),
      });
      renderRequests(app);
    } catch (e) {
      alert(e.message);
    }
  }
}

// ================= SUPPORT =================
async function renderSupport(app) {
  app.innerHTML = `
    <div class="card" style="max-width:480px;margin:0 auto">
      <h2>Contact Support</h2>
      <div id="support-msg"></div>
      ${!state.loggedIn() ? '<label>Your email</label><input id="s-email" type="email">' : ""}
      <label>Subject</label><input id="s-subject">
      <label>Message</label><textarea id="s-message"></textarea>
      <button class="btn" id="s-submit">Send</button>
    </div>
  `;
  document.getElementById("s-submit").onclick = async () => {
    const box = document.getElementById("support-msg");
    try {
      const body = {
        subject: document.getElementById("s-subject").value.trim(),
        message: document.getElementById("s-message").value.trim(),
      };
      if (!state.loggedIn())
        body.email = document.getElementById("s-email").value.trim();
      await api("/api/support", { method: "POST", body: JSON.stringify(body) });
      box.innerHTML = msgHtml("Message sent — we'll get back to you.", "ok");
      document.getElementById("s-subject").value = "";
      document.getElementById("s-message").value = "";
    } catch (e) {
      box.innerHTML = msgHtml(e.message, "error");
    }
  };
}

// ---------- boot ----------
function routeFromHash() {
  const [r, param] = location.hash.slice(1).split("/");
  current = {
    route: [
      "browse",
      "login",
      "register",
      "profile",
      "requests",
      "support",
      "talent",
      "shortlist",
      "jobs",
      "job",
      "employer",
      "job-edit",
      "applications",
      "applicants",
      "admin",
    ].includes(r)
      ? r
      : "browse",
    param: param || null,
  };
  renderNav();
  render();
}
window.addEventListener("hashchange", () => {
  const [r, p] = location.hash.slice(1).split("/");
  if (current.route !== r || current.param !== (p || null)) routeFromHash();
});
routeFromHash();

const accessibilityObserver = new MutationObserver(() => {
  document.querySelectorAll("label").forEach((l) => {
    if (l.htmlFor || l.querySelector("input,select,textarea")) return;
    const field = l.nextElementSibling;
    if (field?.matches("input,select,textarea") && field.id)
      l.htmlFor = field.id;
  });
});
accessibilityObserver.observe(document.getElementById("app"), {
  childList: true,
  subtree: true,
});
document.addEventListener("keydown", (e) => {
  if (
    e.key === "Enter" &&
    e.target.matches("input") &&
    ["login", "register"].includes(current.route)
  ) {
    e.preventDefault();
    document
      .getElementById(current.route === "login" ? "l-submit" : "r-submit")
      ?.click();
  }
});

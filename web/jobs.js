/* Public careers, employer hiring and server-authorized moderation. */
const jobTypes = [
  "full-time",
  "part-time",
  "contract",
  "internship",
  "temporary",
];
const jobWorkStyles = ["remote", "onsite", "hybrid"];
const jobExperience = ["entry", "mid", "senior", "lead", "any"];
const jobCurrencies = [
  "NGN",
  "USD",
  "EUR",
  "GBP",
  "GHS",
  "KES",
  "CAD",
  "ZAR",
  "XOF",
];
let employerPage = 1;
let jobFilters = {
  q: "",
  location: "",
  work_style: "",
  employment_type: "",
  experience_level: "",
  sector: "",
  page: 1,
};
const options = (values, selected) =>
  values
    .map(
      (v) =>
        `<option value="${esc(v)}" ${v === selected ? "selected" : ""}>${esc(v.replaceAll("-", " "))}</option>`,
    )
    .join("");
const jobSalary = (j) =>
  j.salary_min == null && j.salary_max == null
    ? "Salary not disclosed"
    : `${j.salary_currency} ${j.salary_min == null ? "up to " : Number(j.salary_min).toLocaleString()}${j.salary_min != null && j.salary_max != null ? " – " : ""}${j.salary_max == null ? "" : Number(j.salary_max).toLocaleString()} / ${j.salary_period}`;
const jobStatusLabel = (status) =>
  ({
    pending: "Awaiting review",
    published: "Open for applications",
    draft: "Draft",
    rejected: "Changes requested",
    closed: "Closed",
  })[status] || status;
function jobCard(j, manage = false) {
  return `<article class="job-card"><div class="job-card-top"><span class="company-avatar">${esc(initials(j.company_name))}</span><span class="chip">${esc(manage ? jobStatusLabel(j.status) : j.work_style)}</span></div><p class="job-organisation">${esc(j.company_name)}</p><p class="sector-label">${esc(j.sector_name)}</p><h3><button class="profile-link" data-job="${esc(j.id)}">${esc(j.title)}</button></h3><p class="meta">⌖ ${esc(j.location)} · ${esc(j.employment_type.replaceAll("-", " "))} · ${esc(j.experience_level)} level</p><p class="job-excerpt">${esc(j.description.slice(0, 180))}${j.description.length > 180 ? "…" : ""}</p><div class="job-salary">${esc(jobSalary(j))}</div><div class="job-card-footer"><small>${j.deadline ? "Apply by " + esc(j.deadline) : "No deadline set"}</small><button class="text-button" data-job="${esc(j.id)}">View opportunity ↗</button></div>${manage ? `<div class="button-row">${["draft", "rejected"].includes(j.status) ? `<button class="btn secondary" data-edit-job="${esc(j.id)}">Edit details</button><button class="btn" data-submit-job="${esc(j.id)}">Submit for review</button>` : ""}${j.status === "published" ? `<button class="btn secondary" data-close-job="${esc(j.id)}">Close listing</button>` : ""}<button class="btn secondary" data-applicants="${esc(j.id)}">Applicants</button></div>${j.review_note ? `<p class="review-note">Review: ${esc(j.review_note)}</p>` : ""}` : ""}</article>`;
}
function bindJobLinks(root) {
  root
    .querySelectorAll("[data-job]")
    .forEach((b) => (b.onclick = () => go("job", b.dataset.job)));
}
function signInState(app, title, role) {
  app.innerHTML = `<section class="empty-state"><span>✦</span><h2>${esc(title)}</h2><p>${esc(role)}</p><button class="btn" id="career-login">Log in</button> <button class="btn secondary" id="career-register">Create an account</button></section>`;
  app.querySelector("#career-login").onclick = () => go("login");
  app.querySelector("#career-register").onclick = () => go("register");
}
async function renderJobs(app) {
  const sectors = await api("/api/sectors");
  if (current.route !== "jobs") return;
  app.innerHTML = `<section class="careers-hero"><div><p class="eyebrow">A NEW CHAPTER STARTS HERE</p><h1>Find work that fits.<br><em>Build a future that matters.</em></h1><p>Explore openings by real employers. Read the responsibilities,<br class="desktop-break"> check the requirements, and put your best foot forward.</p><div class="hero-actions"><button class="btn" id="jump-jobs">Explore opportunities ↗</button><button class="btn secondary" id="hire-people">Hiring? Post a job</button></div></div><aside class="careers-note"><span>↗</span><strong>Your next step,<br>with the details you need.</strong><p>Clear requirements. Salary currency.<br>Direct applications. A visible progress trail.</p></aside></section><section class="discovery"><div class="section-heading"><div><p class="eyebrow">OPPORTUNITIES, WITH CONTEXT</p><h2>Make your next move.</h2></div><span class="meta">Listings reviewed before publication.</span></div><form class="filter-card" id="job-search"><div class="search-row"><label class="search-field"><span>⌕</span><input aria-label="Search jobs" name="q" maxlength="150" placeholder="Job title, company, or a skill…" value="${esc(jobFilters.q)}"></label><label class="search-field"><span>⌖</span><input aria-label="Job location" name="location" maxlength="150" placeholder="City or state" value="${esc(jobFilters.location)}"></label><button class="btn">Find jobs ↗</button></div><div class="advanced-filters"><label>Sector<select name="sector"><option value="">All sectors</option>${sectors.map((s) => `<option value="${s.id}" ${String(s.id) === jobFilters.sector ? "selected" : ""}>${esc(s.name)}</option>`).join("")}</select></label><label>Work style<select name="work_style"><option value="">Any work style</option>${options(jobWorkStyles, jobFilters.work_style)}</select></label><label>Job type<select name="employment_type"><option value="">Any job type</option>${options(jobTypes, jobFilters.employment_type)}</select></label><label>Experience<select name="experience_level"><option value="">Any level</option>${options(jobExperience, jobFilters.experience_level)}</select></label></div><div class="filter-footer"><small>Never pay application fees or send identity documents to an unconfirmed employer.</small><button class="text-button" type="button" id="reset-jobs">Reset filters</button></div></form><div class="results-label" id="jobs-count" aria-live="polite"></div><div id="job-results"></div></section>`;
  app.querySelector("#jump-jobs").onclick = () =>
    app.querySelector("#job-search").scrollIntoView({ behavior: "smooth" });
  app.querySelector("#hire-people").onclick = () => go("employer");
  app.querySelector("#job-search").onsubmit = (e) => {
    e.preventDefault();
    jobFilters = {
      ...Object.fromEntries(new FormData(e.currentTarget)),
      page: 1,
    };
    load();
  };
  app.querySelector("#reset-jobs").onclick = () => {
    jobFilters = {
      q: "",
      location: "",
      work_style: "",
      employment_type: "",
      experience_level: "",
      sector: "",
      page: 1,
    };
    renderJobs(app);
  };
  let run = 0;
  async function load() {
    const id = ++run,
      box = app.querySelector("#job-results");
    box.innerHTML = '<p class="spinner">Finding opportunities…</p>';
    try {
      const qs = new URLSearchParams();
      Object.entries(jobFilters).forEach(([k, v]) => {
        if (v) qs.set(k, v);
      });
      const res = await api("/api/jobs?" + qs);
      if (id !== run || !box.isConnected || current.route !== "jobs") return;
      app.querySelector("#jobs-count").textContent =
        `${res.total} ${res.total === 1 ? "opportunity" : "opportunities"} found`;
      box.innerHTML = res.data.length
        ? `<div class="job-grid">${res.data.map((j) => jobCard(j)).join("")}</div><div class="pager"><button class="btn secondary" id="job-prev" ${res.page <= 1 ? "disabled" : ""}>← Previous</button><span class="meta">Page ${res.page} of ${Math.max(1, Math.ceil(res.total / res.limit))}</span><button class="btn secondary" id="job-next" ${res.page * res.limit >= res.total ? "disabled" : ""}>Next →</button></div>`
        : `<div class="empty-state"><span>↗</span><h3>Your next opportunity is worth looking for.</h3><p>No open jobs match these filters yet. Try another search, or create your profile while employers prepare their listings.</p><button class="btn secondary" id="job-profile">${state.loggedIn() ? "Manage my profile" : "Create my profile"}</button></div>`;
      bindJobLinks(box);
      box
        .querySelector("#job-profile")
        ?.addEventListener("click", () =>
          go(state.loggedIn() ? "profile" : "register"),
        );
      box.querySelector("#job-prev")?.addEventListener("click", () => {
        jobFilters.page--;
        load();
      });
      box.querySelector("#job-next")?.addEventListener("click", () => {
        jobFilters.page++;
        load();
      });
    } catch (e) {
      if (id !== run || !box.isConnected || current.route !== "jobs") return;
      box.innerHTML = msgHtml(e.message, "error");
    }
  }
  await load();
}
async function renderJobDetail(app) {
  const id = current.param,
    j = await api("/api/jobs/" + encodeURIComponent(id));
  if (current.route !== "job" || current.param !== id) return;
  const today = new Intl.DateTimeFormat("en-CA", {
    timeZone: "Africa/Lagos",
  }).format(new Date());
  const open = j.status === "published" && (!j.deadline || j.deadline >= today);
  app.innerHTML = `<div class="job-detail-layout"><article class="card job-detail"><button class="text-button" id="all-jobs">← All jobs</button><div class="profile-heading"><span class="company-avatar">${esc(initials(j.company_name))}</span><div><p class="eyebrow">${esc(j.company_name)}</p><h1>${esc(j.title)}</h1></div></div><div class="skills"><span class="chip">${esc(j.employment_type)}</span><span class="chip">${esc(j.work_style)}</span><span class="chip">${esc(j.experience_level)} level</span><span class="chip">${esc(j.sector_name)}</span></div><p class="meta">⌖ ${esc(j.location)} · ${esc(jobStatusLabel(j.status))}</p><section><h2>About the role</h2><p class="job-prose">${esc(j.description)}</p></section><section><h2>What you'll do</h2><p class="job-prose">${esc(j.responsibilities)}</p></section><section><h2>What you'll bring</h2><p class="job-prose">${esc(j.requirements)}</p></section>${j.benefits ? `<section><h2>Benefits & support</h2><p class="job-prose">${esc(j.benefits)}</p></section>` : ""}<section><h2>About ${esc(j.company_name)}</h2><p class="job-prose">${esc(j.company_description || "The employer has not added a company description yet.")}</p>${j.company_website ? `<a href="${esc(j.company_website)}" target="_blank" rel="noreferrer" class="text-button">Company website ↗</a>` : ""}</section></article><aside class="job-apply card"><p class="eyebrow">YOUR NEXT STEP</p><h2>Make a good introduction.</h2><div class="job-fact"><small>Salary</small><strong>${esc(jobSalary(j))}</strong></div><div class="job-fact"><small>Application deadline</small><strong>${esc(j.deadline || "No deadline set")}</strong></div><button class="btn secondary" id="share-job">Copy job link ↗</button><div id="job-application-form"></div><div id="apply-feedback" role="status"></div><p class="device-note">A reviewed listing is not an employer identity guarantee. Check company details before sharing sensitive information.</p></aside></div>`;
  app.querySelector("#all-jobs").onclick = () => go("jobs");
  app.querySelector("#share-job").onclick = () =>
    navigator.clipboard
      .writeText(location.origin + "/#job/" + j.id)
      .then(
        () =>
          (app.querySelector("#apply-feedback").innerHTML = msgHtml(
            "Job link copied.",
            "ok",
          )),
      )
      .catch(
        () =>
          (app.querySelector("#apply-feedback").textContent =
            "Copy the job link from the address bar."),
      );
  const form = app.querySelector("#job-application-form");
  if (!open) {
    form.innerHTML =
      '<p class="review-note">This job is not accepting applications.</p>';
    return;
  }
  if (!state.loggedIn()) {
    form.innerHTML =
      '<p class="meta">Create a job-seeker account to apply and track your progress.</p><button class="btn" id="apply-login">Log in to apply</button>';
    form.querySelector("button").onclick = () => go("login");
    return;
  }
  if (state.role !== "talent") {
    form.innerHTML =
      '<p class="meta">Applications are available to job-seeker accounts. Employers manage their hiring in Employer hub.</p>';
    return;
  }
  const mine = await api("/api/me/applications");
  if (current.route !== "job" || current.param !== id) return;
  const existing = mine.applications.find((a) => a.job_id === j.id);
  if (existing) {
    form.innerHTML = `<p class="review-note">You applied for this job. Status: <strong>${esc(existing.status)}</strong>.</p><button class="btn" id="track-job">View my applications</button>`;
    form.querySelector("button").onclick = () => go("applications");
    return;
  }
  form.innerHTML = `<form id="apply-job"><label>Cover letter<textarea name="cover_letter" required minlength="20" maxlength="5000" placeholder="Explain why you're a good fit for this role…"></textarea></label><label>Portfolio or CV link (optional)<input name="portfolio_url" type="url" maxlength="500" placeholder="https://…"></label><label class="consent-row"><input type="checkbox" name="consent" required>I agree to share my profile, email, profile phone number, cover letter and link with this employer.</label><button class="btn" type="submit">Send application ↗</button></form>`;
  form.querySelector("form").onsubmit = async (e) => {
    e.preventDefault();
    const button = e.currentTarget.querySelector("button");
    button.disabled = true;
    const fd = new FormData(e.currentTarget);
    try {
      await api("/api/jobs/" + j.id + "/applications", {
        method: "POST",
        body: JSON.stringify({
          cover_letter: fd.get("cover_letter"),
          portfolio_url: fd.get("portfolio_url"),
          consent: fd.get("consent") === "on",
        }),
      });
      await renderJobDetail(app);
    } catch (e) {
      app.querySelector("#apply-feedback").innerHTML = msgHtml(
        e.message,
        "error",
      );
      button.disabled = false;
    }
  };
}
async function renderApplications(app) {
  if (!state.loggedIn() || state.role !== "talent") {
    signInState(
      app,
      "Keep your next steps together.",
      "Sign in as a job seeker to track your applications.",
    );
    return;
  }
  const res = await api("/api/me/applications");
  if (current.route !== "applications") return;
  app.innerHTML = `<div class="section-heading"><div><p class="eyebrow">EVERY INTRODUCTION, ONE PLACE</p><h1>My applications.</h1><p class="meta">Follow your progress from application to offer.</p></div><button class="btn secondary" id="find-more-jobs">Find more jobs ↗</button></div><div class="application-list">${res.applications.map((a) => `<article class="card application-card"><div><span class="chip application-status ${esc(a.status)}">${esc(a.status)}</span><h2>${esc(a.job_title)}</h2><p class="meta">${esc(a.company_name)} · Applied ${new Date(a.created_at).toLocaleDateString()}</p><p class="job-prose">${esc(a.cover_letter)}</p></div><div class="button-row"><button class="btn secondary" data-job="${esc(a.job_id)}">View job</button>${!["rejected", "withdrawn"].includes(a.status) ? `<button class="text-button" data-withdraw="${esc(a.id)}">Withdraw application</button>` : ""}</div></article>`).join("") || '<div class="empty-state"><span>↗</span><h3>Your next chapter is waiting.</h3><p>Find an opening and send a thoughtful introduction. Your applications will appear here.</p></div>'}</div>`;
  app.querySelector("#find-more-jobs").onclick = () => go("jobs");
  bindJobLinks(app);
  app.querySelectorAll("[data-withdraw]").forEach(
    (b) =>
      (b.onclick = async () => {
        if (
          !confirm(
            "Withdraw this application? You cannot apply to this job again.",
          )
        )
          return;
        try {
          await api("/api/me/applications/" + b.dataset.withdraw, {
            method: "PATCH",
            body: JSON.stringify({ status: "withdrawn" }),
          });
          renderApplications(app);
        } catch (e) {
          alert(e.message);
        }
      }),
  );
}
async function renderEmployer(app) {
  if (!state.loggedIn() || !["client", "admin"].includes(state.role)) {
    app.innerHTML = `<section class="employer-entry"><p class="eyebrow">FOR EMPLOYERS & ORGANISATIONS</p><h1>Post a job.<br><em>Find your next great teammate.</em></h1><p>Add your organisation's name and profile, describe the role and requirements, and manage applications in one place.</p><div class="employer-entry-steps"><article><strong>01</strong><h2>Register your organisation</h2><p>Create an employer account and add your organisation name, website, location and description.</p></article><article><strong>02</strong><h2>Post your vacancy</h2><p>Fill in job details, duties, required skills, salary, location and the application deadline.</p></article><article><strong>03</strong><h2>Meet your applicants</h2><p>Submit for review, publish your opportunity and manage applicants through the hiring stages.</p></article></div><div class="hero-actions"><button class="btn" id="register-employer">Register as an employer ↗</button><button class="btn secondary" id="employer-login">Employer / admin sign in</button></div></section>`;
    app.querySelector("#register-employer").onclick = () =>
      go("register", "employer");
    app.querySelector("#employer-login").onclick = () => go("login");
    return;
  }
  const [company, jobs] = await Promise.all([
    api("/api/employer/profile"),
    api("/api/employer/jobs?page=" + employerPage),
  ]);
  if (current.route !== "employer") return;
  const p = company.profile || {};
  app.innerHTML = `<div class="section-heading"><div><p class="eyebrow">BUILD YOUR TEAM, THOUGHTFULLY</p><h1>Your employer hub.</h1><p class="meta">Company details, clear opportunities, and the people who could bring them to life.</p></div><button class="btn" id="new-job">＋ Create a job</button></div><section class="card company-form"><h2>Register your organisation.</h2><p class="meta">These details appear on your job listings. Use your business's public website and general location.</p><form id="company-profile"><div class="row"><div><label>Organisation / company name<input name="company_name" required minlength="2" maxlength="120" value="${esc(p.company_name)}"></label></div><div><label>Organisation website (optional)<input name="website" type="url" maxlength="500" placeholder="https://…" value="${esc(p.website)}"></label></div></div><label>Organisation location<input name="location" maxlength="150" value="${esc(p.location)}" placeholder="City, state or remote"></label><label>About your organisation<textarea name="description" maxlength="2000" placeholder="What does your company do, and what makes your team a good place to work?">${esc(p.description)}</textarea></label><button class="btn secondary">Save company profile</button><div id="company-message"></div></form></section><div class="section-heading"><div><p class="eyebrow">YOUR HIRING PIPELINE</p><h2>Your job listings.</h2></div><span class="meta">${jobs.total} total · Draft → review → published</span></div><div class="job-grid">${jobs.data.map((j) => jobCard(j, true)).join("") || '<div class="empty-state"><h3>Give your next teammate a clear starting point.</h3><p>Save your company profile, create a job, and submit it for administrator review.</p></div>'}</div><div class="pager"><button class="btn secondary" id="employer-prev" ${jobs.page <= 1 ? "disabled" : ""}>← Previous</button><span class="meta">Page ${jobs.page} of ${Math.max(1, Math.ceil(jobs.total / jobs.limit))}</span><button class="btn secondary" id="employer-next" ${jobs.page * jobs.limit >= jobs.total ? "disabled" : ""}>Next →</button></div>`;
  app.querySelector("#employer-prev").onclick = () => {
    employerPage--;
    renderEmployer(app);
  };
  app.querySelector("#employer-next").onclick = () => {
    employerPage++;
    renderEmployer(app);
  };
  app.querySelector("#new-job").onclick = () => go("job-edit");
  app.querySelector("#company-profile").onsubmit = async (e) => {
    e.preventDefault();
    const b = e.currentTarget.querySelector("button");
    b.disabled = true;
    try {
      await api("/api/employer/profile", {
        method: "PUT",
        body: JSON.stringify(Object.fromEntries(new FormData(e.currentTarget))),
      });
      app.querySelector("#company-message").innerHTML = msgHtml(
        "Company profile saved. You can create a job now.",
        "ok",
      );
    } catch (e) {
      app.querySelector("#company-message").innerHTML = msgHtml(
        e.message,
        "error",
      );
    } finally {
      b.disabled = false;
    }
  };
  bindJobLinks(app);
  app
    .querySelectorAll("[data-edit-job]")
    .forEach((b) => (b.onclick = () => go("job-edit", b.dataset.editJob)));
  app
    .querySelectorAll("[data-applicants]")
    .forEach((b) => (b.onclick = () => go("applicants", b.dataset.applicants)));
  for (const [selector, status] of [
    ["[data-submit-job]", "pending"],
    ["[data-close-job]", "closed"],
  ])
    app.querySelectorAll(selector).forEach(
      (b) =>
        (b.onclick = async () => {
          if (
            status === "closed" &&
            !confirm("Close this listing? New applications will stop.")
          )
            return;
          b.disabled = true;
          try {
            await api(
              "/api/employer/jobs/" +
                (b.dataset.submitJob || b.dataset.closeJob),
              { method: "PATCH", body: JSON.stringify({ status }) },
            );
            renderEmployer(app);
          } catch (e) {
            alert(e.message);
            b.disabled = false;
          }
        }),
    );
}
async function renderJobEditor(app) {
  if (!state.loggedIn() || !["client", "admin"].includes(state.role)) {
    signInState(
      app,
      "Create a clear opportunity.",
      "Sign in as an employer to post jobs.",
    );
    return;
  }
  const id = current.param,
    [sectors, company] = await Promise.all([
      api("/api/sectors"),
      api("/api/employer/profile"),
    ]);
  if (!company.profile) {
    go("employer");
    return;
  }
  const j = id
    ? await api("/api/jobs/" + id)
    : {
        work_style: "onsite",
        employment_type: "full-time",
        experience_level: "any",
        salary_currency: "NGN",
        salary_period: "monthly",
      };
  if (current.route !== "job-edit" || current.param !== id) return;
  app.innerHTML = `<div class="section-heading"><div><p class="eyebrow">THE DETAILS MAKE THE DIFFERENCE</p><h1>${id ? "Refine your opportunity." : "A great role starts with clarity."}</h1><p class="meta">Save a draft, check the details, then submit it for review in Employer hub.</p></div><button class="btn secondary" id="editor-back">← Employer hub</button></div><form class="card job-editor" id="job-editor"><div class="posting-organisation"><small>Posting for your organisation</small><strong>${esc(company.profile.company_name)}</strong><p>Organisation details appear on every published job.</p></div><h2>Role & context</h2><label>Job title<input name="title" required minlength="3" maxlength="140" value="${esc(j.title)}" placeholder="e.g. Frontend Developer"></label><div class="row"><div><label>Sector<select name="sector_id" required>${sectors.map((s) => `<option value="${s.id}" ${s.id === j.sector_id ? "selected" : ""}>${esc(s.name)}</option>`).join("")}</select></label></div><div><label>Location<input name="location" required minlength="2" maxlength="150" value="${esc(j.location || company.profile.location)}" placeholder="City, state or remote"></label></div></div><div class="row"><div><label>Work style<select name="work_style">${options(jobWorkStyles, j.work_style)}</select></label></div><div><label>Employment type<select name="employment_type">${options(jobTypes, j.employment_type)}</select></label></div><div><label>Experience level<select name="experience_level">${options(jobExperience, j.experience_level)}</select></label></div></div><label>About the role<textarea name="description" required minlength="30" maxlength="8000" placeholder="What is this role for? What impact will the person have?">${esc(j.description)}</textarea></label><label>Responsibilities<textarea name="responsibilities" required minlength="10" maxlength="5000" placeholder="Describe the work and day-to-day responsibilities.">${esc(j.responsibilities)}</textarea></label><label>Requirements<textarea name="requirements" required minlength="10" maxlength="5000" placeholder="List required skills, experience and qualifications. Separate essentials from nice-to-haves.">${esc(j.requirements)}</textarea></label><label>Benefits & support (optional)<textarea name="benefits" maxlength="3000">${esc(j.benefits)}</textarea></label><h2>Pay & application timeline</h2><p class="meta">Salary is optional. If supplied, specify the currency and pay period clearly.</p><div class="row"><div><label>Minimum salary<input name="salary_min" type="number" min="0" max="9999999999.99" step="0.01" value="${j.salary_min ?? ""}"></label></div><div><label>Maximum salary<input name="salary_max" type="number" min="0" max="9999999999.99" step="0.01" value="${j.salary_max ?? ""}"></label></div><div><label>Currency<select name="salary_currency">${options(jobCurrencies, j.salary_currency)}</select></label></div><div><label>Pay period<select name="salary_period">${options(["hourly", "monthly", "yearly", "project"], j.salary_period)}</select></label></div></div><label>Application deadline (optional)<input name="deadline" type="date" value="${esc(j.deadline)}" min="${new Intl.DateTimeFormat("en-CA", { timeZone: "Africa/Lagos" }).format(new Date())}"></label><div id="job-editor-message"></div><button class="btn">Save job draft ↗</button></form>`;
  app.querySelector("#editor-back").onclick = () => go("employer");
  app.querySelector("form").onsubmit = async (e) => {
    e.preventDefault();
    const button = e.currentTarget.querySelector("button");
    button.disabled = true;
    const data = Object.fromEntries(new FormData(e.currentTarget));
    data.sector_id = Number(data.sector_id);
    data.salary_min = data.salary_min === "" ? null : Number(data.salary_min);
    data.salary_max = data.salary_max === "" ? null : Number(data.salary_max);
    try {
      await api("/api/employer/jobs" + (id ? "/" + id : ""), {
        method: id ? "PUT" : "POST",
        body: JSON.stringify(data),
      });
      go("employer");
    } catch (e) {
      app.querySelector("#job-editor-message").innerHTML = msgHtml(
        e.message,
        "error",
      );
      button.disabled = false;
    }
  };
}
async function renderApplicants(app) {
  if (!state.loggedIn() || !["client", "admin"].includes(state.role)) {
    signInState(
      app,
      "Keep your hiring in view.",
      "Sign in as the employer managing this job.",
    );
    return;
  }
  const id = current.param,
    [job, res] = await Promise.all([
      api("/api/jobs/" + id),
      api("/api/employer/jobs/" + id + "/applications"),
    ]);
  if (current.route !== "applicants" || current.param !== id) return;
  app.innerHTML = `<div class="section-heading"><div><p class="eyebrow">THOUGHTFUL INTRODUCTIONS</p><h1>${esc(job.title)}</h1><p class="meta">${res.applications.length} applicants · ${esc(job.company_name)}</p></div><button class="btn secondary" id="applicants-back">← Employer hub</button></div><p class="device-note">Applicants agreed to share their contact details with you for this role. Respect their privacy and use this information only for hiring.</p><div class="application-list">${res.applications.map((a) => `<article class="card application-card"><span class="chip application-status ${esc(a.status)}">${esc(a.status)}</span><h2>${esc(a.applicant_name)}</h2><p class="meta">Applied ${new Date(a.created_at).toLocaleDateString()}</p><p class="job-prose">${esc(a.cover_letter)}</p>${a.status !== "withdrawn" ? `<div class="contact-details"><strong>Contact shared for this application</strong><p>${esc(a.email)}</p>${a.phone ? `<p>${esc(a.phone)}</p>` : ""}</div>${a.portfolio_url ? `<a class="text-button" href="${esc(a.portfolio_url)}" target="_blank" rel="noreferrer">Portfolio / CV link ↗</a>` : ""}` : '<p class="meta">This applicant withdrew. Contact details are no longer available.</p>'}<div class="button-row"><button class="btn secondary" data-profile="${esc(a.applicant_id)}">View public profile</button>${({ applied: ["shortlisted", "interview", "rejected"], shortlisted: ["interview", "offered", "rejected"], interview: ["offered", "rejected"] }[a.status] || []).map((s) => `<button class="btn ${s === "rejected" ? "secondary" : ""}" data-application="${esc(a.id)}" data-stage="${s}">Mark ${s}</button>`).join("")}</div></article>`).join("") || '<div class="empty-state"><span>♡</span><h3>Your future teammate may be on their way.</h3><p>Applications appear here after your listing is reviewed and published.</p></div>'}</div>`;
  app.querySelector("#applicants-back").onclick = () => go("employer");
  bindCards(app);
  app.querySelectorAll("[data-application]").forEach(
    (b) =>
      (b.onclick = async () => {
        b.disabled = true;
        try {
          await api("/api/me/applications/" + b.dataset.application, {
            method: "PATCH",
            body: JSON.stringify({ status: b.dataset.stage }),
          });
          renderApplicants(app);
        } catch (e) {
          alert(e.message);
          b.disabled = false;
        }
      }),
  );
}
async function renderAdmin(app) {
  if (!state.loggedIn() || state.role !== "admin") {
    signInState(
      app,
      "Administrator workspace.",
      "Sign in with your administrator account to review jobs and manage the platform.",
    );
    return;
  }
  const [overview, jobs, users] = await Promise.all([
    api("/api/admin/dashboard"),
    api("/api/admin/jobs"),
    api("/api/admin/users"),
  ]);
  if (current.route !== "admin") return;
  app.innerHTML = `<div class="section-heading"><div><p class="eyebrow">CLEAR OPPORTUNITIES. CAREFUL REVIEW.</p><h1>Your admin workspace.</h1><p class="meta">Review job details before publication and manage account access.</p></div><button class="btn secondary" id="refresh-admin">Refresh dashboard</button></div><div class="admin-stats">${[
    ["users", "Active members"],
    ["employers", "Employer profiles"],
    ["pending_jobs", "Jobs awaiting review"],
    ["published_jobs", "Published jobs"],
    ["applications", "Applications"],
    ["open_support", "Open support messages"],
  ]
    .map(
      ([key, label]) =>
        `<article><span>${label}</span><strong>${overview.counts[key]}</strong></article>`,
    )
    .join(
      "",
    )}</div><div class="section-heading"><div><h2>Review job listings.</h2><p class="meta">Confirm the role, requirements, salary and company context. Publication is not identity verification.</p></div><label>Queue<select id="admin-job-status">${options(["pending", "published", "rejected", "closed"], "pending")}</select></label></div><div id="admin-job-queue"></div><div class="section-heading"><div><h2>Member access.</h2><p class="meta">Suspending an account revokes its sessions and hides its public listings.</p></div></div><div class="table-scroll"><table><caption>Recent members. Passwords and private contact details are not shown.</caption><thead><tr><th scope="col">Member</th><th scope="col">Role</th><th scope="col">Access</th><th scope="col">Manage</th></tr></thead><tbody>${users.users.map((u) => `<tr><td>${esc(u.name)}</td><td>${esc(u.role === "client" ? "employer" : u.role)}</td><td>${u.active ? "Active" : "Inactive / suspended"}</td><td>${u.role === "admin" ? "Managed on server" : u.deactivated && !u.suspended ? "Account deactivated" : `<button class="text-button" data-user="${esc(u.id)}" data-enable="${u.suspended}">${u.suspended ? "Restore access" : "Suspend"}</button>`}</td></tr>`).join("")}</tbody></table></div>`;
  let queuePage = 1;
  const queue = app.querySelector("#admin-job-queue");
  function showQueue(data) {
    queue.innerHTML =
      data.data
        .map(
          (j) =>
            `<article class="card admin-job"><div class="heading-row"><div><span class="chip">${esc(jobStatusLabel(j.status))}</span><h2>${esc(j.title)}</h2><p class="meta">${esc(j.company_name)} · ${esc(j.location)} · ${esc(jobSalary(j))}</p></div><button class="btn secondary" data-job="${esc(j.id)}">Read full listing</button></div><p class="job-prose"><strong>Requirements:</strong> ${esc(j.requirements)}</p><form data-review="${esc(j.id)}"><label>Review note<textarea name="note" required minlength="10" maxlength="1200" placeholder="Explain your decision or the changes the employer should make."></textarea></label><div class="button-row">${j.status === "pending" ? '<button class="btn" name="status" value="published">Approve & publish</button><button class="btn secondary" name="status" value="rejected">Request changes</button>' : j.status === "published" ? '<button class="btn secondary" name="status" value="closed">Close listing</button>' : ""}</div><div class="review-feedback"></div></form>${j.review_note ? `<p class="review-note">Previous review: ${esc(j.review_note)}</p>` : ""}</article>`,
        )
        .join("") ||
      '<div class="empty-state"><span>✓</span><h3>Nothing in this queue.</h3><p>New job submissions will appear here for your review.</p></div>';
    queue.insertAdjacentHTML(
      "beforeend",
      `<div class="pager"><button class="btn secondary" id="queue-prev" ${data.page <= 1 ? "disabled" : ""}>← Previous</button><span class="meta">Page ${data.page} of ${Math.max(1, Math.ceil(data.total / data.limit))} · ${data.total} listings</span><button class="btn secondary" id="queue-next" ${data.page * data.limit >= data.total ? "disabled" : ""}>Next →</button></div>`,
    );
    queue.querySelector("#queue-prev").onclick = () => {
      queuePage--;
      reloadQueue();
    };
    queue.querySelector("#queue-next").onclick = () => {
      queuePage++;
      reloadQueue();
    };
    bindJobLinks(queue);
    queue.querySelectorAll("[data-review]").forEach(
      (form) =>
        (form.onsubmit = async (e) => {
          e.preventDefault();
          const status = e.submitter.value;
          try {
            await api("/api/admin/jobs/" + form.dataset.review, {
              method: "PATCH",
              body: JSON.stringify({
                status,
                note: new FormData(form).get("note"),
              }),
            });
            await reloadQueue();
          } catch (e) {
            form.querySelector(".review-feedback").innerHTML = msgHtml(
              e.message,
              "error",
            );
          }
        }),
    );
  }
  async function reloadQueue() {
    const status = app.querySelector("#admin-job-status").value;
    try {
      showQueue(
        await api("/api/admin/jobs?status=" + status + "&page=" + queuePage),
      );
    } catch (e) {
      queue.innerHTML = msgHtml(e.message, "error");
    }
  }
  showQueue(jobs);
  app.querySelector("#admin-job-status").onchange = () => {
    queuePage = 1;
    reloadQueue();
  };
  app.querySelector("#refresh-admin").onclick = () => renderAdmin(app);
  app.querySelectorAll("[data-user]").forEach(
    (b) =>
      (b.onclick = async () => {
        const active = b.dataset.enable === "true";
        if (
          !confirm(
            (active ? "Restore access for" : "Suspend") + " this member?",
          )
        )
          return;
        try {
          await api("/api/admin/users/" + b.dataset.user, {
            method: "PATCH",
            body: JSON.stringify({ active }),
          });
          renderAdmin(app);
        } catch (e) {
          alert(e.message);
        }
      }),
  );
}

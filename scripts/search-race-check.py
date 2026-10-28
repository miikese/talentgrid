#!/usr/bin/env python3
"""Deterministic search regressions with local assets and intercepted API replies.

Requires Python Playwright; no server, database or saved account data is used.
Set CHROME_PATH to use an installed Chromium browser.
"""
import os
from pathlib import Path
from urllib.parse import parse_qs, urlparse

from playwright.sync_api import expect, sync_playwright

web = Path(__file__).resolve().parents[1] / "web"


def talent(name):
    return {"data": [{"id": "00000000-0000-0000-0000-000000000001",
                      "full_name": name, "skills": [], "availability": "open"}],
            "total": 1, "page": 1, "limit": 20}


with sync_playwright() as p:
    options = {"headless": True, "args": ["--no-sandbox", "--disable-gpu"]}
    if os.environ.get("CHROME_PATH"):
        options["executable_path"] = os.environ["CHROME_PATH"]
    browser = p.chromium.launch(**options)
    page = browser.new_page(service_workers="block")
    errors, pending = [], {}
    page.on("pageerror", lambda error: errors.append(str(error)))

    def handle(route):
        url = urlparse(route.request.url)
        query = parse_qs(url.query).get("q", [""])[0]
        if url.path in ("/api/talent", "/api/jobs"):
            if query.startswith("hold-"):
                pending[query] = route
                return
            data = talent("Current QA result") if url.path.endswith("talent") else {"data": [], "total": 7, "page": 1, "limit": 20}
            route.fulfill(json=data)
        elif url.path == "/api/sectors":
            route.fulfill(json=[])
        elif url.path.startswith("/api/"):
            route.fulfill(status=404, json={"error": "Unexpected QA request"})
        else:
            path = web / (url.path.lstrip("/") or "index.html")
            if path.is_file() and path.parent == web:
                route.fulfill(path=str(path))
            else:
                route.fulfill(status=404, body="Not found")

    page.route("http://talentgrid.test/**", handle)
    page.goto("http://talentgrid.test/")
    expect(page.locator("#results")).to_have_attribute("aria-busy", "false")

    def search(query):
        page.get_by_label("Search talent", exact=True).fill(query)
        page.get_by_role("button", name="Search talent", exact=False).click()

    # An older success must not replace the current search.
    search("hold-old-success")
    search("current")
    expect(page.get_by_role("button", name="Current QA result", exact=True)).to_be_visible()
    pending.pop("hold-old-success").fulfill(json=talent("Outdated QA result"))
    page.wait_for_timeout(100)
    expect(page.get_by_role("button", name="Current QA result", exact=True)).to_be_visible()
    expect(page.get_by_text("Outdated QA result", exact=True)).to_have_count(0)

    # An older failure must not replace a successful newer response.
    search("hold-old-error")
    search("current")
    expect(page.locator("#results")).to_have_attribute("aria-busy", "false")
    pending.pop("hold-old-error").fulfill(status=500, json={"error": "Outdated QA failure"})
    page.wait_for_timeout(100)
    expect(page.get_by_text("Outdated QA failure", exact=True)).to_have_count(0)
    expect(page.get_by_role("button", name="Current QA result", exact=True)).to_be_visible()

    # An older completion must not dismiss a newer request's loading state.
    search("hold-busy-old")
    search("hold-busy-new")
    pending.pop("hold-busy-old").fulfill(json=talent("Outdated busy result"))
    page.wait_for_timeout(100)
    expect(page.locator("#results")).to_have_attribute("aria-busy", "true")
    pending.pop("hold-busy-new").fulfill(json=talent("Current QA result"))
    expect(page.locator("#results")).to_have_attribute("aria-busy", "false")

    # Reset replaces the job results DOM; its old request cannot change the new count.
    page.get_by_role("button", name="Find Jobs", exact=True).click()
    expect(page.locator("#jobs-count")).to_have_text("7 opportunities found")
    page.get_by_label("Search jobs", exact=True).fill("hold-jobs")
    page.get_by_role("button", name="Find jobs", exact=False).filter(has_text="↗").click()
    page.get_by_role("button", name="Reset filters", exact=True).click()
    expect(page.get_by_label("Search jobs", exact=True)).to_have_value("")
    expect(page.locator("#jobs-count")).to_have_text("7 opportunities found")
    pending.pop("hold-jobs").fulfill(json={"data": [], "total": 99, "page": 1, "limit": 20})
    page.wait_for_timeout(100)
    expect(page.locator("#jobs-count")).to_have_text("7 opportunities found")
    assert not errors, errors
    assert not pending, pending
    browser.close()
print("PASS: talent search ignores old success/error/loading; reset jobs ignores detached responses.")

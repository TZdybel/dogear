// Going back. Android's back button goes through the history of the browser, so the
// history has to look like the way into Dogear: cookbook → recipe → shopping list. Left
// alone, it has each page that was ever open, also the ones that people have left.
//
// This runs before anything is drawn. app.js and every link use "trail.go".
"use strict";

// biome-ignore lint/correctness/noUnusedVariables: app.js uses it
const trail = (() => {
  const KEY = "dogear.trail"; // the addresses of this tab's history, and which one is open
  const NEXT = "dogear.next"; // what to open in place of an earlier page, once it is there
  const REPLACED = "dogear.replaced"; // the next page takes the place of this one
  const SENT = "dogear.sent"; // where a form was sent, and the next page is the answer
  const CHANGED = "dogear.changed"; // when something was last saved
  const box = {
    get(key) { try { return JSON.parse(sessionStorage.getItem(key)); } catch { return null; } },
    set(key, value) { try { sessionStorage.setItem(key, JSON.stringify(value)); return true; } catch { return false; } },
    take(key) { const value = box.get(key); try { sessionStorage.removeItem(key); } catch { /* ignored */ } return value; },
  };
  const self = { leaving: false, go: (to) => location.assign(to), changed: () => box.set(CHANGED, Date.now()) };
  // Without storage the history stays as the browser makes it.
  if (!box.set(REPLACED + ".test", 1)) return self;
  box.take(REPLACED + ".test");

  // ---- Which page can be under which ----

  const path = (address) => address.replace(/[?#].*/s, "");
  const whole = (url) => url.pathname + url.search;

  function under(page) {
    const recipe = page.match(/^\/recipes\/\d+(?=\/|$)/)?.[0];
    if (recipe) return [...(page === recipe ? [] : [recipe]), "/review", "/trash", "/"];
    if (/^\/review\/./.test(page)) return ["/review", "/"];
    if (page === "/photos" || page === "/recipes/new") return ["/add", "/"];
    return page === "/" ? [] : ["/"];
  }

  // Where in the history a page belongs, counting only what is before "end". An entry
  // without an address is a page that only said what went wrong.
  function spot(page, end) {
    for (let n = end - 1; n >= 0; n--) {
      const other = path(places[n] ?? "");
      if (other === page) return n;
      if (under(page).includes(other)) return n + 1;
    }
    return 0;
  }

  // ---- Where this page is ----

  let places = [], at = 0;
  const api = window.navigation;
  const { responseStatus: status, redirectCount } = performance.getEntriesByType("navigation")[0] ?? {};
  // The browser's own number of this page. Safari, which doesn't tell the status, counts
  // wrongly after a redirect.
  const entry = (status && api?.currentEntry?.index) ?? -1;
  // Someone may have stayed after all, because of an upload.
  if (Date.now() - box.get(NEXT)?.time > 30_000) box.take(NEXT);
  const replaced = box.take(REPLACED), sent = box.take(SENT), known = box.get(CHANGED);
  const type = api?.activation?.navigationType ?? (replaced ? "replace" : "push");
  // A form that was saved always leads on to another address.
  let failed = status >= 400 || sent === whole(location);

  function note() {
    places[at] = failed ? "" : whole(location);
    box.set(KEY, { places, at, entry });
  }
  // htmx writes its own state if "htmx" is not in it, and then the number would be lost.
  function stamp() { history.replaceState({ ...history.state, htmx: true, trail: at }, ""); }

  // Returns whether this page is a new one in the history.
  function find() {
    const last = box.get(KEY) ?? { places: [], at: -1, entry: -1 }, mark = history.state?.trail;
    places = last.places;
    if (Number.isInteger(mark)) { // back, forward or loaded again
      at = mark;
      failed ||= places[at] === "";
      return false;
    }
    // A redirect on the way back takes the number away, such as from a draft that was saved.
    const next = box.get(NEXT);
    if (next || type === "traverse") {
      at = next?.at ?? Math.max(last.at + (entry - last.entry || -1), 0);
      return false;
    }
    // Another website may be in between, or this is a new tab. What Android shares has no
    // referrer either, but there the browser knows that the pages before are ours.
    const ours = document.referrer.startsWith(location.origin + "/") || entry > last.at;
    // The browser may have put a page of its own in between, such as "You are offline".
    at = type === "replace" ? Math.max(last.at, 0) : last.at + Math.max(entry - last.entry, 1);
    if (history.length === 1 || last.at < 0 || !ours || (status && api && entry < at)) { places = []; at = 0; }
    else if (at > last.at) places.length = at; // the browser forgets what was ahead
    return type === "push";
  }

  // ---- Moving ----

  function replace(url) {
    if (url.hash && whole(url) === whole(location)) { // would only scroll
      history.replaceState(history.state, "", url);
      location.reload();
      return;
    }
    box.set(REPLACED, true);
    location.replace(url);
  }

  function move(to, end) {
    const url = new URL(to, location.href), n = spot(url.pathname, end);
    box.take(NEXT);
    box.take(SENT); // app.js has read the answer
    if (n > at) { location.assign(url); return; }
    if (n === at) { replace(url); return; }
    if (places[n] !== whole(url) || url.hash) box.set(NEXT, { at: n, to: url.href, time: Date.now() });
    history.go(n - at);
  }

  // Comes back to a page only to put another one in its place. Returns whether it does.
  function pass(shown) {
    const next = box.take(NEXT);
    if (next?.at !== at) return false;
    const url = new URL(next.to);
    if (!shown && whole(url) === whole(location)) { // nothing is running yet, so the address is enough
      history.replaceState(history.state, "", url);
      return false;
    }
    leave();
    replace(url);
    return true;
  }

  // This page is only on the way to another one. It keeps its colour, so that nothing
  // flashes. If the way is blocked, it opens as usual after all.
  function leave() {
    self.leaving = true;
    document.documentElement.style.visibility = "hidden";
    setTimeout(() => location.reload(), 5000);
  }

  self.go = (to) => move(to, at + 1);
  const fresh = find();
  // After a form. What was shared into an open Dogear is known only by its redirect, and a
  // changed shopping list, to which htmx leads, only by its address.
  const answer = fresh && !failed && (sent || redirectCount > 0 || new URLSearchParams(location.search).has("changed"));
  stamp();
  note();
  if (!pass(false) && answer && spot(location.pathname, at) < at) {
    leave();
    move(location.href, at);
  }

  window.addEventListener("pagehide", note);
  window.addEventListener("pageshow", (e) => {
    if (!e.persisted) return;
    places = box.get(KEY)?.places ?? places;
    note();
    // Else it may show what was there before, or it never started.
    if (!pass(true) && (self.leaving || box.get(CHANGED) !== known)) location.reload();
  });
  document.addEventListener("htmx:after:history:replace", stamp);
  document.addEventListener("submit", (e) => {
    const form = e.target;
    if (form.method === "post") {
      self.changed();
      box.take(NEXT);
      if (!e.defaultPrevented) box.set(SENT, whole(new URL(form.action))); // else htmx sends it
      return;
    }
    if (e.defaultPrevented || form.hasAttribute("hx-get")) return;
    e.preventDefault();
    self.go(path(form.action) + "?" + new URLSearchParams(new FormData(form)));
  });
  document.addEventListener("click", (e) => {
    const link = e.target.closest?.("a[href]");
    if (self.leaving) e.preventDefault();
    if (!link || e.defaultPrevented || e.button || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    if (link.origin !== location.origin || link.target || link.hasAttribute("download") || link.hasAttribute("hx-get")) return;
    e.preventDefault();
    // The arrow does what Android's button does, wherever people came from.
    if ("back" in link.dataset && at && under(location.pathname).includes(path(places[at - 1] ?? ""))) history.back();
    else self.go(link.href);
  });
  return self;
})();

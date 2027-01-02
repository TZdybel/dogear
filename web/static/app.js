// Dogear's own behaviour, next to htmx. The strict Content-Security-Policy
// allows no inline scripts, so everything lives here.
"use strict";

const $ = (selector, root = document) => root.querySelector(selector);
const $$ = (selector, root = document) => [...root.querySelectorAll(selector)];

// Storage can be blocked or full; nothing here depends on it.
const store = {
  get(area, key) { try { return area.getItem(key); } catch { return null; } },
  set(area, key, value) { try { area.setItem(key, value); } catch { /* ignored */ } },
  remove(area, key) { try { area.removeItem(key); } catch { /* ignored */ } },
};

let toastTimer;
function toast(text) {
  const box = $("#toast");
  if (!box) return;
  box.textContent = text;
  box.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => { box.hidden = true; }, Math.max(6000, 80 * text.length)); // time to read it
}

// Tell the person when a request failed. The list of links refreshes
// itself every few seconds, so it stays silent.
document.addEventListener("htmx:error", (e) => {
  if (!e.target.closest?.("#links")) toast(document.body.dataset.offline);
});
document.addEventListener("htmx:response:error", (e) => {
  if (!e.target.closest?.("#links")) toast(document.body.dataset.error);
});

// Keep the screen on (Screen Wake Lock API) for as long as anything needs it: the
// switch on a recipe page, cooking mode or a timer. The browser releases the lock
// whenever the page is hidden, so it is requested again when the page becomes visible.
const awake = { reasons: new Set(), lock: null, asking: null, changed() { /* cooking mode sets it */ } };

// Returns whether the screen stays on, or nothing while the page is hidden.
async function holdScreen() {
  if (!("wakeLock" in navigator)) { awake.changed(); return false; }
  if (awake.reasons.size && !awake.lock && document.visibilityState !== "visible") return;
  if (awake.reasons.size && !awake.lock) {
    awake.asking ??= navigator.wakeLock.request("screen").then((lock) => {
      awake.lock = lock;
      lock.addEventListener("release", () => {
        if (awake.lock === lock) awake.lock = null;
        awake.changed();
      });
    }).catch((err) => console.warn("Dogear: could not keep the screen on", err)).finally(() => { awake.asking = null; });
    await awake.asking;
  }
  if (!awake.reasons.size) { // also if it was given up in the meantime
    const held = awake.lock;
    awake.lock = null;
    await held?.release();
  }
  awake.changed();
  return !!awake.lock;
}

function keepAwake(reason, on) {
  if (on) awake.reasons.add(reason);
  else awake.reasons.delete(reason);
  return holdScreen();
}

// The switch on a recipe page. The choice is remembered per device.
function setUpWakeLock() {
  document.addEventListener("visibilitychange", holdScreen);
  const box = $("#wake");
  if (!box || !("wakeLock" in navigator)) return; // the switch stays hidden

  const KEY = "dogear.keepScreenOn";
  async function follow() {
    if (await keepAwake("switch", box.checked) === false && box.checked) {
      box.checked = false;
      keepAwake("switch", false);
    }
  }
  $("#wake-row").hidden = false;
  box.addEventListener("change", () => {
    store.set(localStorage, KEY, box.checked ? "1" : "0");
    follow();
  });
  if (store.get(localStorage, KEY) === "1") {
    box.checked = true;
    follow();
  }
}

// The timers of this phone. What is stored is when each one ends, so a phone that was
// asleep shows the right time again. No browser lets a page ring while the phone sleeps
// or shows another app, so cooking mode keeps the screen on.
function setUpTimers() {
  const KEY = "dogear.timers", MINUTE = 60_000;
  const LOUD = 5 * MINUTE; // how long one rings if nobody stops it
  const KEPT = 720 * MINUTE; // after that nobody wants to know
  const box = $("#timers"), words = box.dataset, page = $("[data-recipe]");
  const recipe = page?.dataset.recipe;
  // What cooking mode shows: the number of the step, from 0, and the times in it.
  const view = { step: -1, times: [], go: null };
  let list = read(), faces = [], drawn = "", started = -Infinity, ticking = 0, needed = false;

  function read() {
    try {
      const all = JSON.parse(store.get(localStorage, KEY));
      return Array.isArray(all) ? all.filter((t) => t.end > Date.now() - KEPT) : [];
    } catch { return []; }
  }
  function save(all) {
    list = all;
    store.set(localStorage, KEY, JSON.stringify(list));
    draw();
  }
  function start(step, seconds) {
    const id = [recipe, step, seconds].join("-");
    const timer = { id, recipe, step, seconds, title: $("h1", page).textContent, address: location.pathname + location.search, end: Date.now() + seconds * 1000 };
    started = performance.now();
    save([...list.filter((t) => t.id !== id), timer]);
    unlock();
  }
  // How much longer one tap makes a timer, in seconds: it fits how long the timer is. For
  // 30 seconds a minute would be far too much, and for two hours far too little.
  const extra = ({ seconds }) => [[60, 10], [300, 30], [900, 60], [2700, 300], [5400, 600]].find(([most]) => seconds <= most)?.[1] ?? 900;
  const more = (id) => save(list.map((t) => (t.id === id ? { ...t, end: Math.max(t.end, Date.now()) + extra(t) * 1000 } : t)));
  const stop = (id) => save(list.filter((t) => t.id !== id));

  // ---- What people see ----

  // "1 h 15 min", with spaces that don't break.
  function length(seconds) {
    const parts = [[Math.floor(seconds / 3600), words.hours], [Math.floor(seconds / 60) % 60, words.minutes], [seconds % 60, words.seconds]];
    return parts.filter(([n]) => n).map(([n, text]) => text.replace("{n}", n)).join(" ").replaceAll(" ", "\u00a0");
  }
  function clock(ms) {
    const s = Math.ceil(ms / 1000), two = (n) => String(n).padStart(2, "0");
    const minutes = Math.floor(s / 60) % 60;
    return s < 3600 ? minutes + ":" + two(s % 60) : Math.floor(s / 3600) + ":" + two(minutes) + ":" + two(s % 60);
  }
  function ago(ms) {
    const minutes = Math.floor(ms / MINUTE);
    return minutes ? words.ago.replace("{t}", length(minutes * 60)) : words.now;
  }
  const numbered = (text, t) => text.replace("{n}", t.step + 1);

  function part(name, press = {}) {
    const node = $("#timer-" + name).content.firstElementChild.cloneNode(true);
    for (const [what, act] of Object.entries(press)) {
      (node.matches(`[data-${what}]`) ? node : $(`[data-${what}]`, node)).addEventListener("click", act);
    }
    return node;
  }
  function ring(t) {
    const node = part("ring", { more: () => more(t.id), stop: () => stop(t.id) });
    $("strong", node).textContent = numbered(words.over, t);
    $("[data-more]", node).textContent = words.more.replace("{t}", length(extra(t)));
    const about = [...(t.recipe === recipe ? [] : [t.title]), length(t.seconds)].join(" · ");
    faces.push([$("span", node), t.id, (ms) => about + " · " + ago(-ms)]);
    return node;
  }
  function chip(t) {
    const node = part("chip"), here = t.recipe === recipe;
    $("span", node).textContent = here ? numbered(words.step, t) : t.title;
    node.href = t.address + "#cook=" + (t.step + 1);
    if (here) node.addEventListener("click", (e) => { if (view.go) { e.preventDefault(); view.go(t.step); } });
    faces.push([$("b", node), t.id, clock]);
    return node;
  }
  function runs(t) {
    const node = part("runs", {
      more: () => more(t.id),
      stop: () => { if (performance.now() - started > 400) stop(t.id); }, // no double tap on the button that was here
    });
    $("[data-more]", node).textContent = words.more.replace("{t}", length(extra(t)));
    faces.push([$("b", node), t.id, clock]);
    return node;
  }
  function offer(seconds, _, all) {
    const node = part("start", { start: () => start(view.step, seconds) });
    node.ariaLabel = words.start.replace("{t}", length(seconds));
    // Two of them stand side by side, with room for the time only.
    $("span", node).textContent = all.length > 1 ? length(seconds) : node.ariaLabel;
    return node;
  }

  // Everything is built anew only if something begins, ends or moves. Otherwise a button
  // could go away between the finger's way down and up.
  function build(over) {
    const area = $("#cook-timers"), sorted = list.toSorted((a, b) => a.end - b.end);
    const inArea = area?.contains(document.activeElement);
    const ofStep = (t) => t.recipe === recipe && t.step === view.step;
    faces = [];
    box.replaceChildren(...sorted.filter(over).map(ring), ...sorted.filter((t) => !over(t) && !ofStep(t)).map(chip));
    box.hidden = !box.children.length;
    if (!area) return;
    const running = sorted.filter((t) => !over(t) && ofStep(t));
    area.replaceChildren(...running.map(runs), ...view.times.filter((s) => !running.some((t) => t.seconds === s)).map(offer));
    if (inArea) $("[data-more], [data-start]", area)?.focus({ preventScroll: true });
  }

  function draw() {
    const now = Date.now(), over = (t) => t.end <= now;
    const look = JSON.stringify([view.step, view.times, list.map((t) => [t.id, over(t)])]);
    if (look !== drawn) {
      drawn = look;
      build(over);
    }
    for (const [node, id, tell] of faces) {
      const text = tell(list.find((t) => t.id === id).end - now);
      if (node.textContent !== text) node.textContent = text;
    }
    sing(list.filter(over), now);
    if (!list.length) ticking = clearInterval(ticking);
    else ticking ||= setInterval(draw, 250);
    const needs = list.some((t) => t.end > now - LOUD);
    if (needs !== needed) keepAwake("timer", needs);
    needed = needs;
  }

  // ---- What people hear ----

  const since = new Map(); // id → when this page began to ring for it
  let sound, tones, loud = false, next = 0;

  // Browsers let a page make a sound only after a tap.
  function unlock() {
    if (!list.length || !window.AudioContext) return;
    sound ??= new AudioContext();
    if (sound.state !== "running") sound.resume().catch(() => { /* the next tap may do it */ });
  }
  function quiet() {
    tones?.disconnect();
    tones = null;
  }
  function beep() {
    if (navigator.userActivation?.hasBeenActive) navigator.vibrate?.([300, 150, 300]);
    if (sound) unlock(); // an iPhone takes the sound away while it is locked
    if (sound?.state !== "running") return;
    quiet();
    tones = sound.createGain();
    tones.gain.value = 0.4;
    tones.connect(sound.destination);
    for (const [n, height] of [880, 1175, 880, 1175].entries()) {
      const tone = sound.createOscillator(), at = sound.currentTime + n * 0.22;
      tone.type = "square"; // carries further than a soft tone
      tone.frequency.value = height;
      tone.connect(tones);
      tone.start(at);
      tone.stop(at + 0.16);
    }
  }
  function sing(over, now) {
    for (const id of since.keys()) if (!over.some((t) => t.id === id)) since.delete(id);
    for (const t of over) if (!since.has(t.id)) { since.set(t.id, now); next = 0; }
    const was = loud;
    loud = over.some((t) => now - since.get(t.id) < LOUD);
    if (loud !== was) {
      // So that an iPhone rings although it is muted, like its own timer.
      if (navigator.audioSession) navigator.audioSession.type = loud ? "playback" : "auto";
      if (!loud) {
        quiet();
        if (navigator.userActivation?.hasBeenActive) navigator.vibrate?.(0);
      }
    }
    if (loud && now >= next) {
      next = now + 1800;
      beep();
    }
  }

  for (const type of ["click", "keydown"]) document.addEventListener(type, unlock, true);
  document.addEventListener("visibilitychange", draw);
  const again = () => { list = read(); draw(); };
  window.addEventListener("storage", (e) => { if (e.key === KEY || e.key === null) again(); });
  window.addEventListener("pageshow", (e) => { if (e.persisted) again(); });
  draw();
  return { view, draw, box };
}

// One step at a time, in letters that can be read from where people cook. The step is
// also in the address, so a phone that closed the page in the meantime opens it again.
function setUpCooking({ view, draw, box }) {
  const dialog = $("#cook"), opener = $("#cook-open");
  if (!dialog?.showModal) return;
  const KEY = "dogear.cooking", KEPT = 12 * 3_600_000;
  const recipe = $("[data-recipe]").dataset.recipe, steps = $$(".steps > li > p");
  const text = $("#cook-step"), count = $("#cook-count"), progress = $("#cook-progress"), back = $("#cook-back"), next = $("#cook-next");
  const label = $("span", opener), first = label.textContent, home = box.nextElementSibling;
  let at = 0, turned = 0;

  // A step that goes on below fades out there. Cut off between two lines, it would look
  // like the whole step.
  const fade = () => text.classList.toggle("more", text.scrollTop + text.clientHeight < text.scrollHeight - 4);
  text.addEventListener("scroll", fade, { passive: true });
  new ResizeObserver(fade).observe(text);

  // Where people are in each recipe, for a few hours.
  function places() {
    try {
      return Object.fromEntries(Object.entries(JSON.parse(store.get(localStorage, KEY)) ?? {}).filter(([, p]) => p.time > Date.now() - KEPT));
    } catch { return {}; }
  }
  function keep(step) {
    const all = places();
    delete all[recipe];
    if (step) all[recipe] = { step, time: Date.now() };
    store.set(localStorage, KEY, JSON.stringify(all));
  }
  const kept = () => Math.min(places()[recipe]?.step ?? 0, steps.length - 1);
  function name() { label.textContent = kept() ? opener.dataset.again.replace("{n}", kept() + 1) : first; }
  const address = (hash) => history.replaceState(history.state, "", location.pathname + location.search + hash);

  function show(step) {
    at = Math.min(Math.max(step, 0), steps.length - 1);
    turned = performance.now();
    const words = steps[at].cloneNode(true), plain = words.cloneNode(true);
    for (const mark of $$("mark", plain)) mark.remove();
    // Amounts in a step are not scaled, which matters only where there is a number.
    const note = /[\d¼½¾⅓⅔⅛]/.test(plain.textContent) && $(".columns .scaled");
    text.replaceChildren(words, ...(note ? [note.cloneNode(true)] : []));
    const size = words.textContent.length;
    text.classList.toggle("short", size <= 90);
    text.classList.toggle("long", size > 150 && size <= 320);
    text.classList.toggle("longer", size > 320);
    text.scrollTop = 0;
    count.textContent = count.dataset.text.replace("{n}", at + 1).replace("{m}", steps.length);
    progress.max = steps.length;
    progress.value = at + 1;
    if (at === 0 && document.activeElement === back) text.focus(); // a disabled button takes no keys
    back.disabled = at === 0;
    const last = at === steps.length - 1, word = $("span", next);
    word.textContent = last ? word.dataset.done : word.dataset.next;
    $("svg", next).toggleAttribute("hidden", last);
    view.step = at;
    view.times = [...new Set($$("[data-seconds]", words).map((mark) => Number(mark.dataset.seconds)))];
    keep(at);
    address("#cook=" + (at + 1));
    draw();
    fade();
  }

  function open(step) {
    if (!dialog.open) {
      copyIngredients();
      progress.after(box); // nothing outside of an open dialog can be tapped
      dialog.showModal();
      text.focus();
      keepAwake("cook", true);
    }
    $("#cook-list")?.hidePopover();
    show(step);
  }

  function copyIngredients() {
    const from = $("#cook-ingredients"), to = $("#cook-amounts");
    if (!from || !to) return;
    const title = document.createElement("h2"), amount = $("output, .stepper [aria-current]", from)?.textContent;
    title.textContent = $("h2", from).textContent + (amount ? " · " + amount.trim() : "");
    to.replaceChildren(title, ...$$("h3, .ingredients", from).map((node) => node.cloneNode(true)));
  }

  function turn(by) {
    if (by > 0 && at === steps.length - 1) {
      if (performance.now() - turned < 400) return; // a double tap on "Next"
      keep(0);
      dialog.close();
    } else show(at + by);
  }

  // Also after the back button of Android and Escape.
  dialog.addEventListener("close", () => {
    $("#cook-list")?.hidePopover();
    home.before(box);
    view.step = -1;
    view.times = [];
    draw();
    keepAwake("cook", false);
    address("");
    name();
  });
  $("[data-cook-close]", dialog).addEventListener("click", () => dialog.close());
  back.addEventListener("click", () => turn(-1));
  next.addEventListener("click", () => turn(1));
  dialog.addEventListener("keydown", (e) => {
    const by = { ArrowRight: 1, ArrowLeft: -1 }[e.key];
    if (by && !$(":popover-open", dialog) && at + by >= 0 && at + by < steps.length) turn(by);
  });
  opener.addEventListener("click", () => open(kept()));
  awake.changed = () => { $("#cook-screen").hidden = !dialog.open || !!awake.lock || !!awake.asking; };
  view.go = open;
  opener.hidden = false;
  name();
  const asked = location.hash.match(/^#cook=(\d+)$/);
  if (asked) open(asked[1] - 1);
}

// Picking something in the settings, such as a corgi, submits the form at
// once, so the next page shows it. Without this script there is a button.
function setUpChoices() {
  for (const form of document.querySelectorAll("[data-choice]")) {
    $("[data-choice-save]", form).hidden = true;
    form.addEventListener("change", () => form.requestSubmit());
  }
}

// The theme follows the phone until someone picks the other one. The choice
// is a cookie, so the server sends the right colours from the start.
// Picking what the phone uses anyway goes back to following it.
function setUpTheme() {
  $("[data-theme-toggle]")?.addEventListener("click", () => {
    const root = document.documentElement;
    const system = matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light";
    const next = (root.dataset.theme || system) === "dark" ? "light" : "dark";
    const secure = location.protocol === "https:" ? "; Secure" : "";
    if (next === system) {
      delete root.dataset.theme;
      document.cookie = "theme=; Path=/; Max-Age=0; SameSite=Lax" + secure;
    } else {
      root.dataset.theme = next;
      document.cookie = "theme=" + next + "; Path=/; Max-Age=34560000; SameSite=Lax" + secure;
    }
    trail.changed(); // for the pages that the browser keeps in memory
    for (const meta of document.querySelectorAll("meta[name=theme-color]")) {
      meta.removeAttribute("media");
      meta.content = next === "dark" ? "#1a1716" : "#f6f4f4";
    }
  });
}

// Typing in the search field at the bottom of a phone. Chrome and Firefox make
// the page shorter for the keyboard, as "interactive-widget" in its head asks for,
// so the field stays above it. Safari and older browsers lay the keyboard over the
// page. There the bar moves to the top while someone types, with the results below.
function setUpSearch() {
  const root = document.documentElement, view = window.visualViewport, dock = $(".dock"), field = $("#q");
  if (!field || !view) return;
  const place = () => {
    const covered = root.clientHeight - view.height * view.scale > 120;
    const typing = covered && (document.activeElement === field || root.classList.contains("typing"));
    if (typing && !root.classList.contains("typing") && $("#results")) window.scrollTo(0, 0);
    root.classList.toggle("typing", typing);
    dock.style.top = typing ? view.offsetTop + 8 + "px" : ""; // Safari may have moved the page up
  };
  view.addEventListener("resize", place);
  view.addEventListener("scroll", place);
}

// Sends a form and opens the answer in its place in the history: see back.js. Sent by the
// browser, the answer would be one more page, and it would flash until that is put right.
function setUpSending() {
  let busy = false;
  document.addEventListener("submit", async (e) => {
    const form = e.target, button = e.submitter;
    if (form.method !== "post" || e.defaultPrevented) return; // such as those that htmx sends
    e.preventDefault();
    if (busy) return;
    busy = true;
    const data = new FormData(form, button), { hash } = new URL(form.action);
    if (button) button.disabled = true;
    const done = () => {
      busy = false;
      if (button) button.disabled = false;
    };
    let answer;
    try {
      answer = await fetch(form.action, { method: "POST", body: form.enctype === "multipart/form-data" ? data : new URLSearchParams(data) });
    } catch {
      done();
      toast(document.body.dataset.offline); // not sent again by itself: it may have arrived
      return;
    }
    if (answer.redirected) {
      trail.go(answer.url + hash);
      return;
    }
    // Nothing was saved, and the answer is a page that says why. The browser asks for it
    // once more, because a script can't open it.
    done();
    if (button?.name) form.append(Object.assign(document.createElement("input"), { type: "hidden", name: button.name, value: button.value }));
    form.submit();
  });
}

const PENDING = "dogear.pendingSave"; // a form was sent, result unknown
const SAVED = "dogear.saved"; // the last form that was saved

// Only the page that says "saved" proves that the form arrived: then the
// copy kept on this device is no longer needed. After a failure it stays.
function finishSave() {
  const key = store.get(sessionStorage, PENDING);
  store.remove(sessionStorage, PENDING);
  if (!key || !new URL(location.href).searchParams.has("saved")) return;
  store.remove(localStorage, key);
  store.set(sessionStorage, SAVED, key);
}

function setUpForm() {
  const form = $("#edit");
  if (!form) return;
  const ingredients = $("#ingredient-rows");
  const steps = $("#step-rows");
  const key = "dogear.draft." + form.dataset.draft;

  // Going back to a form that was already saved would show old text and
  // could save the recipe twice. Leave it instead.
  window.addEventListener("pageshow", (e) => {
    const back = e.persisted || performance.getEntriesByType("navigation")[0]?.type === "back_forward";
    if (!back) store.remove(sessionStorage, SAVED); // a new visit, not the saved one
    else if (store.get(sessionStorage, SAVED) === key) trail.go($("[data-discard]").href);
  });

  // ---- Lines ----

  // A guessed line, or one from the video, keeps its mark until its text is
  // changed or someone confirms it. The server decides the same way when the form is saved.
  const marks = new Map(); // number of the line → its text, kind and mark
  const idOf = (row) => $("[name=row_id], [name=step_id]", row);
  for (const row of form.querySelectorAll(".row.unchecked")) {
    marks.set(row.dataset.kind + idOf(row).value, { text: $("textarea", row).value, kind: row.classList.contains("video") ? "video" : "guessed", mark: $(".mark", row).cloneNode(true) });
  }
  function showMark(row) {
    const known = marks.get(row.dataset.kind + idOf(row)?.value);
    if (known) row.classList.toggle("edited", $("textarea", row).value.trim() !== known.text.trim());
    countMarks();
  }

  // The corgi above a draft says how many lines are left to check, and is happy once
  // there are none, unless the draft lacks something: then the page has no such sentence.
  const says = $("#says");
  function countMarks() {
    if (!says || !$("[data-while=unsure]", says)) return;
    let left = 0;
    for (const number of says.querySelectorAll("[data-count]")) {
      const n = [...form.querySelectorAll(".row.unchecked." + number.dataset.count + ":not(.edited)")].filter((row) => !$(".mark :checked", row)).length;
      left += n;
      number.textContent = n;
      number.closest("li").hidden = n === 0;
    }
    $("[data-while=unsure]", says).hidden = left === 0;
    const sure = $("[data-while=sure]", says);
    if (sure) sure.hidden = left > 0;
    const corgi = $("img", says), face = left ? corgi.dataset.unsure : corgi.dataset.sure;
    if (corgi.getAttribute("src") !== face) corgi.src = face;
  }

  function newRow(kind, text = "", id = "") {
    const row = $("#new-" + kind).content.firstElementChild.cloneNode(true);
    $("textarea", row).value = text;
    if (idOf(row)) idOf(row).value = id;
    const known = id && marks.get(kind + id);
    if (known) {
      row.append(known.mark.cloneNode(true));
      row.classList.add("unchecked", known.kind);
      showMark(row); // it isn't on the page yet: whoever adds it counts again
    }
    return row;
  }

  form.addEventListener("input", (e) => {
    const row = e.target.closest(".row");
    if (row && e.target.matches("textarea")) showMark(row);
    else if (e.target.closest(".mark")) countMarks();
  });

  // The buttons of a line show while someone is in it. A press must not take the
  // cursor out of the line, or they would go before the tap counts.
  // The line would also get lower without them, and what is below it would move away
  // from under the finger.
  form.addEventListener("mousedown", (e) => { if (e.target.closest(".row-buttons, .mark label, .adders")) e.preventDefault(); });
  // Moving a line on the page would take the cursor out of it as well.
  function moveRow(row, move) {
    const at = row.contains(document.activeElement) && document.activeElement;
    move();
    if (at) at.focus({ preventScroll: true });
    row.scrollIntoView({ block: "nearest" });
  }

  function focusEnd(row) {
    const area = $("textarea", row);
    area.focus();
    area.setSelectionRange(area.value.length, area.value.length);
  }

  form.addEventListener("click", (e) => {
    const button = e.target.closest("button");
    if (!button) return;
    const row = button.closest(".row");
    if (button.dataset.add) {
      const added = newRow(button.dataset.add);
      (button.dataset.add === "step" ? steps : ingredients).append(added);
      focusEnd(added);
    } else if (button.dataset.move === "up") {
      moveRow(row, () => row.previousElementSibling?.before(row));
    } else if (button.dataset.move === "down") {
      moveRow(row, () => row.nextElementSibling?.after(row));
    } else if ("remove" in button.dataset) {
      row.remove();
    } else if ("coverRemove" in button.dataset) {
      showCover("");
    } else {
      return;
    }
    countMarks();
    keepDraft();
  });

  // Enter starts the next line. "beforeinput" also works with phone
  // keyboards that don't report which key was pressed.
  form.addEventListener("beforeinput", (e) => {
    const row = e.target.closest(".row");
    if (!row) return;
    if (e.inputType === "insertLineBreak" || e.inputType === "insertParagraph") {
      e.preventDefault();
      const area = e.target;
      const rest = area.value.slice(area.selectionEnd);
      area.value = area.value.slice(0, area.selectionStart);
      showMark(row);
      const next = row.dataset.kind === "section" ? "ingredient" : row.dataset.kind;
      const below = row.nextElementSibling;
      if (!rest && below?.dataset.kind === next && !$("textarea", below).value) {
        focusEnd(below);
        keepDraft();
        return;
      }
      const added = newRow(next, rest.trimStart());
      row.after(added);
      focusEnd(added);
      $("textarea", added).setSelectionRange(0, 0);
      keepDraft();
    } else if (e.inputType === "deleteContentBackward") leaveEmpty(e, row);
  });
  // Safari sends no "beforeinput" where there is nothing to delete.
  form.addEventListener("keydown", (e) => {
    const row = e.key === "Backspace" && e.target.matches("textarea") && e.target.closest(".row");
    if (row) leaveEmpty(e, row);
  });

  // Backspace in an empty line removes it and goes to the end of the one above.
  function leaveEmpty(e, row) {
    if (e.target.value !== "" || !row.previousElementSibling) return;
    e.preventDefault();
    focusEnd(row.previousElementSibling);
    row.remove();
    countMarks();
    keepDraft();
  }

  // A pasted list becomes one line per item, without its bullets.
  form.addEventListener("paste", (e) => {
    const row = e.target.closest(".row");
    if (!row) return;
    const kind = row.dataset.kind;
    const bullet = kind === "step" ? /^\s*(?:[-–—•*·▪]|\d{1,2}[.)])\s+/ : /^\s*[-–—•*·▪]\s*/;
    const lines = e.clipboardData.getData("text").split(/\r?\n/)
      .map((line) => line.replace(bullet, "").trim()).filter(Boolean);
    if (lines.length < 2) return; // ordinary paste
    e.preventDefault();
    e.target.setRangeText(lines[0], e.target.selectionStart, e.target.selectionEnd, "end");
    showMark(row);
    let last = row;
    for (const line of lines.slice(1)) {
      const added = newRow(kind === "section" ? "ingredient" : kind, line);
      last.after(added);
      last = added;
    }
    focusEnd(last);
    keepDraft();
  });

  // ---- Unsaved text ----
  // Android may close the app while the camera is open. What was typed is
  // kept on this device until the recipe is saved or the form is closed.

  const snapshot = () => JSON.stringify([...new FormData(form)].filter(([, v]) => typeof v === "string"));
  const initial = snapshot();
  let draftTimer;

  function keepDraftNow() {
    clearTimeout(draftTimer);
    const now = snapshot();
    if (now === initial) store.remove(localStorage, key);
    else store.set(localStorage, key, JSON.stringify({ version: form.dataset.version, fields: now }));
  }
  function keepDraft() {
    clearTimeout(draftTimer);
    draftTimer = setTimeout(keepDraftNow, 300);
  }

  function restoreDraft() {
    let fields;
    try {
      const draft = JSON.parse(store.get(localStorage, key));
      if (!draft || draft.version !== form.dataset.version || draft.fields === initial) return;
      fields = JSON.parse(draft.fields);
    } catch { return; }
    ingredients.replaceChildren();
    steps.replaceChildren();
    for (const box of form.querySelectorAll("[name=category]")) box.checked = false;
    let kind = "", id = "";
    const agreed = [];
    for (const [name, value] of fields) {
      if (name === "row_kind") kind = value;
      else if (name === "row_id") id = value;
      else if (name === "row_text") ingredients.append(newRow(kind === "section" ? "section" : "ingredient", value, id));
      else if (name === "step_id") id = value;
      else if (name === "step") steps.append(newRow("step", value, id));
      else if (name === "agreed" || name === "agreed_step") agreed.push([name, value]);
      else if (name === "category") {
        for (const box of form.querySelectorAll("[name=category]")) if (box.value === value) box.checked = true;
      } else if (name === "rating") {
        for (const box of form.querySelectorAll("[name=rating]")) box.checked = box.value === value;
      } else if (name === "cover") showCover(value);
      else if (form.elements[name] instanceof HTMLInputElement) form.elements[name].value = value;
    }
    for (const [name, value] of agreed) {
      for (const box of form.querySelectorAll(".mark input")) if (box.name === name && box.value === value) box.checked = true;
    }
    countMarks();
    $("#draft-restored").hidden = false;
  }

  function dropDraft() {
    clearTimeout(draftTimer);
    form.removeEventListener("input", keepDraft);
    document.removeEventListener("visibilitychange", keepDraftNow);
    store.remove(localStorage, key);
  }

  form.addEventListener("input", keepDraft);
  document.addEventListener("visibilitychange", keepDraftNow);
  $("[data-draft-discard]").addEventListener("click", () => { dropDraft(); location.reload(); });
  $("[data-discard]").addEventListener("click", dropDraft);
  form.addEventListener("submit", () => {
    keepDraftNow();
    store.set(sessionStorage, PENDING, key);
  });

  // ---- Picture ----

  const sources = $("#cover-sources");
  const label = $("#cover-button span");
  const nameButton = () => {
    const { addText, changeText } = $("#cover-button").dataset;
    label.textContent = form.elements.cover.value ? changeText : addText;
  };
  const square = $("#placer");
  const photo = $("img", square);
  const zoom = $("#placer-zoom");

  // Where the photo sits: the middle of the visible square as a part of
  // the photo's width and height, and how far it is enlarged.
  let place = { x: 0.5, y: 0.5, zoom: 1 };

  // A name is "<id>.jpg", or "<id>-<x>-<y>-<size>.jpg" once it was placed.
  function showCover(name) {
    const [, id, x, y, size] = name.match(/^([0-9a-f]{32})(?:-(\d+)-(\d+)-(\d+))?\.jpg$/) ?? [];
    form.elements.cover.value = id ? name : "";
    $("#cover-preview").hidden = !id;
    nameButton();
    if (!id) { photo.removeAttribute("src"); return; }
    place = size ? { x: x / 1000, y: y / 1000, zoom: 1000 / size } : { x: 0.5, y: 0.5, zoom: 1 };
    zoom.value = place.zoom;
    photo.src = "/pictures/" + id + ".jpg";
    drawPlace();
  }

  // Draws the photo in its square and keeps the square filled.
  function drawPlace() {
    const { naturalWidth: w, naturalHeight: h } = photo;
    const window = square.clientWidth;
    if (!w || !window) return;
    const side = Math.min(w, h) / place.zoom; // visible square, in photo pixels
    place.x = Math.min(Math.max(place.x, side / 2 / w), 1 - side / 2 / w);
    place.y = Math.min(Math.max(place.y, side / 2 / h), 1 - side / 2 / h);
    const scale = window / side;
    photo.style.width = w * scale + "px";
    photo.style.translate = `${window / 2 - place.x * w * scale}px ${window / 2 - place.y * h * scale}px`;
  }

  function changePlace(dx, dy, newZoom = place.zoom) {
    const { naturalWidth: w, naturalHeight: h } = photo;
    if (!w) return;
    const scale = square.clientWidth / (Math.min(w, h) / place.zoom);
    place.x -= dx / (w * scale);
    place.y -= dy / (h * scale);
    place.zoom = Math.min(Math.max(newZoom, 1), 4);
    zoom.value = place.zoom;
    drawPlace();
    const id = form.elements.cover.value.slice(0, 32);
    form.elements.cover.value = `${id}-${[place.x, place.y, 1 / place.zoom].map((n) => Math.round(n * 1000)).join("-")}.jpg`;
    keepDraft();
  }

  photo.addEventListener("load", drawPlace);
  window.addEventListener("resize", drawPlace);
  zoom.addEventListener("input", (e) => {
    e.stopPropagation();
    changePlace(0, 0, Number(zoom.value));
  });

  // One finger moves the photo, two fingers also zoom.
  const fingers = new Map();
  const middle = () => {
    const all = [...fingers.values()];
    const x = all.reduce((sum, f) => sum + f.x, 0) / all.length;
    const y = all.reduce((sum, f) => sum + f.y, 0) / all.length;
    return { x, y, spread: all.length > 1 ? Math.hypot(all[0].x - all[1].x, all[0].y - all[1].y) : 0 };
  };
  square.addEventListener("pointerdown", (e) => {
    if (fingers.size < 2) fingers.set(e.pointerId, { x: e.clientX, y: e.clientY });
    square.setPointerCapture(e.pointerId);
  });
  square.addEventListener("pointermove", (e) => {
    if (!fingers.has(e.pointerId)) return;
    const before = middle();
    fingers.set(e.pointerId, { x: e.clientX, y: e.clientY });
    const now = middle();
    changePlace(now.x - before.x, now.y - before.y, before.spread ? place.zoom * now.spread / before.spread : place.zoom);
  });
  for (const type of ["pointerup", "pointercancel"]) square.addEventListener(type, (e) => fingers.delete(e.pointerId));
  square.addEventListener("keydown", (e) => {
    const step = { ArrowLeft: [-8, 0], ArrowRight: [8, 0], ArrowUp: [0, -8], ArrowDown: [0, 8] }[e.key];
    if (!step) return;
    e.preventDefault();
    changePlace(...step);
  });
  if (form.elements.cover.value) showCover(form.elements.cover.value);

  sources.addEventListener("change", async (e) => {
    const chosen = e.target.files[0];
    e.target.value = "";
    sources.hidePopover();
    if (!chosen) return;
    const save = $(".actions button[type=submit]");
    label.textContent = sources.dataset.busy;
    save.disabled = $("#cover-button").disabled = true;
    try {
      const sent = await sendPicture("picture", chosen, 1600, sources.dataset.failed);
      if (!sent) return;
      showCover(sent.name);
      $("#cover-preview").scrollIntoView({ block: "center" });
      keepDraft();
    } finally {
      nameButton();
      save.disabled = $("#cover-button").disabled = false;
    }
  });

  // Next to the form on a computer, the original text needs no tap.
  const original = $("#original");
  if (original) original.open = matchMedia("(min-width: 900px)").matches;
  const pages = $("#page-photos");
  if (pages) pages.open = matchMedia("(min-width: 900px)").matches;

  if ($(".flash-warn[role=alert]")) store.remove(sessionStorage, PENDING); // not saved, text is here
  else restoreDraft();
}

// Shrinking on the phone makes sending quick. The browser applies the photo's
// rotation here. If it can't read the file, the server gets the original and
// decides.
async function shrink(original, longest) {
  try {
    const picture = await createImageBitmap(original);
    const scale = Math.min(1, longest / Math.max(picture.width, picture.height));
    const canvas = document.createElement("canvas");
    canvas.width = Math.round(picture.width * scale);
    canvas.height = Math.round(picture.height * scale);
    const context = canvas.getContext("2d");
    context.fillStyle = "#fff"; // behind transparent pictures
    context.fillRect(0, 0, canvas.width, canvas.height);
    context.imageSmoothingQuality = "high";
    context.drawImage(picture, 0, 0, canvas.width, canvas.height);
    picture.close();
    return await new Promise((done) => canvas.toBlob((blob) => done(blob ?? original), "image/jpeg", 0.88));
  } catch {
    return original;
  }
}

// Sends a picture in the given field and returns what the server calls it. If
// that fails, it tells why and returns nothing.
async function sendPicture(field, file, longest, failed) {
  try {
    const body = new FormData();
    body.append(field, await shrink(file, longest), field);
    const response = await fetch("/pictures", { method: "POST", body });
    const text = await response.text();
    if (response.ok) return JSON.parse(text);
    toast(response.status < 500 && text.length < 300 ? text : failed);
  } catch {
    toast(failed);
  }
}

// The photos of a recipe's text. Each is sent when it is chosen, and the form has
// only their names.
function setUpPhotos() {
  const form = $("#photos");
  if (!form) return;
  const KEPT = "dogear.photos"; // Android may close the page while the camera is open
  const { most, many, remove } = form.dataset;
  const list = $(".photo-list", form), sources = $("#photo-sources");
  const add = $("#photo-button"), save = $("button[type=submit]", form);
  const names = () => $$("input", list).map((input) => input.value);

  function show() {
    const count = list.children.length;
    for (const [i, button] of $$("button", list).entries()) {
      button.hidden = false;
      button.ariaLabel = remove.replace("0", i + 1);
    }
    $("span", add).textContent = count ? add.dataset.moreText : add.dataset.addText;
    add.hidden = count >= most;
    add.disabled = false;
    save.disabled = !count;
    store.set(sessionStorage, KEPT, JSON.stringify(names()));
  }

  function put(name) {
    const item = $("#new-photo").content.cloneNode(true).firstElementChild;
    $("input", item).value = name;
    const picture = $("img", item);
    picture.addEventListener("error", () => { item.remove(); show(); }); // deleted in the meantime
    picture.src = "/pictures/" + name.replace(".jpg", "-small.jpg");
    list.append(item);
  }

  $("#photo-files").remove();
  if (!list.children.length) for (const name of JSON.parse(store.get(sessionStorage, KEPT) ?? "[]")) put(name);
  show();

  list.addEventListener("click", (e) => {
    const button = e.target.closest("[data-photo-remove]");
    if (!button) return;
    button.closest("li").remove();
    show();
    (add.hidden ? save : add).focus();
  });
  sources.addEventListener("change", async (e) => {
    const chosen = [...e.target.files];
    e.target.value = "";
    sources.hidePopover();
    add.disabled = save.disabled = true;
    $("span", add).textContent = sources.dataset.busy;
    for (const file of chosen) {
      if (list.children.length >= most) { toast(many); break; }
      const sent = await sendPicture("page", file, 2400, sources.dataset.failed);
      if (!sent) break;
      put(sent.name);
    }
    show();
  });
  form.addEventListener("submit", () => store.remove(sessionStorage, KEPT));
}

// Sends a video as soon as it is chosen and shows how far it is. Without this
// script the same form works with its own button.
function setUpUpload() {
  const form = $(".upload");
  if (!form) return;
  const input = $("input[type=file]", form), state = $(".upload-state", form);
  const bar = $("progress", state), words = $("span", state), stop = $("button", state);
  form.classList.add("auto");
  let request, lock, arrived;

  function end(message) {
    request = null;
    lock?.release();
    lock = null;
    window.removeEventListener("beforeunload", stay);
    form.classList.remove("busy");
    state.hidden = true;
    input.value = "";
    if (message) toast(message);
  }
  const stay = (e) => e.preventDefault(); // the browser asks before leaving
  // Loading a file goes on without the browser once the whole file is there.
  const lost = () => (arrived && form.dataset.lost) || form.dataset.failed;

  input.addEventListener("change", async () => {
    const file = input.files[0];
    if (!file || request) return;
    if (file.size > Number(form.dataset.limit)) { end(form.dataset.large); return; }
    const body = new FormData();
    body.append(input.name, file, input.name);
    request = new XMLHttpRequest();
    request.open("POST", form.action);
    request.setRequestHeader("Accept", "text/plain");
    request.upload.addEventListener("progress", (e) => {
      if (!e.lengthComputable) return;
      const percent = Math.floor(100 * e.loaded / e.total);
      bar.value = percent;
      stop.hidden = percent === 100; // it has arrived
      words.textContent = percent < 100 ? words.dataset.sending + " " + percent + "%" : words.dataset.sent;
    });
    request.upload.addEventListener("load", () => { arrived = true; });
    request.addEventListener("load", (e) => {
      const { status, responseText, responseURL } = e.target;
      const there = new URL(responseURL || location.href);
      if (status < 300 && there.pathname === form.dataset.next) {
        end();
        trail.changed();
        trail.go(there.href);
        return;
      }
      // From a proxy that didn't wait. Its page is not for people.
      if (form.dataset.lost && (status === 502 || status === 504)) { end(lost()); return; }
      end(responseText && responseText.length < 300 && status < 600 && status !== 500 ? responseText.trim() : form.dataset.failed);
    });
    request.addEventListener("error", () => end(lost()));
    request.addEventListener("abort", () => end());
    arrived = false;
    bar.value = 0;
    stop.hidden = false;
    words.textContent = words.dataset.sending;
    form.classList.add("busy");
    state.hidden = false;
    window.addEventListener("beforeunload", stay);
    request.send(body);
    // A phone that goes to sleep would stop the upload.
    try { lock = await navigator.wakeLock?.request("screen"); } catch { /* it works without */ }
    if (!request) { lock?.release(); lock = null; }
  });
  stop.addEventListener("click", () => request?.abort());
}

// On a phone the line of categories may be longer than the screen. Show the one
// that is picked.
function showCategory() {
  const line = $(".cats"), picked = line && $(":checked", line)?.closest(".cat");
  if (picked) line.scrollLeft = picked.offsetLeft + picked.offsetWidth / 2 - line.clientWidth / 2;
}

// While someone picks a rating, the corgi shows what it would think of it.
function setUpRating() {
  const show = (e) => {
    const button = e.target.closest?.("[data-mood]");
    if (button) $(".mood img", button.form).src = button.dataset.mood;
  };
  for (const type of ["pointerover", "focusin"]) document.addEventListener(type, show);
}

// Without HTTPS there is no clipboard for scripts, only the old way: copying
// what is selected in a field.
async function copyText(text) {
  if (navigator.clipboard) {
    try { await navigator.clipboard.writeText(text); return true; } catch { return false; }
  }
  const field = document.createElement("textarea"), before = document.activeElement;
  field.value = text;
  field.readOnly = true; // so that no keyboard opens
  field.className = "sr-only";
  document.body.append(field);
  field.select();
  const copied = document.execCommand("copy");
  field.remove();
  before?.focus();
  return copied;
}

// What a line of the shopping list says now.
const lineText = (row) => $("textarea", row).value.replace(/\s+/g, " ").trim();

// The words beside the tick follow the field. An empty field means that the line was
// removed. It stays in the form, hidden: coming back to the page, browsers fill the
// fields by their order, and would tick the wrong lines if one were gone.
// The amount stays bold, as far as it can be told without knowing all units: a number, and
// the unit that was there before or one that is the same in all languages.
function showLine(row) {
  const words = $("label > span:last-child", row), text = lineText(row);
  row.hidden = !text;
  if (!text) $("input[name=item]", row).checked = false;
  if (!text || words.textContent.replace(/\s+/g, " ").trim() === text) return;
  const unit = $("b", words)?.textContent.replace(/^[^\p{L}]+/u, "") ?? "";
  let end = text.match(/^~?[\d.,/–¼½¾⅓⅔⅛⅜⅝⅞-]+(?= )/)?.[0].length ?? 0;
  if (end && unit && text.startsWith(unit + " ", end + 1)) end += 1 + unit.length;
  else if (end) end += text.slice(end).match(/^ (?:g|dag|kg|ml|l|oz|lb)(?= )/)?.[0].length ?? 0;
  const amount = document.createElement("b");
  amount.textContent = text.slice(0, end);
  words.replaceChildren(...(end ? [amount] : []), text.slice(end));
}

// A line can be changed, removed or added for this list only. The recipe stays as it is,
// and opening the list again brings back what it was.
function setUpLines(form, tell) {
  const more = $("[data-more]", form), added = [...form.querySelectorAll("[data-added]")];
  let open = null, before = ""; // the line that someone writes in, and how it was
  let chosen = false; // whether they used its tick meanwhile
  for (const button of form.querySelectorAll("[data-edit]")) button.hidden = false;

  function swap(row, writing) {
    for (const part of row.querySelectorAll("textarea, [data-remove], [data-done]")) part.hidden = !writing;
    $("[data-edit]", row).hidden = writing;
    $("label > span:last-child", row).classList.toggle("sr-only", writing);
  }
  function start(row) {
    const field = $("textarea", row);
    open = row;
    row.hidden = false;
    before = lineText(row);
    chosen = false;
    if (!before) $("input[name=item]", row).checked = true;
    swap(row, true);
    field.focus();
    field.setSelectionRange(field.value.length, field.value.length);
    row.scrollIntoView({ block: "nearest" }); // a new line may be under the bar
  }
  // An added line goes below the others, as long as there is room.
  function room() {
    return added[added.findLastIndex((row) => !row.hidden) + 1] ?? added.find((row) => row.hidden);
  }
  // What comes next: "line" goes on to the line below, "button" to the pencil, for people
  // without a finger on the screen. Without either, nothing is marked.
  function finish(next) {
    if (!open) return;
    const row = open, text = lineText(row);
    open = null;
    $("textarea", row).value = text;
    if (text !== before && !chosen) $("input[name=item]", row).checked = true; // nobody rewrites what they won't buy
    showLine(row);
    swap(row, false);
    more.hidden = !room();
    tell();
    if (!next) return;
    if (!before && !text) { more.focus(); return; } // an empty new line ends the adding
    const left = [...form.querySelectorAll("li")].filter((other) => !other.hidden || other === row), at = left.indexOf(row);
    const below = left[at + 1] ?? room();
    if (next === "line" && text && below) { start(below); return; }
    const near = text ? row : left[at + 1] ?? left[at - 1];
    (near ? $("[data-edit]", near) : $("[data-share]", form)).focus();
  }

  // Only a tap ends the writing, not that the cursor left: the page would move away
  // from under the finger before the tap counts. This runs before what was tapped
  // does its work, so the list that is sent has the last change.
  document.addEventListener("click", (e) => { if (!open?.contains(e.target)) finish(); }, true);
  form.addEventListener("click", (e) => {
    const button = e.target.closest("button"), next = e.detail ? "" : "button"; // 0 is a key
    if (button && "edit" in button.dataset) start(button.closest("li"));
    else if (button === more) start(room());
    else if (button && "remove" in button.dataset) { $("textarea", open).value = ""; finish(next); }
    else if (button && "done" in button.dataset) finish(next);
  });
  form.addEventListener("change", (e) => { if (e.target.name === "item" && open?.contains(e.target)) chosen = true; });
  // Coming back, the browser ticks and fills the fields as before.
  window.addEventListener("pageshow", () => { finish(); form.querySelectorAll("li").forEach(showLine); more.hidden = !room(); tell(); });
  form.addEventListener("beforeinput", (e) => {
    if (e.inputType !== "insertLineBreak" && e.inputType !== "insertParagraph") return;
    e.preventDefault();
    finish("line");
  });
  // Safari sends no "beforeinput" for Enter in a line that is as long as it may be.
  form.addEventListener("keydown", (e) => {
    if (e.key !== "Escape" && e.key !== "Enter" || e.isComposing || !e.target.matches("textarea")) return;
    e.preventDefault();
    if (e.key === "Escape") e.target.value = before;
    finish(e.key === "Escape" ? "button" : "line");
  });
}

// The shopping list goes out as text: one ticked line under another, below
// the recipe's title. Android's share menu reaches any app and can copy too.
// A browser without one, or without HTTPS, copies the text instead.
function setUpShopping() {
  const form = $("#shopping");
  const share = form && $("[data-share]", form);
  if (!share) return;
  const count = $("#shopping-count"), number = $("strong", count);
  const boxes = () => [...form.querySelectorAll("li:not([hidden]) input[name=item]")];
  const tell = () => { number.textContent = boxes().filter((box) => box.checked).length + "/" + boxes().length; };
  form.addEventListener("change", tell);
  tell();
  count.hidden = false;
  setUpLines(form, tell);
  if (!navigator.share) share.lastChild.data = form.dataset.copy;
  const text = () => {
    const lines = boxes().filter((box) => box.checked).map((box) => "- " + lineText(box.closest("li")));
    return lines.length ? form.dataset.title + "\n" + lines.join("\n") : "";
  };
  share.hidden = false;
  share.addEventListener("click", async () => {
    const list = text();
    if (!list) { toast(form.dataset.nothing); return; }
    if (navigator.share) {
      try { await navigator.share({ title: form.dataset.title, text: list }); } catch { /* closed without sharing */ }
      return;
    }
    toast(await copyText(list) ? form.dataset.copied : document.body.dataset.error);
  });
}

// Chrome sends a shared link at once only to apps with a service worker: see sw.js.
// Without HTTPS there is no sharing and no manifest. If the browser refuses, as with a
// certificate that it doesn't trust, sharing is only slower.
function setUpWorker() {
  if ($("link[rel=manifest]")) navigator.serviceWorker?.register("/sw.js").catch(() => { /* ignored */ });
}

// Messages such as "saved" come with the address. Take them out of it, so
// that reloading or coming back doesn't repeat them.
function tidyAddress() {
  const url = new URL(location.href);
  const before = url.search;
  for (const name of ["saved", "restored", "trashed", "added", "existing", "started", "removed", "error", "loaded", "links", "known", "broken", "changed", "app", "unread"]) url.searchParams.delete(name);
  if (url.search !== before) history.replaceState(history.state, "", url);
}

function start() {
  if ($("[data-recipe]")) finishSave();
  tidyAddress();
  setUpTheme();
  setUpSearch();
  showCategory();
  document.fonts.ready.then(showCategory); // the words are wider or narrower then
  setUpChoices();
  setUpWakeLock();
  setUpCooking(setUpTimers());
  setUpRating();
  setUpForm();
  setUpSending();
  setUpUpload();
  setUpPhotos();
  setUpShopping();
  setUpWorker();
}

// back.js may be about to open another page in place of this one.
if (!trail.leaving) start();

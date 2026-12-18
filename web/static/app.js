// Keep the screen on while Dogear is open (Screen Wake Lock API).
// The browser releases the lock whenever the page is hidden, so it is
// requested again when the page becomes visible. The switch state is
// remembered on this device.
(() => {
  "use strict";
  const box = document.getElementById("wake");
  if (!box || !("wakeLock" in navigator)) return; // switch stays hidden

  const KEY = "dogear.keepScreenOn";
  let lock = null;

  async function acquire() {
    if (lock || document.visibilityState !== "visible") return;
    try {
      lock = await navigator.wakeLock.request("screen");
      lock.addEventListener("release", () => { lock = null; });
    } catch (err) {
      console.warn("Dogear: could not keep the screen on", err);
      box.checked = false;
    }
  }

  async function release() {
    if (!lock) return;
    const l = lock;
    lock = null;
    await l.release();
  }

  box.closest("label").hidden = false;
  box.addEventListener("change", () => {
    localStorage.setItem(KEY, box.checked ? "1" : "0");
    if (box.checked) acquire(); else release();
  });
  document.addEventListener("visibilitychange", () => {
    if (box.checked) acquire();
  });
  if (localStorage.getItem(KEY) === "1") {
    box.checked = true;
    acquire();
  }
})();

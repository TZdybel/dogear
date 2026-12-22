// The page is shown in a frame inside Home Assistant. Leave it, and don't
// keep it in the history: going back leads to Home Assistant.
const link = document.querySelector("a");

// Without a domain, Dogear is at the address that Home Assistant was opened
// at, but only if that is one at home. Dogear refuses any other name
// (homeHost in internal/server), and a proxy or a tunnel doesn't lead to it.
const home = /^(\d+\.){3}\d+$|^\[.+\]$|^localhost$|.\.local$/;
const { port } = link.dataset;
if (port && home.test(location.hostname)) link.href = `http://${location.hostname}:${port}/`;

if (link.href) {
  try {
    window.top.location.replace(link.href);
  } catch {
    link.target = "_blank"; // then a person has to tap it
  }
} else {
  link.hidden = true;
  document.querySelector("#elsewhere").hidden = false;
}

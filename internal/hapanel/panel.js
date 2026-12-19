// The page is shown in a frame inside Home Assistant. Leave it, and don't
// keep it in the history: going back leads to Home Assistant.
const link = document.querySelector("a");
try {
  window.top.location.replace(link.href);
} catch {
  link.target = "_blank"; // then a person has to tap it
}

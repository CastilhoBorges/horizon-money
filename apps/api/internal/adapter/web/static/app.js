// Progressive enhancement for the account pages; every page works without it.
"use strict";

document.addEventListener("DOMContentLoaded", () => {
  // Sign-up: send the browser's time zone, so "today" starts at the person's own midnight.
  const zone = document.getElementById("timezone");
  if (zone) {
    try {
      zone.value = Intl.DateTimeFormat().resolvedOptions().timeZone || "";
    } catch {
      zone.value = "";
    }
  }

  // Copy buttons stay hidden until the clipboard can be reached.
  if (navigator.clipboard) {
    for (const button of document.querySelectorAll("button.copy[data-copy]")) {
      const source = document.getElementById(button.dataset.copy);
      if (!source) continue;
      const label = button.textContent;
      button.hidden = false;
      button.addEventListener("click", async () => {
        try {
          await navigator.clipboard.writeText(source.textContent.trim());
          button.textContent = button.dataset.copied;
          setTimeout(() => { button.textContent = label; }, 2000);
        } catch {
          // Leave the text selectable; nothing else to do.
        }
      });
    }
  }

  // Move focus to the error summary, so a screen reader announces what to fix.
  const errors = document.getElementById("errors");
  if (errors) errors.focus();
});

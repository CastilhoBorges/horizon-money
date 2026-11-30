// Progressive enhancement for the account pages; every page works without it. A module, so it runs
// once the page is parsed.
import { decimalsOf, maskMoney } from "./money.js";

// Sign-up: send the browser's time zone, so "today" starts at the person's own midnight.
const zone = document.getElementById("timezone");
if (zone) {
  try {
    const name = Intl.DateTimeFormat().resolvedOptions().timeZone || "";
    zone.value = name === "Etc/Unknown" ? "" : name; // a host with no zone set; the default applies
  } catch {
    zone.value = "";
  }
}

// Money fields: the person types digits, and the field writes the amount in the page's language, with
// the decimals of the currency field it names.
const lang = document.documentElement.lang;
for (const field of document.querySelectorAll("input[data-money]")) {
  const currency = document.getElementById(field.dataset.currency);
  const mask = (deleting) => {
    field.value = maskMoney(field.value, decimalsOf(currency ? currency.value.trim().toUpperCase() : ""), lang, deleting);
    field.setSelectionRange(field.value.length, field.value.length);
  };
  field.addEventListener("input", (event) => mask(event.inputType?.startsWith("delete")));
  if (currency) currency.addEventListener("input", () => { if (field.value) mask(false); });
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

// A form posts once: a second click while the first is on its way would, say, create two workspaces.
for (const form of document.querySelectorAll("form")) {
  form.addEventListener("submit", () => {
    for (const button of form.querySelectorAll("button[type=submit]")) button.disabled = true;
  });
}
// Coming back with the browser's back button shows the page as it was left: enable its buttons again.
window.addEventListener("pageshow", () => {
  for (const button of document.querySelectorAll("form button[type=submit]")) button.disabled = false;
});

// Move focus to the error summary, so a screen reader announces what to fix.
const errors = document.getElementById("errors");
if (errors) errors.focus();

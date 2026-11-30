// Progressive enhancement for the account pages; every page works without it. A module, so it runs
// once the page is parsed.
import { decimalsOf, maskMoney } from "./money.js";

// Sign-up: send the browser's time zone, so "today" starts at the person's own midnight.
const zone = document.getElementById("timezone");
if (zone) {
  try {
    zone.value = Intl.DateTimeFormat().resolvedOptions().timeZone || "";
  } catch {
    zone.value = "";
  }
}

// Money fields: the person types digits, and the field writes the amount in the page's language, with
// the decimals of the currency field it names.
const lang = document.documentElement.lang;
for (const field of document.querySelectorAll("input[data-money]")) {
  const currency = document.getElementById(field.dataset.currency);
  const mask = () => {
    field.value = maskMoney(field.value, decimalsOf(currency ? currency.value.trim().toUpperCase() : ""), lang);
    field.setSelectionRange(field.value.length, field.value.length);
  };
  field.addEventListener("input", mask);
  if (currency) currency.addEventListener("input", () => { if (field.value) mask(); });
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

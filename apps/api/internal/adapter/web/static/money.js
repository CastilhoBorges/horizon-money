// The money mask: the person types digits only, and the field shows the amount as their language writes
// it, filling from the cents up ("123456" reads 1.234,56 in pt-BR and 1,234.56 in en). The server reads
// the same text (decimalText), so the mask only spares the typing.

const separators = {
  "pt-BR": { group: ".", decimal: "," },
  en: { group: ",", decimal: "." },
};

// decimalsOf is how many decimals a currency's minor unit has; two when the browser does not know it.
export function decimalsOf(currency) {
  try {
    return new Intl.NumberFormat("en", { style: "currency", currency }).resolvedOptions().maximumFractionDigits;
  } catch {
    return 2;
  }
}

// maskMoney rewrites typed text as an amount with the given decimals, written the way lang writes
// numbers. A minus sign anywhere makes it negative; everything but digits is dropped. A typed zero
// stays as the zero amount, so an empty account can be entered; deleting from it empties the field.
export function maskMoney(text, decimals, lang, deleting = false) {
  const { group, decimal } = separators[lang] ?? separators.en;
  const sign = text.includes("-") ? "-" : "";
  const typed = text.replace(/\D/g, "");
  const digits = typed.replace(/^0+/, "");
  if (digits === "" && (typed === "" || deleting)) return sign;
  const padded = digits.padStart(decimals + 1, "0");
  const whole = padded.slice(0, padded.length - decimals).replace(/\B(?=(\d{3})+(?!\d))/g, group);
  const cents = padded.slice(padded.length - decimals);
  return sign + whole + (decimals > 0 ? decimal + cents : "");
}

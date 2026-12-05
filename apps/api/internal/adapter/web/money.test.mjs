// The balance field's mask (account pages design §5). Run with node --test; the browser loads the same
// module from /static/money.js.
import assert from "node:assert/strict";
import { test } from "node:test";

import { decimalsOf, maskMoney } from "./static/money.js";

test("digits fill the amount from the cents up, grouped the pt-BR way", () => {
  const cases = [
    ["", ""],
    ["1", "0,01"],
    ["12", "0,12"],
    ["123", "1,23"],
    ["123456", "1.234,56"],
    ["1234567890", "12.345.678,90"],
  ];
  for (const [typed, shown] of cases) assert.equal(maskMoney(typed, 2, "pt-BR"), shown, typed);
});

test("typing on top of a masked amount shifts it, and deleting shifts it back", () => {
  assert.equal(maskMoney("1.234,567", 2, "pt-BR"), "12.345,67");
  assert.equal(maskMoney("1.234,5", 2, "pt-BR", true), "123,45");
});

test("a typed zero stays, so an empty account can be entered", () => {
  assert.equal(maskMoney("0", 2, "pt-BR"), "0,00");
  assert.equal(maskMoney("00", 2, "en"), "0.00");
  assert.equal(maskMoney("0", 0, "pt-BR"), "0");
  assert.equal(maskMoney("-0", 2, "pt-BR"), "-0,00");
});

test("deleting from the zero amount empties the field", () => {
  assert.equal(maskMoney("0,0", 2, "pt-BR", true), "");
  assert.equal(maskMoney("-0,0", 2, "pt-BR", true), "-");
  assert.equal(maskMoney("0,0", 2, "pt-BR"), "0,00"); // not a deletion: a zero typed some other way
});

test("anything but digits and a minus sign is dropped", () => {
  assert.equal(maskMoney("R$ 1a2b3", 2, "pt-BR"), "1,23");
  assert.equal(maskMoney("abc", 2, "pt-BR"), "");
  assert.equal(maskMoney("00012", 2, "pt-BR"), "0,12");
});

test("a minus sign anywhere makes the balance negative", () => {
  assert.equal(maskMoney("-123", 2, "pt-BR"), "-1,23");
  assert.equal(maskMoney("1.234,56-", 2, "pt-BR"), "-1.234,56");
  assert.equal(maskMoney("-", 2, "pt-BR"), "-");
});

test("English groups with commas and separates cents with a point", () => {
  assert.equal(maskMoney("123456", 2, "en"), "1,234.56");
  assert.equal(maskMoney("1", 2, "en"), "0.01");
});

test("the currency's decimals set where the separator goes", () => {
  assert.equal(maskMoney("123456", 0, "pt-BR"), "123.456");
  assert.equal(maskMoney("1234567", 3, "en"), "1,234.567");
});

test("decimalsOf reads each currency's minor unit, and falls back to two", () => {
  assert.equal(decimalsOf("BRL"), 2);
  assert.equal(decimalsOf("brl"), 2);
  assert.equal(decimalsOf("JPY"), 0);
  assert.equal(decimalsOf("KWD"), 3);
  assert.equal(decimalsOf(""), 2);
  assert.equal(decimalsOf("not a code"), 2);
});

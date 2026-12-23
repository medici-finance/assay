// Runs the real static/app.js against the rendered item page's ids and the real answer routes:
// types an answer, presses "Answer & close", prints what the page then shows.
// Usage: node answerpage.js <app.js> <page.html> <server> <cookie>
"use strict";
const fs = require("fs"), vm = require("vm");
const [app, html, server, cookie] = process.argv.slice(2);
const page = fs.readFileSync(html, "utf8"), made = {}, sent = [];
function element() {
  const on = {};
  return { on, dataset: {}, style: {}, textContent: "", value: "", className: "", hidden: false, disabled: false,
    addEventListener: (type, f) => { on[type] = f; }, dispatchEvent() {}, setAttribute() {}, append() {}, replaceChildren() {},
    querySelector: find, querySelectorAll: () => [], contains: () => false, scrollIntoView() {}, getBoundingClientRect: () => ({ top: 0 }) };
}
function find(selector) {
  // The discussion pane reads other routes; it is left out.
  const there = selector === "main.detail" || (selector !== "#discussion" && /^#[\w-]+$/.test(selector) && page.includes(`id="${selector.slice(1)}"`));
  return there ? made[selector] ||= element() : null;
}
for (const [, key, value] of page.match(/<main [^>]*>/)[0].matchAll(/data-([\w-]+)="([^"]*)"/g))
  find("main.detail").dataset[key.replace(/-(.)/g, (_, c) => c.toUpperCase())] = value;
vm.runInNewContext(fs.readFileSync(app, "utf8"), {
  document: { querySelector: find, querySelectorAll: () => [], addEventListener() {}, body: { dataset: {} }, referrer: "" },
  window: { addEventListener() {} }, location: {}, innerHeight: 1, URLSearchParams, setTimeout, clearTimeout, setInterval() {},
  fetch: (url, init) => {
    if (init.method === "POST" && !url.endsWith("/draft")) sent.push(url + "?" + init.body);
    return fetch(server + url, { ...init, headers: { ...init.headers, Cookie: cookie } });
  },
});
async function until(ready) {
  for (let i = 0; i < 200 && !ready(); i++) await new Promise(r => setTimeout(r, 25));
}
(async () => {
  const text = find("#answer-text"), commit = find("#commit"), live = find("#live");
  await until(() => text.readOnly === false);
  text.value = "Keep 30 days.";
  text.on.input();
  if (!commit.disabled) commit.on.click();
  await until(() => live.textContent);
  console.log(JSON.stringify({ sent, live: live.textContent, text: text.value, again: !commit.disabled }));
  process.exit(0);
})();

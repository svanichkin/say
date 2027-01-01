// Offline test of the actual invitation page. Run with node scripts/test-invite-page.mjs.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { runInNewContext } from "node:vm";

const html = readFileSync(new URL("../docs/me/index.html", import.meta.url), "utf8");
const script = html.split("<script>")[1].split("</script>")[0];
const dots = bytes => Array.from(bytes, b => String.fromCharCode(0x2800 + b)).join("");
const address = n => dots(Buffer.alloc(16, n));
const first = address(1) + "." + dots([1, 2]);
const others = [address(2), address(3) + "." + dots([255, 8])];
const secret = Buffer.alloc(16, 8);
const legacy = "~" + secret.toString("base64url");
const name = dots(Buffer.from("Анна"));

for (const pass of ["", legacy, "⣿" + dots(secret)]) {
  for (const devices of [[first], [first, ...others]]) {
    for (const escape of [s => s, encodeURIComponent]) {
      const suffix = devices.slice(1).map(a => "," + a).join("");
      const fragment = escape(first + pass + name + suffix);
      const location = {hash: "#" + fragment, href: "https://example.org/#" + fragment};
      let historyURL;
      const nodes = {};
      const document = {
        documentElement: {},
        createElement: () => ({}),
        getElementById: id => nodes[id] ??= {replaceChildren(...children) {this.children = children;}},
      };
      runInNewContext(script, {
        document, location, navigator: { userAgent: "", language: "en" },
        history: {replaceState(_, __, url) { historyURL = url; }},
        TextDecoder, btoa, setTimeout: fn => fn(),
      });
      const deep = "say:" + first + (pass ? legacy : "") + suffix;
      assert.equal(nodes.callBtn.href, deep);
      assert.equal(location.href, deep);
      assert.equal(nodes.addr.textContent, devices.join(" · "));
      assert.match(nodes.title.children[0].textContent, /Анна/);
      if (pass) assert.equal(historyURL, "https://example.org/#" + first + name + suffix);
    }
  }
}
console.log("Invitation page: 12 cases passed");

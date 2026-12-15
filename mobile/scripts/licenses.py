#!/usr/bin/env python3
"""The licences of what the app is built from, for the system's Settings.

    python3 -I scripts/licenses.py

Writes ios/Say/Settings.bundle: Settings → Say → Licenses, one page with
every Go module linked into the core (and Say's own), its licence's text,
as MIT's, BSD's and Apache's ask to be shown with the app. Run it after the
modules change (scripts/appstore.sh does).
"""

import json
import os
from pathlib import Path
import plistlib
import subprocess

ROOT = Path(__file__).resolve().parents[1]
OWN = ROOT.parent / "third_party"
BUNDLE = ROOT / "ios" / "Say" / "Settings.bundle"
PACKAGES = ["github.com/svanichkin/saycore/api", "github.com/svanichkin/say/menus", "github.com/svanichkin/say/lang", "./menuview", "github.com/svanichkin/say/desk/callview", "./window"]  # the core's as the Makefile's CORE
NAMES = ("license", "licence", "copying", "license.md", "license.txt", "licence.md", "copying.md", "unlicense")


def modules():
    env = dict(os.environ, GOOS="ios", GOARCH="arm64", CGO_ENABLED="1",
               PATH=f"{Path.home()}/go/bin:/opt/homebrew/bin:{os.environ.get('PATH', '')}")
    out = subprocess.run(["go", "list", "-tags", "nobignum", "-deps", "-json=Module", *PACKAGES],
                         cwd=ROOT, env=env, capture_output=True, text=True, check=True).stdout
    seen = {}
    for chunk in out.replace("}\n{", "}\x00{").split("\x00"):
        m = json.loads(chunk).get("Module")
        # say/third_party: Say's own stand-ins, under Say's licence.
        if m and m.get("Dir") and OWN not in Path(m["Dir"]).parents and m["Path"] not in seen:
            seen[m["Path"]] = m["Dir"]
    return sorted(seen.items(), key=lambda kv: kv[0].lower())


def licence(directory):
    for f in sorted(Path(directory).iterdir()):
        if f.name.lower() in NAMES:
            return f.read_text(encoding="utf-8", errors="replace").strip()
    readme = Path(directory) / "README.md"  # a licence given in the README alone (g722)
    if readme.exists():
        text = readme.read_text(encoding="utf-8", errors="replace")
        at = text.lower().find("## license")
        if at >= 0:
            return text[at:].split("\n", 1)[1].strip()
    return None


def main():
    specifiers = []
    for path, directory in modules():
        text = licence(directory)
        if text is None:
            raise SystemExit(f"no licence found for {path} ({directory})")
        specifiers.append({"Type": "PSGroupSpecifier", "Title": path, "FooterText": text})
    BUNDLE.mkdir(parents=True, exist_ok=True)
    with open(BUNDLE / "Licenses.plist", "wb") as f:
        plistlib.dump({"StringsTable": "Licenses", "PreferenceSpecifiers": specifiers}, f)
    with open(BUNDLE / "Root.plist", "wb") as f:
        plistlib.dump({"StringsTable": "Root", "PreferenceSpecifiers": [
            {"Type": "PSChildPaneSpecifier", "Title": "Licenses", "File": "Licenses"},
        ]}, f)
    print(f"{BUNDLE}: {len(specifiers)} modules")


if __name__ == "__main__":
    main()

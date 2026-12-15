#!/usr/bin/env python3
"""Say's store texts (AppStore/metadata/<locale>.json) to App Store Connect.

    python3 AppStore/scripts/upload-metadata.py           # what would change
    python3 AppStore/scripts/upload-metadata.py --apply   # change it
    ... --mac                                             # the Mac's version

Each file is one localization: name, subtitle and privacyPolicyUrl go to the
app's information (shared by its versions), description, keywords,
promotionalText, supportUrl, marketingUrl and whatsNew to the iOS (--mac:
the Mac's) version being prepared, its version string made the app's (say's last tag). A
localization missing in App Store Connect is made; a field already as the
file has it is left. What's New is not sent for the first version (Apple
takes none).
"""

import json
from pathlib import Path
import subprocess
import sys

sys.path.insert(0, str(Path(__file__).resolve().parent))
from asc import default_client

BUNDLE = "ru.at.say"
METADATA = Path(__file__).resolve().parents[1] / "metadata"
INFO_FIELDS = ("name", "subtitle", "privacyPolicyUrl")
VERSION_FIELDS = ("description", "keywords", "promotionalText", "supportUrl", "marketingUrl", "whatsNew")
LIMITS = {"name": 30, "subtitle": 30, "keywords": 100, "promotionalText": 170, "description": 4000, "whatsNew": 4000}
EDITABLE = {"PREPARE_FOR_SUBMISSION", "DEVELOPER_REJECTED", "REJECTED", "METADATA_REJECTED", "WAITING_FOR_REVIEW", "INVALID_BINARY"}


def texts():
    out = {}
    for path in sorted(METADATA.glob("*.json")):
        data = json.loads(path.read_text(encoding="utf-8"))
        for field, limit in LIMITS.items():
            if len(data.get(field, "")) > limit:
                sys.exit(f"{path.name}: {field} is {len(data[field])} characters, more than {limit}")
        out[path.stem] = data
    return out


def version_string():
    tag = subprocess.run(["git", "-C", str(Path(__file__).resolve().parents[3]), "describe", "--tags", "--abbrev=0"],
                         capture_output=True, text=True, check=True).stdout.strip()
    return tag.removeprefix("v")


def sync(c, apply, kind, path, parent_rel, parent_id, locs, want, fields):
    """Brings the localizations of one parent (an appInfo or an appStoreVersion) to want."""
    have = {l["attributes"]["locale"]: l for l in locs}
    for locale, data in want.items():
        attrs = {f: data[f] for f in fields if data.get(f)}
        if locale not in have:
            print(f"+ {kind} {locale}: {', '.join(attrs)}")
            if apply:
                c.request("POST", f"/v1/{path}", {"data": {"type": path, "attributes": {"locale": locale, **attrs},
                                                            "relationships": {parent_rel: {"data": {"type": parent_rel + "s", "id": parent_id}}}}})
            continue
        changed = {f: v for f, v in attrs.items() if have[locale]["attributes"].get(f) != v}
        if changed:
            print(f"~ {kind} {locale}: {', '.join(changed)}")
            if apply:
                c.request("PATCH", f"/v1/{path}/{have[locale]['id']}",
                          {"data": {"type": path, "id": have[locale]["id"], "attributes": changed}})


def main():
    apply = "--apply" in sys.argv[1:]
    platform = "MAC_OS" if "--mac" in sys.argv[1:] else "IOS"
    want = texts()
    c = default_client()
    apps = c.request("GET", f"/v1/apps?filter[bundleId]={BUNDLE}")["data"]
    if not apps:
        sys.exit(f"no app {BUNDLE} in App Store Connect")
    app = apps[0]
    print(f"{app['attributes']['name']} ({BUNDLE}), primary {app['attributes']['primaryLocale']}" + ("" if apply else "; nothing sent (--apply sends)"))

    # The app's information being prepared: name, subtitle, privacy policy
    # (shared by the platforms: sent with the iPhone's).
    infos = c.all_pages(f"/v1/apps/{app['id']}/appInfos")
    info = next((i for i in infos if i["attributes"].get("appStoreState") in EDITABLE or i["attributes"].get("state") in ("PREPARE_FOR_SUBMISSION", "DEVELOPER_REJECTED", "REJECTED")), infos[0])
    if platform == "IOS":
        sync(c, apply, "info", "appInfoLocalizations", "appInfo", info["id"],
             c.all_pages(f"/v1/appInfos/{info['id']}/appInfoLocalizations"), want, INFO_FIELDS)

    # The platform's version being prepared, its string the app's.
    versions = c.all_pages(f"/v1/apps/{app['id']}/appStoreVersions?filter[platform]={platform}")
    version = next((v for v in versions if v["attributes"]["appStoreState"] in EDITABLE), None)
    string = version_string()
    if version is None:
        sys.exit(f"no {platform} version being prepared: make one in App Store Connect (+ Version)")
    if version["attributes"]["versionString"] != string:
        print(f"~ version {version['attributes']['versionString']} -> {string}")
        if apply:
            c.request("PATCH", f"/v1/appStoreVersions/{version['id']}",
                      {"data": {"type": "appStoreVersions", "id": version["id"], "attributes": {"versionString": string}}})
    first = len(versions) == 1
    fields = tuple(f for f in VERSION_FIELDS if not (first and f == "whatsNew"))
    sync(c, apply, "version", "appStoreVersionLocalizations", "appStoreVersion", version["id"],
         c.all_pages(f"/v1/appStoreVersions/{version['id']}/appStoreVersionLocalizations"), want, fields)


if __name__ == "__main__":
    main()

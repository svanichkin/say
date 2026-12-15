#!/usr/bin/env python3
"""Say's screenshots (PNGs of a 6.9" iPhone, a 13" iPad or a Mac, told by their
size) to the version being prepared in App Store Connect (iOS's, a Mac's to
macOS's), its primary localization's (the others show
them too while they have none of their own).

    python3 AppStore/scripts/upload-screenshots.py DIR            # what would change
    python3 AppStore/scripts/upload-screenshots.py DIR --apply    # change it

DIR holds the shots as 1-*.png, 2-*.png, ... (their order in the store; the
pictures themselves are kept outside git). The set's shots there are
replaced by these.
"""

import hashlib
from pathlib import Path
import struct
import sys
from urllib.request import Request, urlopen

sys.path.insert(0, str(Path(__file__).resolve().parent))
from asc import default_client

BUNDLE = "ru.at.say"
DISPLAYS = {(1320, 2868): "APP_IPHONE_67", (2064, 2752): "APP_IPAD_PRO_3GEN_129", (1800, 2880): "APP_DESKTOP"}  # 6.9", 13", a Mac; upright or on their side
EDITABLE = {"PREPARE_FOR_SUBMISSION", "DEVELOPER_REJECTED", "REJECTED", "METADATA_REJECTED", "WAITING_FOR_REVIEW", "INVALID_BINARY"}


def shots(folder):
    files = sorted(p for p in Path(folder).glob("*.png") if p.name.split("-", 1)[0].isdigit())
    if not files:
        sys.exit(f"no 1-*.png ... in {folder}")
    return sorted(files, key=lambda p: int(p.name.split("-", 1)[0]))


def display(files):
    """The set the shots go to: all of them one device's."""
    kinds = {DISPLAYS.get(tuple(sorted(struct.unpack(">II", p.read_bytes()[16:24])))) for p in files}
    if len(kinds) != 1 or None in kinds:
        sys.exit(f"not all 1320x2868, 2064x2752 or 2880x1800: {kinds}")
    return kinds.pop()


def upload(c, set_id, path):
    data = path.read_bytes()
    shot = c.request("POST", "/v1/appScreenshots", {"data": {
        "type": "appScreenshots",
        "attributes": {"fileName": path.name, "fileSize": len(data)},
        "relationships": {"appScreenshotSet": {"data": {"type": "appScreenshotSets", "id": set_id}}},
    }})["data"]
    for op in shot["attributes"]["uploadOperations"]:
        part = data[op["offset"]:op["offset"] + op["length"]]
        headers = {h["name"]: h["value"] for h in op.get("requestHeaders", [])}
        with urlopen(Request(op["url"], data=part, headers=headers, method=op["method"]), timeout=120):
            pass
    c.request("PATCH", f"/v1/appScreenshots/{shot['id']}", {"data": {
        "type": "appScreenshots", "id": shot["id"],
        "attributes": {"uploaded": True, "sourceFileChecksum": hashlib.md5(data).hexdigest()},
    }})


def main():
    args = [a for a in sys.argv[1:] if a != "--apply"]
    apply = "--apply" in sys.argv[1:]
    if len(args) != 1:
        sys.exit(__doc__)
    files = shots(args[0])
    kind = display(files)
    c = default_client()
    app = c.request("GET", f"/v1/apps?filter[bundleId]={BUNDLE}")["data"][0]
    primary = app["attributes"]["primaryLocale"]
    platform = "MAC_OS" if kind == "APP_DESKTOP" else "IOS"
    versions = c.all_pages(f"/v1/apps/{app['id']}/appStoreVersions?filter[platform]={platform}")
    version = next((v for v in versions if v["attributes"]["appStoreState"] in EDITABLE), None)
    if version is None:
        sys.exit(f"no {platform} version being prepared")
    locs = c.all_pages(f"/v1/appStoreVersions/{version['id']}/appStoreVersionLocalizations")
    loc = next(l for l in locs if l["attributes"]["locale"] == primary)
    sets = c.all_pages(f"/v1/appStoreVersionLocalizations/{loc['id']}/appScreenshotSets")
    shot_set = next((s for s in sets if s["attributes"]["screenshotDisplayType"] == kind), None)
    old = c.all_pages(f"/v1/appScreenshotSets/{shot_set['id']}/appScreenshots") if shot_set else []
    print(f"{platform} {version['attributes']['versionString']} {primary} {kind}: {len(old)} there -> {', '.join(p.name for p in files)}"
          + ("" if apply else "; nothing sent (--apply sends)"))
    if not apply:
        return
    if shot_set is None:
        shot_set = c.request("POST", "/v1/appScreenshotSets", {"data": {
            "type": "appScreenshotSets", "attributes": {"screenshotDisplayType": kind},
            "relationships": {"appStoreVersionLocalization": {"data": {"type": "appStoreVersionLocalizations", "id": loc["id"]}}},
        }})["data"]
    for s in old:
        c.request("DELETE", f"/v1/appScreenshots/{s['id']}")
    for p in files:
        upload(c, shot_set["id"], p)
        print(f"+ {p.name}")


if __name__ == "__main__":
    main()

#!/usr/bin/env python3
"""Sends the version being prepared to App Review: the newest build of its
version string processed (scripts/appstore.sh, macstore.sh with UPLOAD=1)
chosen for it, then the version submitted.

    python3 -I AppStore/scripts/submit.py [--mac] [--again] [--apply]

--again: a version already waiting for review is taken back first (its
submission cancelled) and sent again with the newest build.

Without --apply it only tells what it would do. A build still processing:
it says so and waits (up to half an hour)."""

from pathlib import Path
import sys
import time

sys.path.insert(0, str(Path(__file__).resolve().parent))
from asc import default_client

BUNDLE = "ru.at.say"
EDITABLE = ("PREPARE_FOR_SUBMISSION", "DEVELOPER_REJECTED", "REJECTED", "METADATA_REJECTED", "INVALID_BINARY")


def newest_build(c, app, platform, string):
    """The newest build of string for platform: (id, its number, state)."""
    builds = c.request("GET", f"/v1/builds?filter[app]={app}&filter[preReleaseVersion.version]={string}"
                              f"&filter[preReleaseVersion.platform]={platform}&sort=-uploadedDate&limit=1")["data"]
    if not builds:
        return None
    b = builds[0]
    return b["id"], b["attributes"]["version"], b["attributes"]["processingState"]


def withdrawn(c, app, platform, versions, apply):
    """--again: the version waiting for review taken back (its submission
    cancelled), to be sent with the newest build; it, once editable again."""
    waiting = next((v for v in versions if v["attributes"]["appStoreState"] == "WAITING_FOR_REVIEW"), None)
    if waiting is None:
        return None
    subs = [s for s in c.all_pages(f"/v1/reviewSubmissions?filter[app]={app}&filter[platform]={platform}")
            if s["attributes"]["state"] == "WAITING_FOR_REVIEW"]
    print(f"{platform} {waiting['attributes']['versionString']}: waiting for review, " +
          ("taken back" if apply else "would be taken back"))
    if not apply:
        return waiting
    for s in subs:
        c.request("PATCH", f"/v1/reviewSubmissions/{s['id']}", {"data": {"type": "reviewSubmissions", "id": s["id"],
                                                                       "attributes": {"canceled": True}}})
    for _ in range(60):
        v = c.request("GET", f"/v1/appStoreVersions/{waiting['id']}")["data"]
        if v["attributes"]["appStoreState"] in EDITABLE:
            return v
        time.sleep(10)
    sys.exit(f"{platform}: still not editable after cancelling")


def main():
    apply = "--apply" in sys.argv[1:]
    platform = "MAC_OS" if "--mac" in sys.argv[1:] else "IOS"
    c = default_client()
    app = c.request("GET", f"/v1/apps?filter[bundleId]={BUNDLE}")["data"][0]["id"]
    versions = c.all_pages(f"/v1/apps/{app}/appStoreVersions?filter[platform]={platform}")
    version = next((v for v in versions if v["attributes"]["appStoreState"] in EDITABLE), None)
    if version is None and "--again" in sys.argv[1:]:
        version = withdrawn(c, app, platform, versions, apply)
    if version is None:
        sys.exit(f"{platform}: no version being prepared")
    string = version["attributes"]["versionString"]
    print(f"{platform} {string}: {version['attributes']['appStoreState']}")

    for _ in range(60):
        build = newest_build(c, app, platform, string)
        if build is None:
            sys.exit(f"{platform} {string}: no build uploaded")
        if build[2] != "PROCESSING" or not apply:
            break
        print(f"build {build[1]} processing, waiting")
        time.sleep(30)
    bid, number, state = build
    print(f"build {number}: {state}")
    if state != "VALID":
        sys.exit("" if not apply and state == "PROCESSING" else f"build {number} is {state}")
    if not apply:
        print("nothing sent (--apply chooses the build and submits)")
        return

    c.request("PATCH", f"/v1/appStoreVersions/{version['id']}/relationships/build",
              {"data": {"type": "builds", "id": bid}})
    # Export compliance: Say's encryption is exempt (Info.plist's
    # ITSAppUsesNonExemptEncryption = NO); asked here when the build has none.
    attrs = c.request("GET", f"/v1/builds/{bid}")["data"]["attributes"]
    if attrs.get("usesNonExemptEncryption") is None:
        c.request("PATCH", f"/v1/builds/{bid}", {"data": {"type": "builds", "id": bid,
                                                         "attributes": {"usesNonExemptEncryption": False}}})
    # A submission of the platform still open (not sent) takes the version;
    # else a new one.
    open_ = [s for s in c.all_pages(f"/v1/reviewSubmissions?filter[app]={app}&filter[platform]={platform}")
             if s["attributes"]["state"] in ("READY_FOR_REVIEW",)]
    if open_:
        sub = open_[0]["id"]
    else:
        sub = c.request("POST", "/v1/reviewSubmissions", {"data": {"type": "reviewSubmissions",
            "attributes": {"platform": platform},
            "relationships": {"app": {"data": {"type": "apps", "id": app}}}}})["data"]["id"]
    items = c.all_pages(f"/v1/reviewSubmissions/{sub}/items")
    if not items:
        c.request("POST", "/v1/reviewSubmissionItems", {"data": {"type": "reviewSubmissionItems",
            "relationships": {"reviewSubmission": {"data": {"type": "reviewSubmissions", "id": sub}},
                              "appStoreVersion": {"data": {"type": "appStoreVersions", "id": version["id"]}}}}})
    c.request("PATCH", f"/v1/reviewSubmissions/{sub}", {"data": {"type": "reviewSubmissions", "id": sub,
                                                                "attributes": {"submitted": True}}})
    print(f"{platform} {string} ({number}) sent to App Review")


if __name__ == "__main__":
    main()

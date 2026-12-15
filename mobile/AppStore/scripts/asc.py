"""App Store Connect API client (as Morse's): Say's metadata scripts."""

import base64
import json
import os
from pathlib import Path
import subprocess
import time
from urllib.error import HTTPError, URLError
from urllib.parse import urlparse
from urllib.request import Request, urlopen


API_ROOT = "https://api.appstoreconnect.apple.com"
# The account's identifiers, outside the repository (SAY_ASC_* override them).
IDS = Path(__file__).resolve().parents[4] / "keys" / "asc.json"


def b64url(value):
    return base64.urlsafe_b64encode(value).rstrip(b"=").decode("ascii")


def der_length(data, index):
    first = data[index]
    index += 1
    if first < 128:
        return first, index
    count = first & 0x7F
    if count == 0 or count > 4:
        raise ValueError("Invalid ECDSA signature length")
    return int.from_bytes(data[index:index + count], "big"), index + count


def jose_signature(der):
    """Convert OpenSSL's ASN.1 ECDSA signature to the 64-byte JWT format."""
    if not der or der[0] != 0x30:
        raise ValueError("Invalid ECDSA signature")
    sequence_length, index = der_length(der, 1)
    sequence_end = index + sequence_length
    integers = []
    for _ in range(2):
        if index >= len(der) or der[index] != 0x02:
            raise ValueError("Invalid ECDSA signature integer")
        length, index = der_length(der, index + 1)
        integers.append(int.from_bytes(der[index:index + length], "big"))
        index += length
    if index != sequence_end or sequence_end != len(der):
        raise ValueError("Invalid ECDSA signature trailing bytes")
    return b"".join(number.to_bytes(32, "big") for number in integers)


class AppStoreClient:
    def __init__(self, key_id, issuer_id, key_file):
        self.key_id = key_id
        self.issuer_id = issuer_id
        self.key_file = key_file
        self.token = None
        self.token_expiry = 0

    def authorization(self):
        now = int(time.time())
        if self.token and now < self.token_expiry - 60:
            return "Bearer " + self.token

        self.token_expiry = now + 900
        header = {"alg": "ES256", "kid": self.key_id, "typ": "JWT"}
        claims = {
            "iss": self.issuer_id,
            "iat": now,
            "exp": self.token_expiry,
            "aud": "appstoreconnect-v1",
        }
        encoded = ".".join(
            b64url(json.dumps(part, separators=(",", ":")).encode("utf-8"))
            for part in (header, claims)
        )
        result = subprocess.run(
            ["openssl", "dgst", "-sha256", "-sign", str(self.key_file)],
            input=encoded.encode("ascii"), capture_output=True, check=True,
        )
        self.token = encoded + "." + b64url(jose_signature(result.stdout))
        return "Bearer " + self.token

    def request(self, method, path, payload=None):
        url = path if path.startswith("https://") else API_ROOT + path
        if urlparse(url).hostname != "api.appstoreconnect.apple.com":
            raise ValueError("Refusing to send an API token to another host")
        body = None if payload is None else json.dumps(payload).encode("utf-8")
        # A screenshot reservation must not be blindly retried: a failed HTTP
        # response may still have created an asset. A conflicting set creation
        # after a delete is safe to retry.
        retry_set_conflict = method == "POST" and path == "/v1/appScreenshotSets"
        attempts = 5 if method != "POST" or retry_set_conflict else 1
        for attempt in range(attempts):
            headers = {"Authorization": self.authorization(), "Accept": "application/json"}
            if body is not None:
                headers["Content-Type"] = "application/json"
            request = Request(url, data=body, headers=headers, method=method)
            try:
                with urlopen(request, timeout=90) as response:
                    raw = response.read()
                    return json.loads(raw) if raw else {}
            except HTTPError as error:
                message = error.read().decode("utf-8", errors="replace")
                retryable = (429, 500, 502, 503, 504)
                if retry_set_conflict:
                    retryable += (409,)
                if error.code not in retryable or attempt == attempts - 1:
                    raise RuntimeError(f"{method} {url}: HTTP {error.code}: {message}") from error
            except URLError:
                if attempt == attempts - 1:
                    raise
            time.sleep(min(2 ** attempt, 16))
        raise RuntimeError(f"{method} {url} failed")

    def all_pages(self, path):
        items = []
        while path:
            response = self.request("GET", path)
            items.extend(response.get("data", []))
            path = response.get("links", {}).get("next")
        return items


def default_client():
    """The account's API key; SAY_ASC_* variables override it."""
    ids = json.loads(IDS.read_text()) if IDS.exists() else {}
    key_id = os.environ.get("SAY_ASC_KEY_ID") or ids["key_id"]
    return AppStoreClient(
        key_id,
        os.environ.get("SAY_ASC_ISSUER_ID") or ids["issuer_id"],
        Path(os.environ.get(
            "SAY_ASC_KEY_FILE",
            str(Path.home() / f".appstoreconnect/private_keys/AuthKey_{key_id}.p8"),
        )),
    )

# App Store

What goes to App Store Connect for Say on iPhone and iPad, but the app
itself (`scripts/appstore.sh` builds and uploads that).

```
metadata/<locale>.json   one localization: name, subtitle, privacyPolicyUrl
                         (the app's information), description, keywords,
                         promotionalText, supportUrl, marketingUrl, whatsNew
                         (the version being prepared)
scripts/asc.py           the App Store Connect API client (Morse's)
scripts/upload-metadata.py
```

The API key is `~/.appstoreconnect/private_keys/AuthKey_<key id>.p8`, its ids
in `keys/asc.json` beside the repository; `SAY_ASC_KEY_ID`, `SAY_ASC_ISSUER_ID` and
`SAY_ASC_KEY_FILE` override it.

## Releasing

1. `UPLOAD=1 bash scripts/appstore.sh`: the core, the licences page, a
   Release archive signed by the account in Xcode, sent to App Store
   Connect. The version is say's last tag, the build the time.
2. `python3 -I AppStore/scripts/upload-metadata.py` shows what the texts
   would change; `--apply` sends them (and makes the version's string say's
   tag).
3. In App Store Connect, once: the screenshots (6.9" iPhone, 13" iPad), App
   Privacy (Data Not Collected; see below), the age rating, the price, the
   export compliance (standard encryption: Yggdrasil's, Go's), the review
   notes; then the build chosen and Submit for Review.

## Privacy

Say collects nothing for its developer: calls, chats and contacts go device
to device ([PRIVACY.md](https://github.com/svanichkin/say/blob/main/PRIVACY.md)).
The relay that wakes phones keeps an address and its push token, used only
to deliver the push: in App Privacy that is not "collected" (used only to
provide the function, not linked to anyone). `ios/Say/PrivacyInfo.xcprivacy`
says the same and gives Apple the reasons for the APIs it asks about.

## Review notes

Say needs a second Say to call. For the reviewer: the address of a Say
kept running for review goes in the notes, with what to try (call it from
the Call tab, a video call, the chat).

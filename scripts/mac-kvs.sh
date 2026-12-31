# Sourced by macos-app.sh and notarize.sh. An application with a restricted
# entitlement needs a profile for its signing identity (development or release).
prepare_kvs() {
    kvs_app=$1
    kvs_profile=$2
    kvs_entitlements=$3
    cp "${SAY_ENTITLEMENTS_PATH:-scripts/say.entitlements}" "$kvs_entitlements"
    cp "$kvs_profile" "$kvs_app/Contents/embedded.provisionprofile"
    plutil -replace SayCloudPreferences -bool YES "$kvs_app/Contents/Info.plist"
    /usr/libexec/PlistBuddy -c 'Add :com.apple.application-identifier string 9T562547W8.io.github.svanichkin.say' "$kvs_entitlements"
    /usr/libexec/PlistBuddy -c 'Add :com.apple.developer.team-identifier string 9T562547W8' "$kvs_entitlements"
    /usr/libexec/PlistBuddy -c 'Add :com.apple.developer.ubiquity-kvstore-identifier string 9T562547W8.ru.at.say' "$kvs_entitlements"
}

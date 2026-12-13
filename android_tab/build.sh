#!/bin/sh
# Builds dot! for Android tablets: android_tab/build/dot-android-tab.apk
#
#   ./android_tab/build.sh                     # arm64 (almost every tablet)
#   ARCH=arm64,amd64 ./android_tab/build.sh    # also the x86-64 emulator
#
# Signing: every release must be signed with the same key, or Android won't
# install it as an update. Give the release key with
#   DOT_ANDROID_KEYSTORE=~/.dot-android/dot-release.jks
#   DOT_ANDROID_KEYSTORE_PASS=…   (or the file ~/.dot-android/keystore-password)
# It is found there by default. Without one, the APK gets a throwaway key: fine
# to try, but it can't be updated by a release later.
#
# Needs: Go, Java 17+ and the Android SDK with build-tools 35+, a platform and
# the NDK, e.g.
#   sdkmanager "platform-tools" "platforms;android-34" "build-tools;35.0.0" "ndk;27.2.12479018"
# ANDROID_HOME defaults to ~/Library/Android/sdk (macOS) or ~/Android/Sdk.
#
# Install on a tablet with USB debugging on:
#   adb install -r android_tab/build/dot-android-tab.apk
set -eu
cd "$(dirname "$0")/.."
VERSION=${VERSION:-$(git describe --tags --abbrev=0 2>/dev/null | sed -E 's/^v//;s/[-+].*//')}
VERSION=${VERSION:-0.0.1}
ARCH=${ARCH:-arm64}
if [ -z "${ANDROID_HOME:-}" ]; then
	for d in "$HOME/Library/Android/sdk" "$HOME/Android/Sdk"; do
		[ -d "$d" ] && ANDROID_HOME=$d && break
	done
fi
export ANDROID_HOME
if [ -z "${ANDROID_NDK_ROOT:-}" ] && [ -d "$ANDROID_HOME/ndk" ]; then
	ANDROID_NDK_ROOT="$ANDROID_HOME/ndk/$(ls "$ANDROID_HOME/ndk" | sort -V | tail -1)"
fi
export ANDROID_NDK_ROOT
platform=$(ls -d "$ANDROID_HOME"/platforms/android-* | sort -V | tail -1)
mkdir -p android_tab/build

# The Java helper that hands an update to Android's installer, as a jar in
# the main package's folder (gogio adds jars it finds there to the app).
jdir=$(mktemp -d)
set -- android_tab/java/app/dot/*.java
tablet_tags="dottablet"
# Private note vault is opt-in until Android 11+ device authentication is verified.
if [ "${DOT_TABLET_PRIVATE_VAULT:-0}" = 1 ]; then
    export DOT_TABLET_PRIVATE_VAULT
    set -- "$@" android_tab/vault-java/app/dot/*.java
    tablet_tags="$tablet_tags,tabletvault"
fi
if [ "${DOT_TABLET_PREDICTION:-0}" = 1 ]; then
	tablet_tags="$tablet_tags,tabletinkprediction"
fi
if [ "${DOT_TABLET_DIAGNOSTICS:-0}" = 1 ]; then
	set -- "$@" android_tab/debug-java/app/dot/*.java
	tablet_tags="$tablet_tags,tabletdebug"
fi
# Use an opt-in build so the normal APK never bundles the OCR model or code.
rm -f android_tab/tablet-ocr.jar
classpath=$platform/android.jar
if [ "${DOT_TABLET_OCR:-0}" = 1 ]; then
	DOT_TABLET_OCR_DIR=$(cd android_tab/build && pwd)/ocr
	export DOT_TABLET_OCR_DIR
	DOT_TABLET_OCR_NOTICES=$(pwd)/android_tab
	export DOT_TABLET_OCR_NOTICES
	python3 android_tab/prepare_ocr.py "$DOT_TABLET_OCR_DIR"
	cp "$DOT_TABLET_OCR_DIR/tess.jar" android_tab/tablet-ocr.jar
	classpath="$classpath:$DOT_TABLET_OCR_DIR/tess.jar"
	set -- "$@" android_tab/ocr-java/app/dot/*.java
	tablet_tags="$tablet_tags,tabletocr"
	trap 'rm -f android_tab/tablet-ocr.jar' EXIT
else
	unset DOT_TABLET_OCR_DIR DOT_TABLET_OCR_NOTICES
fi
javac -nowarn --release 11 -classpath "$classpath" -d "$jdir" "$@"
jar cf android_tab/installer.jar -C "$jdir" .
rm -rf "$jdir"

# Build the Android packager from source.
(cd android_tab/gogio && go build -o ../build/gogio .)

# Signing.
key=${DOT_ANDROID_KEYSTORE:-$HOME/.dot-android/dot-release.jks}
sign=""
if [ -f "$key" ]; then
	if [ -z "${DOT_ANDROID_KEYSTORE_PASS:-}" ] && [ -f "$(dirname "$key")/keystore-password" ]; then
		DOT_ANDROID_KEYSTORE_PASS=$(cat "$(dirname "$key")/keystore-password")
	fi
	export GOGIO_SIGNPASS="$DOT_ANDROID_KEYSTORE_PASS"
	sign="-signkey $key"
elif [ -n "${DOT_ANDROID_REQUIRE_KEY:-}" ]; then
	echo "No release key at $key, and one is required (a release must be updatable)." >&2
	exit 1
else
	echo "No release key at $key: signing with a throwaway key (can't be updated later)." >&2
fi

# Android's version code: 0.15.2 → 1502.
IFS=. read -r major minor patch <<V
$VERSION
V
code=$((major * 10000 + minor * 100 + ${patch:-0}))
# The Files picker needs an explicit MIME type for .md on older tablets.
export DOT_TABLET_TEXT_EXPORT=1
# shellcheck disable=SC2086 # $sign is two words or none
android_tab/build/gogio -target android -arch "$ARCH" -minsdk 28 -targetsdk 34 \
	-name "dot for tablet" -appid app.dot.tablet -version "$VERSION.$code" $sign \
	-tags "$tablet_tags" -icon android_tab/appicon.png -adaptive-res android_tab/launcher \
	-ldflags "-s -w -X dot/internal/update.Version=$VERSION" \
	-o android_tab/build/dot-android-tab.apk ./android_tab
echo "Built android_tab/build/dot-android-tab.apk ($(du -h android_tab/build/dot-android-tab.apk | cut -f1), $ARCH, v$VERSION)"

#!/bin/sh
# Pins the base image of every lab to an exact version (its digest), so a lab built next year starts
# from the same system as today. Run it to move all labs to the current images, then test them:
#   scripts/pin-base-images.sh && go run ./cmd/labtest -rebuild
set -eu
cd "$(dirname "$0")/.."
files=$(find content/labs -name Dockerfile)
# shellcheck disable=SC2086
for ref in $(sed -nE 's/^FROM ([^ @]+).*/\1/p' $files | sort -u); do
  digest=$(docker buildx imagetools inspect "$ref" --format '{{.Manifest.Digest}}')
  echo "$ref $digest"
  # shellcheck disable=SC2086
  sed -i -E "s#^FROM $ref(@sha256:[0-9a-f]+)?( |\$)#FROM $ref@$digest\2#" $files
done

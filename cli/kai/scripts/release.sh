#!/usr/bin/env bash
# kai — manual local release to internal COS.
#
# Usage:
#   ./cli/kai/scripts/release.sh v0.3.1         # real release
#   ./cli/kai/scripts/release.sh --dry-run      # local build only, no tag, no upload
#
# Prereqs (real release):
#   brew install goreleaser awscli
#   set -x COS_SECRET_ID  ...    # fish
#   set -x COS_SECRET_KEY ...    # fish
#   # (bash/zsh: export instead)

set -euo pipefail

DRY_RUN=0
if [[ "${1:-}" == "--dry-run" ]]; then
  DRY_RUN=1
  shift || true
fi

VERSION="${1:-}"
if [[ $DRY_RUN -eq 0 ]]; then
  if [[ -z "$VERSION" || "$VERSION" != v* ]]; then
    echo "Usage: $0 [--dry-run] vX.Y.Z" >&2
    exit 1
  fi
fi

REPO_ROOT=$(cd "$(dirname "$0")/../../.." && pwd)
cd "$REPO_ROOT"

ENDPOINT=https://cos.ap-guangzhou.myqcloud.com
BUCKET=frontend-test-1253263065
PREFIX=tools/kai
CDN=https://test-cdn-frontend.ksher.cn

if [[ $DRY_RUN -eq 1 ]]; then
  command -v goreleaser >/dev/null \
    || { echo "release: goreleaser not found in PATH" >&2; exit 1; }
  echo "release: dry run — local build only, no tag, no upload"
  goreleaser release --snapshot --clean --skip=publish
  cat <<EOF

Dry run complete. Artifacts in: dist/
  ls dist/*.tar.gz dist/checksums.txt
  tar -tzf dist/kai_darwin_arm64.tar.gz
EOF
  exit 0
fi

: "${COS_SECRET_ID:?COS_SECRET_ID is not set}"
: "${COS_SECRET_KEY:?COS_SECRET_KEY is not set}"
export AWS_ACCESS_KEY_ID="$COS_SECRET_ID"
export AWS_SECRET_ACCESS_KEY="$COS_SECRET_KEY"
export AWS_DEFAULT_REGION=ap-guangzhou
# COS rejects path-style; aws-cli defaults to path under custom endpoints,
# and AWS_S3_ADDRESSING_STYLE isn't honored — must go through a config file.
AWS_CONFIG_TMP=$(mktemp)
trap 'rm -f "$AWS_CONFIG_TMP"' EXIT
printf '[default]\ns3 =\n    addressing_style = virtual\n' > "$AWS_CONFIG_TMP"
export AWS_CONFIG_FILE="$AWS_CONFIG_TMP"

for tool in goreleaser aws git; do
  command -v "$tool" >/dev/null || { echo "release: $tool not found in PATH" >&2; exit 1; }
done

if [[ -n "$(git status --porcelain)" ]]; then
  echo "release: working tree is dirty; commit or stash first." >&2
  exit 1
fi

if git rev-parse "$VERSION" >/dev/null 2>&1; then
  echo "release: tag $VERSION already exists locally; skipping tag step."
else
  git tag -a "$VERSION" -m "release $VERSION"
fi

echo "release: running goreleaser..."
goreleaser release --clean

echo "release: writing $PREFIX/latest/VERSION pointer..."
printf '%s' "$VERSION" | aws --endpoint-url="$ENDPOINT" s3 cp - \
  "s3://$BUCKET/$PREFIX/latest/VERSION" \
  --content-type "text/plain" \
  --cache-control "no-cache, max-age=0"

echo "release: uploading install.sh..."
aws --endpoint-url="$ENDPOINT" s3 cp \
  cli/kai/scripts/install.sh \
  "s3://$BUCKET/$PREFIX/install.sh" \
  --content-type "text/x-shellscript" \
  --cache-control "no-cache, max-age=0"

echo "release: uploading uninstall.sh..."
aws --endpoint-url="$ENDPOINT" s3 cp \
  cli/kai/scripts/uninstall.sh \
  "s3://$BUCKET/$PREFIX/uninstall.sh" \
  --content-type "text/x-shellscript" \
  --cache-control "no-cache, max-age=0"

cat <<EOF

Released $VERSION
  Archives : $CDN/$PREFIX/$VERSION/
  Latest   : $CDN/$PREFIX/latest/
  Install  : curl -fsSL $CDN/$PREFIX/install.sh | bash

Next:
  git push --follow-tags
  # If CDN caches latest/VERSION or install.sh, purge them in COS console.
EOF

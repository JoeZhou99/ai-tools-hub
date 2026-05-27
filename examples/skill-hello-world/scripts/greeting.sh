#!/usr/bin/env bash
# Trivial helper script bundled with the skill payload to prove that arbitrary
# files in the skill directory survive the publish → install round-trip.
set -euo pipefail
echo "hello from kai skill: ${1:-world}"

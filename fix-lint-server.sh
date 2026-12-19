#!/usr/bin/env bash
# fix-lint-server.sh — clears the environments-server lint findings that are
# safe to fix mechanically, and prints the two that need a human decision.
# Run from the repo root: bash fix-lint-server.sh
# Every edit is content-matched; if a pattern isn't found it warns and skips.
# Review with `git diff` before committing.

set -euo pipefail

if [ ! -f go.mod ] || [ ! -f magefile.go ]; then
  echo "Run this from the environments-server repo root." >&2
  exit 1
fi

ok=0; skipped=0

# delete_func FILE NAME — removes a top-level func (plus its doc comment)
# from `func NAME(` through the first closing `}` at column 0.
delete_func() {
  local file="$1" name="$2"
  if [ ! -f "$file" ]; then
    echo "SKIP  delete $name — $file not found"; skipped=$((skipped+1)); return
  fi
  if ! grep -qE "^func ${name}\(" "$file"; then
    echo "SKIP  delete $name — not found in $file"; skipped=$((skipped+1)); return
  fi
  NAME="$name" perl -0pi -e '
    my $n = $ENV{NAME};
    s{(?:^//[^\n]*\n)*^func \Q$n\E\(.*?^\}\n\n?}{}ms;
  ' "$file"
  echo "OK    deleted $name from $file"; ok=$((ok+1))
}

# ── errcheck: health.go w.Write ────────────────────────────────────────────
if grep -qE '^\s*w\.Write\(\[\]byte\(`\{"status":"ok"' handlers/health.go 2>/dev/null; then
  perl -pi -e 's/^(\s*)w\.Write\((\[\]byte\(`\{"status":"ok".*)$/$1_, _ = w.Write($2/' handlers/health.go
  echo "OK    health.go: w.Write result explicitly discarded"; ok=$((ok+1))
else
  echo "SKIP  health.go: w.Write pattern not found"; skipped=$((skipped+1))
fi

# ── unused: duplicate platform helpers (no callers anywhere) ───────────────
for f in handlers/platform.go pkg/helpers/helpers.go; do
  delete_func "$f" isPlatformDependency
  delete_func "$f" filterPlatformDependencies
done

# handlers/platform.go may now hold nothing but package + imports.
if [ -f handlers/platform.go ] && ! grep -qE '^(func|type|var|const) ' handlers/platform.go; then
  rm handlers/platform.go
  echo "OK    removed now-empty handlers/platform.go"; ok=$((ok+1))
fi

# ── unused: cors — only delete if something else already sets CORS ────────
echo
echo "── cors check ──"
other_cors=$(grep -rln --include='*.go' -E 'Access-Control-Allow-Origin|rs/cors|handlers\.CORS' . \
  | grep -v '^./vendor/' | grep -v 'pkg/helpers/helpers.go' || true)
if [ -n "$other_cors" ]; then
  echo "CORS is handled elsewhere:"; echo "$other_cors" | sed 's/^/        /'
  delete_func pkg/helpers/helpers.go cors
else
  echo "ACTION  Nothing else sets CORS headers. If environments-ui calls this server"
  echo "        cross-origin, rename cors -> Cors in pkg/helpers/helpers.go and wrap"
  echo "        your router with helpers.Cors(...) in main.go. Left untouched."
fi

# ── ineffassign: create.go — needs a human ─────────────────────────────────
echo
echo "── create.go:42 — generated name is assigned but never read ──"
if [ -f handlers/create.go ]; then
  line=$(grep -nE 'name = fmt\.Sprintf\("%s-%d", kind, time\.Now\(\)\.UnixMilli\(\)\)' handlers/create.go | cut -d: -f1 | head -1)
  if [ -n "${line:-}" ]; then
    start=$(( line > 15 ? line - 15 : 1 ))
    echo "ACTION  Check where 'name' is used after line ${line} (shadowed :=, or object built before the fallback):"
    sed -n "${start},$((line + 25))p" handlers/create.go | nl -ba -v "$start"
  fi
fi

echo
echo "$ok applied, $skipped skipped."
echo
echo "── build + lint ──"
mage fmt   # goimports drops imports the deleted helpers left unused
go build ./...
mage lint && echo "✅ lint clean" || echo "Remaining findings above — see ACTION notes."
#!/bin/sh
# luci-app-quartzmodem build
#   frontend/src -> root/www/luci-static/resources/quartzmodem/{app.js,app.css}
#   and rewrites the shell BUILD constant for cache busting.
# Prereq: node >= 20; node_modules can be a link to luci-app-dashboard/frontend/node_modules.
set -e
cd "$(dirname "$0")"

SRC=../frontend
OUT=../root/www/luci-static/resources/quartzmodem
SHELL_JS=../root/www/luci-static/resources/view/quartzmodem/app.js

JS_BUDGET=153600   # 150KB gzip
CSS_BUDGET=30720   # 30KB gzip

cd "$SRC"
if [ ! -d node_modules ]; then
	echo "== install dependencies =="
	corepack pnpm install --frozen-lockfile 2>/dev/null || corepack pnpm install
fi

echo "== build =="
if [ -x ./node_modules/.bin/vite ]; then
	./node_modules/.bin/vite build
else
	corepack pnpm run build
fi
cd - >/dev/null

for f in "$OUT"/*.css; do
	[ -e "$f" ] || continue
	[ "$(basename "$f")" = "app.css" ] || mv "$f" "$OUT/app.css"
done

js_gz=$(gzip -9c "$OUT/app.js" | wc -c)
css_gz=$(gzip -9c "$OUT/app.css" | wc -c)
printf 'app.js  %sB gzip (budget %sB)\n' "$js_gz" "$JS_BUDGET"
printf 'app.css %sB gzip (budget %sB)\n' "$css_gz" "$CSS_BUDGET"
[ "$js_gz" -le "$JS_BUDGET" ] || { echo "app.js over budget" >&2; exit 1; }
[ "$css_gz" -le "$CSS_BUDGET" ] || { echo "app.css over budget" >&2; exit 1; }

HASH=$(sha256sum "$OUT/app.js" | cut -c1-8)
sed -i "s/^var BUILD = '.*';/var BUILD = '$HASH';/" "$SHELL_JS"
echo "== done: shell BUILD -> $HASH =="

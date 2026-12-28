#!/bin/bash
# bash render.sh <Reel folder> <output.mp4>
# REEL_VENV: Python environment. REEL_NODE_MODULES: node_modules with playwright-core and the site font.
set -eo pipefail
here=$(cd "$(dirname "$0")" && pwd); out=$(realpath -m "$2"); py=${REEL_VENV:-$HOME/.cache/messeances-reels/venv}/bin/python
modules=${REEL_NODE_MODULES:-$here/../../../../web/node_modules}
[ -d "$modules/playwright-core" ] || modules=$HOME/Documents/Dev/movieflow/web/node_modules
export REEL_NODE_MODULES=$modules
[ -x "$py" ] || { echo "Python environment missing, see SKILL.md"; exit 1; }
[ -d "$modules/playwright-core" ] || { echo "playwright-core missing: run make install"; exit 1; }
[ -e "$out" ] && { echo "$out already exists: choose another name"; exit 1; }
cd "$1"
cp "$modules/@fontsource-variable/noto-sans/files/noto-sans-latin-wght-normal.woff2" font.woff2
frames=$(mktemp -d /tmp/reel-frames.XXXX); trap 'rm -rf "$frames"' EXIT
ffmpeg=$("$py" -c "import imageio_ffmpeg as f;print(f.get_ffmpeg_exe())")
"$py" timing.py; "$py" build.py; "$py" sound.py
total=$("$py" -c "import json;print(int(json.load(open('timing.json'))['end']*30))"); part=$(((total+5)/6)); jobs=()
for i in 0 1 2 3 4 5; do
  last=$((i*part+part)); [ $last -gt $total ] && last=$total
  node "$here/frames.cjs" "$frames" $((i*part)) $last 1 & jobs+=($!)
done
for job in "${jobs[@]}"; do wait "$job"; done
[ "$(find "$frames" -name '*.jpg' | wc -l)" = "$total" ] || { echo "missing frames"; exit 1; }
"$ffmpeg" -v error -framerate 30 -i "$frames/%04d.jpg" -i sound.wav -c:v libx264 -preset medium -crf 18 \
  -vf "scale=out_color_matrix=bt709:out_range=tv,format=yuv420p" -colorspace bt709 -color_primaries bt709 -color_trc bt709 \
  -c:a aac -b:a 256k -movflags +faststart -shortest "$out"
echo "$total frames -> $out"

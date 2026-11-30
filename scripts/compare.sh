#!/bin/bash
# 批量出「Go 版 / 设计稿」两份截图,放在 /tmp/gode-cmp/ 下并排对照。
# 用法:scripts/compare.sh <页面> <方案:主题> [<方案:主题>…]
# 例:scripts/compare.sh work a:paper b:mist c:ink
set -e
root="$(cd "$(dirname "$0")/.." && pwd)"
page=$1; shift
view=()
case "$page" in
  appearance) view=(-screen settings -tab appearance);;
  empty) view=(-ed closeall);;
  search) view=(-search 'match_path|find_route');;
  scm) view=(-ed scm);;
  diff) view=(-ed diff:src/router.rs);;
  merge) view=(-stress -ed conflict);;
  problems) view=(-ed wsdiag:done);;
  work|terminal) ;;
  *) echo "未知设计页: $page" >&2; exit 2;;
esac
mkdir -p /tmp/gode-cmp
unset GOROOT
source "$root/scripts/mygo-overlay.sh"
(cd "$root/mygo" && go build -o /tmp/gode-cmp/shot ./cmd/shot)
for v in "$@"; do
  s=${v%%:*}; t=${v##*:}
  GODE_KEEP_STDERR=1 /tmp/gode-cmp/shot $SHOTFLAGS -scheme "$s" -theme "$t" "${view[@]}" -o "/tmp/gode-cmp/go-$page-$s-$t.png" >/dev/null
  "$root/scripts/proto-shot.sh" "$page" "$s" "$t" "/tmp/gode-cmp/proto-$page-$s-$t.png" >/dev/null
  echo "/tmp/gode-cmp/{go,proto}-$page-$s-$t.png"
done

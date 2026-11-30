#!/bin/bash
# 打包正式版 macOS 应用(MyGo,通用二进制,部署目标 13.0):scripts/package.sh [--dmg]
# 产物 dist/gode.app;加 --dmg 同时生成 dist/gode-<版本>.dmg(应用内更新下载的就是它)。
# 版本号取 mygo/main.go 的 version(去掉 -mygo 后缀),编进二进制并写进 Info.plist。
#   DEVELOPER_ID="Developer ID Application: 名字 (TEAMID)"   可选,缺省为临时签名(用户首次打开需右键 → 打开)
#   GODE_BUILD=<构建号>                                        可选,缺省取提交数(单调递增)
# 注意:按当前工作区文件编译;发布请用 scripts/publish.sh(它在干净的 HEAD 检出里调用本脚本)。
set -eu
cd "$(dirname "$0")/.."
unset GOROOT

VERSION=$(sed -n 's/^var version = "\(.*\)"$/\1/p' mygo/main.go | head -1)
VERSION="${VERSION%-mygo}"
case "$VERSION" in [0-9]*.[0-9]*.[0-9]*) ;; *) echo "错误:取不到版本号(mygo/main.go 的 var version):'$VERSION'" >&2; exit 1;; esac
# mygo/mygo.json 的 version 供 MyGo 自带的 `mygo build` 写 Info.plist;本脚本不用它,但两处必须一致(此前停在 0.3.1 没人发现)
MYGO_JSON_VER=$(sed -n 's/^ *"version": *"\([^"]*\)".*/\1/p' mygo/mygo.json | head -1)
if [ "$MYGO_JSON_VER" != "$VERSION" ]; then
  echo "错误:mygo/mygo.json 的 version($MYGO_JSON_VER)与 mygo/main.go 的版本($VERSION)不一致,请同步后再打包" >&2
  exit 1
fi
BUILD="${GODE_BUILD:-$(git rev-list --count HEAD 2>/dev/null || echo 0)}"

echo "==> 编译发布版 (v$VERSION, build $BUILD, $(uname -m))"
mkdir -p dist
# 部署目标固定 13.0(否则链接器取当前 SDK 版本,二进制 minos 会变成构建机系统,低版本 Mac 上图标显示禁止符号);
# arm64 + x86_64 各编一份再 lipo 合成通用二进制,Intel 与 Apple Silicon 通用。
export GODE_PATCH_STRICT=1      # 补丁与当前 MyGo 对不上时直接失败:正式包不能悄悄少补丁
source scripts/mygo-overlay.sh # 带上 MyGo 补丁(与开发版一致)
export MACOSX_DEPLOYMENT_TARGET=13.0 CGO_ENABLED=1
export CGO_CFLAGS="-mmacosx-version-min=13.0" CGO_LDFLAGS="-mmacosx-version-min=13.0"
for ARCH in arm64 amd64; do
  CCARCH=$([ "$ARCH" = amd64 ] && echo x86_64 || echo arm64)
  (cd mygo && GOARCH=$ARCH CC="clang -arch $CCARCH" go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o "$PWD/../dist/gode-$ARCH" .)
done
lipo -create dist/gode-arm64 dist/gode-amd64 -output dist/gode-bin
rm -f dist/gode-arm64 dist/gode-amd64
MINOS=$(otool -l dist/gode-bin | grep -A5 LC_BUILD_VERSION | awk '/minos/{print $2; exit}')
[ "$MINOS" = "13.0" ] || { echo "错误:二进制 minos=$MINOS,应为 13.0" >&2; exit 1; }

APP=dist/gode.app
rm -rf "$APP"
scripts/make-app.sh "$APP" dist/gode-bin gode dev.gode.app "$VERSION" "$BUILD"
rm -f dist/gode-bin

# 签名:设置 DEVELOPER_ID 用开发者证书(分发请再公证),否则临时签名
IDENTITY="${DEVELOPER_ID:--}"
if [ "$IDENTITY" = "-" ]; then
  codesign --force --deep --sign - "$APP" && echo "==> 已做临时签名"
else
  codesign --force --deep --options runtime --timestamp --sign "$IDENTITY" "$APP" && echo "==> 已用开发者证书签名"
fi
codesign --verify --deep "$APP" && echo "==> 签名校验通过"

if [ "${1:-}" = "--dmg" ]; then
  # 暂存目录放 app 与「Applications」快捷方式,用户可直接拖动安装;产物带版本号,供更新源使用
  STAGE=$(mktemp -d "${TMPDIR:-/tmp}/gode-dmg.XXXXXX")
  trap 'rm -rf "$STAGE"' EXIT
  ditto "$APP" "$STAGE/gode.app"
  ln -s /Applications "$STAGE/Applications"
  DMG="dist/gode-$VERSION.dmg"
  rm -f dist/gode*.dmg
  hdiutil create -volname "gode $VERSION" -srcfolder "$STAGE" -ov -format UDZO "$DMG" >/dev/null
  echo "==> 已生成 $DMG"
fi
echo "==> 完成:$APP ($(du -sh "$APP" | cut -f1))"

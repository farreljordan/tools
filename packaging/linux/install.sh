#!/bin/sh
# Installs Tools for the current user, like any other desktop app: the
# program, a menu entry (Activities / app launcher) and its icon. No root.
#
#   ./install.sh              install or upgrade
#   ./install.sh --uninstall  remove everything this script added
#
# A copy of this script is kept at ~/.local/share/tools/install.sh, so
#   ~/.local/share/tools/install.sh --uninstall
# works later without the downloaded archive.
#
# Files:
#   ~/.local/share/tools/tools                         the program
#   ~/.local/share/tools/tools.png                     its icon
#   ~/.local/share/tools/install.sh                    this script
#   ~/.local/bin/tools                                 link, to run it from a terminal
#   ~/.local/share/applications/tools.desktop          the menu entry
#
# The program's folder is yours, so the app can update itself in place.
set -eu

here=$(cd "$(dirname "$0")" && pwd)
data=${XDG_DATA_HOME:-$HOME/.local/share}
app_dir=$data/tools
bin_dir=$HOME/.local/bin
desktop=$data/applications/tools.desktop

refresh_menu() {
	if command -v update-desktop-database >/dev/null 2>&1; then
		update-desktop-database "$data/applications" >/dev/null 2>&1 || true
	fi
}

if [ "${1:-}" = "--uninstall" ]; then
	rm -f "$desktop" "$bin_dir/tools"
	rm -rf "$app_dir"
	refresh_menu
	echo "Uninstalled Tools."
	exit 0
fi

for f in tools tools.png tools.desktop; do
	if [ ! -f "$here/$f" ]; then
		echo "install.sh: $f is missing next to this script; unpack the whole archive first." >&2
		exit 1
	fi
done

mkdir -p "$app_dir" "$bin_dir" "$data/applications"
# Copy then rename, so a running Tools keeps working during an upgrade.
cp "$here/tools" "$app_dir/.tools-new"
chmod 755 "$app_dir/.tools-new"
mv -f "$app_dir/.tools-new" "$app_dir/tools"
cp "$here/tools.png" "$app_dir/tools.png"
if [ "$here" != "$app_dir" ]; then
	cp "$here/install.sh" "$app_dir/install.sh"
	chmod 755 "$app_dir/install.sh"
fi
ln -sf "$app_dir/tools" "$bin_dir/tools"
sed -e "s|@EXEC@|$app_dir/tools|" -e "s|@ICON@|$app_dir/tools.png|" \
	"$here/tools.desktop" >"$desktop"
chmod 644 "$desktop"
refresh_menu

echo "Installed Tools. Open it from your app launcher, or run: tools"
case ":$PATH:" in
*":$bin_dir:"*) ;;
*) echo "(To run it from a terminal, add $bin_dir to your PATH.)" ;;
esac

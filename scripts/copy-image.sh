#!/bin/bash
# Convert the macOS clipboard image to text for a Rex paste event.
set -euo pipefail

image=$(mktemp -t rex-board)
trap 'rm -f "$image"' EXIT
osascript - "$image" <<'APPLESCRIPT'
on run argv
    set png to the clipboard as «class PNGf»
    set targetFile to open for access (POSIX file (item 1 of argv)) with write permission
    try
        write png to targetFile
    on error reason
        close access targetFile
        error reason
    end try
    close access targetFile
end run
APPLESCRIPT

size=$(wc -c < "$image")
if (( size == 0 || size > 33554432 )); then
    echo "Expected a clipboard image of up to 32 MiB." >&2
    exit 1
fi
{
    printf 'data:image/png;base64,'
    base64 < "$image" | tr -d '\r\n'
} | pbcopy

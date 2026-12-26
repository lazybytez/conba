#!/bin/sh
# Writes the installed Alpine packages with their licenses and sources to a file,
# followed by the text of each license. Installs the texts, so run it in a stage
# that is not published.
# Usage: alpine.sh <output>
set -eu

output=$1
mkdir -p "$(dirname "$output")"

awk -F: '
    { key = $1; value = substr($0, 3) }
    key == "P" { name = value }
    key == "V" { version = value }
    key == "L" { license = value }
    key == "U" { url = value }
    key == "c" {
        printf "%s %s\n  License: %s\n  Project: %s\n", name, version, license, url
        printf "  Source: https://gitlab.alpinelinux.org/alpine/aports/-/tree/%s\n\n", value
    }' /lib/apk/db/installed > "$output"

licenses=$(sed -n 's/^  License: //p' "$output" | tr ' ' '\n' | tr -d '()' |
    grep -vxE 'AND|OR|WITH' | sort -u)

apk add --no-cache spdx-licenses-text

for license in $licenses; do
    printf '%s\n%s\n\n' \
        '================================================================================' "$license"
    cat "/usr/share/spdx/text/$license.txt"
    echo
done >> "$output"

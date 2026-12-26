#!/bin/sh
# Writes the licenses of everything that is compiled into a Go binary to a file.
# Modules given as extra arguments come first.
# Usage: go.sh <binary> <output> [module@version...]
set -eu

binary=$(realpath "$1")
mkdir -p "$(dirname "$2")"
output=$(realpath "$(dirname "$2")")/$(basename "$2")
shift 2

# Outside of the module, so that its go.mod does not matter.
cd /

# A "=>" line names the replacement of the module above it.
modules=$(go version -m "$binary" | awk '
    $1 == "dep" { list[++n] = $2 "@" $3 }
    $1 == "=>"  { list[n] = $2 "@" $3 }
    END         { for (i = 1; i <= n; i++) print list[i] }')

if [ -z "$modules" ]; then
    echo "no modules found in $binary" >&2
    exit 1
fi

# shellcheck disable=SC2086 # one argument per module
go mod download "$@" $modules

{
    printf 'Go standard library\nSource: https://go.dev\n\n'
    cat "$(go env GOROOT)/LICENSE"

    for module in "$@" $modules; do
        directory=$(go mod download -json "$module" | sed -n 's|^\t"Dir": "\(.*\)",*$|\1|p')
        files=$(find "$directory" -type f ! -name '*.go' ! -path '*/testdata/*' \
            \( -iname 'license*' -o -iname 'licence*' -o -iname 'copying*' -o -iname 'notice*' \) |
            sort)

        if [ -z "$files" ]; then
            echo "no license found for $module" >&2
            exit 1
        fi

        printf '\n%s\n%s\nSource: https://pkg.go.dev/%s\n' \
            '================================================================================' \
            "$module" "$module"

        echo "$files" | while read -r file; do
            printf '\n--- %s\n\n' "${file#"$directory"/}"
            cat "$file"
        done
    done
} > "$output"

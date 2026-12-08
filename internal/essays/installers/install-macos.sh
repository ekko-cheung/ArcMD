parent_pid="$1"
installation="$2"
new_bundle="$3"
staging="$4"
backup="$staging/Previous.app"

show_error() {
    /usr/bin/osascript -e 'on run argv' \
        -e 'display alert "Couldn’t update Essays" message (item 1 of argv) as critical' \
        -e 'end run' "$1"
}

remaining=30
while kill -0 "$parent_pid" 2>/dev/null; do
    if [ "$remaining" -eq 0 ]; then
        /bin/rm -rf -- "$staging"
        show_error "Essays did not close in time."
        exit 1
    fi
    /bin/sleep 1
    remaining=$((remaining - 1))
done

if ! /bin/mv -- "$installation" "$backup"; then
    /bin/rm -rf -- "$staging"
    show_error "The existing app could not be moved."
    exit 1
fi
if /bin/mv -- "$new_bundle" "$installation" && /usr/bin/open "$installation"; then
    /bin/rm -rf -- "$staging"
    exit 0
fi

if [ -e "$installation" ]; then
    if ! /bin/mv -- "$installation" "$new_bundle"; then
        show_error "The previous version is available at $backup."
        exit 1
    fi
fi
if /bin/mv -- "$backup" "$installation"; then
    /bin/rm -rf -- "$staging"
    show_error "The previous version was restored."
else
    show_error "The previous version is available at $backup."
fi
exit 1

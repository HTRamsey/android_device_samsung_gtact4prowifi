#!/system/bin/sh
# SPDX-License-Identifier: Apache-2.0

# Recovery copies this log to /cache at exit. Keep each sample on one line.
exec >>/tmp/recovery.log 2>&1
usb=/sys/devices/platform/soc/a600000.ssusb
udc="$usb/a600000.dwc3/udc/a600000.dwc3"
gadget=/config/usb_gadget/g1

read_node() {
    local value
    if value=$(cat "$1" 2>&1); then
        echo "${value:-<empty>}"
    else
        echo "[$value]"
    fi
}

if [ "${1:-}" = boot ]; then
    # Use non-destructive kernel ring snapshots. Include kernel timestamps
    # when comparing them so repeated attach/detach events remain distinct.
    pattern='ccic_usb_handle_notification|dwc_msm_vbus_event|blocked peripheral mode|Core supports host mode only|vbus_handle_notification|dwc3_gadget_pullup|is_blocked.*(cause|disable_state)|dwc3.*(Cable disconnected|peripheral|vbus)|init: Command .*device/\.\./mode|^dmesg:'
    previous=/tmp/recovery-usb.previous
    current=/tmp/recovery-usb.current
    last_state=
    # Normal OTAs never enter sideload. Its init trigger logs later changes.
    remaining=12
    : > "$previous"
    echo 'usb-boot trace started'
    while [ "$remaining" -gt 0 ]; do
        remaining=$((remaining - 1))
        dmesg -S 2>&1 | grep -iE "$pattern" > "$current"
        if [ -s "$previous" ]; then
            grep -Fvx -f "$previous" "$current"
        else
            cat "$current"
        fi | sed 's/^/usb-boot kernel /'
        mv "$current" "$previous"

        config=$(getprop sys.usb.config)
        state="config=$config role=$(read_node "$usb/mode") udc_state=$(read_node "$udc/state") speed=$(read_node "$udc/current_speed")"
        if [ "$state" != "$last_state" ]; then
            read -r uptime rest </proc/uptime
            printf 'usb-boot t=%s %s\n' "$uptime" "$state"
            last_state=$state
        fi
        [ "$config" = sideload ] && break
        [ "$remaining" -eq 0 ] && break
        sleep 2
    done
    exit 0
fi

for delay in 0 3 12; do
    sleep "$delay"
    [ "$(getprop sys.usb.config)" = sideload ] || exit 0
    read -r uptime rest </proc/uptime
    printf 'sideload-usb t=%s state=%s ffs=%s bound=%s function=%s role=%s udc_state=%s speed=%s usb_online=%s\n' \
        "$uptime" "$(getprop sys.usb.state)" "$(getprop sys.usb.ffs.ready)" \
        "$(read_node "$gadget/UDC")" "$(readlink "$gadget/configs/b.1/f1" || echo '<unlinked>')" \
        "$(read_node "$usb/mode")" "$(read_node "$udc/state")" "$(read_node "$udc/current_speed")" \
        "$(read_node /sys/class/power_supply/usb/online)"
done

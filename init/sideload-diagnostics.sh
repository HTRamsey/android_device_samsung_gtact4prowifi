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

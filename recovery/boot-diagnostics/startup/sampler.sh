#!/system/bin/sh
# SPDX-License-Identifier: Apache-2.0
# Keep only bounded service and display fields. Never persist full dumpsys output.
uptime_seconds() {
    read -r seconds _ < /proc/uptime
    echo "${seconds%%.*}"
}

service_state() {
    case "$(getprop "init.svc.$1")" in
        running) echo R ;;
        stopped) echo S ;;
        restarting) echo X ;;
        stopping) echo T ;;
        *) echo U ;;
    esac
}

process_id() {
    value=$(pidof -s "$1")
    case "$value" in
        ''|*[!0-9]*) echo 0 ;;
        *) echo "$value" ;;
    esac
}

sample() {
    slot=$1
    when=$(uptime_seconds)
    svc="$(service_state surfaceflinger),$(service_state zygote),$(service_state bootanim)"
    pids="$(process_id system_server),$(process_id com.android.systemui),$(process_id org.lineageos.setupwizard),$(process_id com.android.launcher3)"
    case "$(getprop sys.boot_completed)" in 1) complete=1 ;; *) complete=0 ;; esac
    setprop "debug.t630.services.$slot" "$when,$complete,$svc,$pids"

    window=$(dumpsys -t 2 window displays 2>/dev/null | awk '
        function owner(s,  a,i) {
            if (s ~ /=null[[:space:]]*$/) return "none"
            if (s ~ /NotificationShade/) return "notification_shade"
            if (s ~ /StatusBar/) return "status_bar"
            if (s ~ /NavigationBar/) return "navigation_bar"
            if (s ~ /com.android.settings\/.FallbackHome/) return "fallback_home"
            split("org.lineageos.setupwizard com.android.systemui com.android.launcher3 com.android.settings com.google.android.setupwizard android", a, " ")
            for (i in a) {
                if (index(s, " " a[i] "/")) {
                    sub("^.*/", "", s); sub("[[:space:]}].*$", "", s)
                    if (s !~ /^[A-Za-z0-9_.$]+$/) return "other"
                    return a[i] "/" substr(s, 1, 46)
                }
            }
            return "other"
        }
        BEGIN { focus="unknown"; app="unknown" }
        /Display: mDisplayId=/ { primary=($0 ~ /Display: mDisplayId=0([[:space:]]|$)/) }
        primary && /mCurrentFocus=/ { focus=owner($0) }
        primary && /mFocusedApp=/ { app=owner($0) }
        END { print focus "," app }')
    setprop "debug.t630.focus.$slot" "$when,${window%%,*}"
    setprop "debug.t630.app.$slot" "$when,${window#*,}"

    wake=$(dumpsys -t 2 power 2>/dev/null | awk -F= '
        /^  mWakefulness=(Awake|Asleep|Dreaming|Dozing)$/ { print $2; found=1; exit }
        END { if (!found) print "unknown" }')
    display=$(dumpsys -t 2 display 2>/dev/null | awk -F= '
        /Display Power Controller:$/ { primary=0; controller=1 }
        controller && /^[[:space:]]*mDisplayId=[0-9]+$/ { primary=($2=="0"); controller=0 }
        primary && /^[[:space:]]*mScreenState=(ON|OFF|DOZE|DOZE_SUSPEND|VR|ON_SUSPEND|UNKNOWN)$/ { print $2; found=1; exit }
        END { if (!found) print "unknown" }')
    setprop "debug.t630.power.$slot" "$when,$wake,$display"
}

if [ "$1" = --sample ]; then
    sample 0
    exit
fi
slot=0
for deadline in 5 20 40 70 100 140 180; do
    delay=$((deadline - $(uptime_seconds)))
    if [ "$delay" -gt 0 ]; then sleep "$delay"; fi
    sample "$slot"
    slot=$((slot + 1))
done

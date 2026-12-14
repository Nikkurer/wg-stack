#!/bin/sh
set -eu
# Use only the container's network namespace. Keep the outer UDP route on eth0.
conf=/etc/wg-health.conf
endpoint=$(awk '/^Endpoint / {split($3, a, ":"); print a[1]}' "$conf")
gateway=$(ip -4 route show default | awk 'NR==1 {print $3}')
if [ -n "$gateway" ]; then
    ip route replace "$endpoint/32" via "$gateway" dev eth0
fi
amneziawg-go wg0
umask 077
awg-quick strip "$conf" > /run/health.conf
awg setconf wg0 /run/health.conf
for addr in $(sed -n 's/^Address = //p' "$conf" | tr ',' ' '); do
    case "$addr" in
        *:*) ip -6 addr add "$addr" dev wg0 nodad ;;
        *) ip addr add "$addr" dev wg0 ;;
    esac
done
ip link set wg0 mtu "$(awk '/^MTU / {print $3}' "$conf")" up
ip route replace default dev wg0
if ip -6 addr show dev wg0 scope global | grep -q inet6; then
    ip -6 route replace default dev wg0
fi
while awg show wg0 public-key >/dev/null; do sleep 15; done
exit 1

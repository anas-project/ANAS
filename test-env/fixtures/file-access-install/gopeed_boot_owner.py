"""Second boot of a disposable native release guest, called by its QEMU owner."""
# TEST_CASES: GPD-T-032, GPD-T-037
import re
import subprocess
import time


def verify_reboot(ssh, identity, test, result_log, bounded_read_probe):
    if not re.fullmatch(r"anas-fa-native-[a-z0-9]+", identity) or ssh[-1] != "anas-test@127.0.0.1":
        raise ValueError("unexpected fixture target")
    deadline = time.monotonic() + 155
    while test.poll() is None and time.monotonic() < deadline:
        if subprocess.run(ssh + ["sudo -n test -s /fixture/logs/boot-before.json"], timeout=10).returncode == 0:
            break
        time.sleep(2)
    else:
        raise RuntimeError("initial boot checkpoint missing")

    guest = 'test "$(cat /var/lib/cloud/data/instance-id)" = ' + identity + ' && grep -qw anas_fileaccess_fixture=1 /proc/cmdline'
    first = subprocess.check_output(ssh + [guest + " && cat /proc/sys/kernel/random/boot_id"], text=True,timeout=8).strip()
    if not re.fullmatch(r"[0-9a-f-]{36}", first):
        raise ValueError("invalid guest boot ID")
    # The connection may close before systemctl returns. Only the second
    # boot's own result can establish success.
    subprocess.run(ssh + [guest + " && sudo -n bash /inputs/guest-boot.sh arm && sudo -n systemctl reboot"],timeout=25)
    test.wait(timeout=65)
    deadline = time.monotonic()+390
    query = guest + ' && test "$(cat /proc/sys/kernel/random/boot_id)" != ' + first + ' && sudo -n cat /fixture/logs/second-boot.log'
    while time.monotonic() < deadline:
        state = bounded_read_probe(ssh + [query], capture_output=True, text=True, timeout=9)
        if state.returncode == 0 and any(line.startswith("GUEST_BOOT_EXIT=") for line in state.stdout.splitlines()):
            result_log.write(state.stdout)
            return 0 if state.stdout.splitlines()[-1] == "GUEST_BOOT_EXIT=0" else 1
        time.sleep(3)
    raise RuntimeError("missing second boot result")

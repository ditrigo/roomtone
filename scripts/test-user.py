#!/usr/bin/env python3
"""Supply generated test credentials to Navidrome's interactive CLI on an isolated fixture."""
import errno
import os
import pty
import select
import subprocess
import sys
import termios
import time

password = os.environ["ROOMTONE_TEST_PASSWORD"].encode()
master, slave = pty.openpty()
attributes = termios.tcgetattr(slave)
attributes[3] &= ~termios.ECHO
termios.tcsetattr(slave, termios.TCSANOW, attributes)
proc = subprocess.Popen(sys.argv[1:], stdin=slave, stdout=slave, stderr=slave)
os.close(slave)
output = b""
prompts = [b"Enter new password", b"Confirm new password"]
limit = time.monotonic() + 30
try:
    while time.monotonic() < limit:
        if not select.select([master], [], [], 0.25)[0]:
            if proc.poll() is not None:
                break
            continue
        try:
            output += os.read(master, 4096)
        except OSError as exc:
            if exc.errno != errno.EIO:
                raise
            break
        if prompts and prompts[0] in output:
            os.write(master, password + b"\n")
            prompts.pop(0)
    if proc.poll() is None:
        proc.wait(timeout=2)
    if proc.returncode or prompts:
        raise RuntimeError(output.replace(password, b"[test password]").decode(errors="replace"))
finally:
    if proc.poll() is None:
        proc.kill()
        proc.wait()
    os.close(master)

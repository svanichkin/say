"""Run the terminal lifecycle test under a real Unix PTY, without a network."""
import os
import pty
import select
import subprocess
import sys
import termios
import time
import fcntl
import struct


def check(mode):
    master, slave = pty.openpty()
    try:
        fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", 32, 100, 0, 0))
        before = termios.tcgetattr(slave)
        env = dict(os.environ, DISPLAY="", WAYLAND_DISPLAY="", TERM="xterm-256color",
                   SAY_GRAPHICS="0", SAY_TERMINAL_LIFECYCLE=mode)
        with subprocess.Popen([sys.argv[1], "-test.run=^TestTerminalLifecycle$", "-test.timeout=15s"],
                              stdin=slave, stdout=slave, stderr=slave, env=env) as child:
            stream = bytearray()
            deadline = time.monotonic() + 20
            while time.monotonic() < deadline:
                if select.select([master], [], [], .1)[0]:
                    stream.extend(os.read(master, 65536))
                elif child.poll() is not None:
                    break
            else:
                child.kill()
                raise TimeoutError(mode)
            if child.returncode:
                raise RuntimeError(stream[-500:])
        if termios.tcgetattr(slave) != before:
            raise RuntimeError(f"{mode}: terminal attributes changed")
        for escape in (b"1049h", b"1049l", b"25l", b"25h", b"1006h", b"1006l", b"2004h", b"2004l"):
            if b"\x1b[?" + escape not in stream:
                raise RuntimeError(f"{mode}: missing {escape}")
        print(mode, "TTY attributes restored, cursor, alternate screen, mouse and paste verified")
    finally:
        os.close(slave)
        os.close(master)


for scenario in ("ok", "error"):
    check(scenario)

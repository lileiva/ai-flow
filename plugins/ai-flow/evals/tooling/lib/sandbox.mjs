// OS containment for running untrusted agent output at grading time (design D5, U5).
// macOS: sandbox-exec with a profile that denies network and denies writes outside the grading dir.
// Linux: bwrap with the root read-only, the grading dir writable and no network namespace.
import { execFileSync, spawnSync } from 'node:child_process';
import fs from 'node:fs';

const CANDIDATES = { 'sandbox-exec': '/usr/bin/sandbox-exec', bwrap: '/usr/bin/bwrap' };
const SLEEP_RERUNS = 2;

export function detectContainment({ exists = fs.existsSync } = {}) {
  for (const [name, bin] of Object.entries(CANDIDATES)) if (exists(bin)) return { name, bin };
  return null;
}

function sbString(s) {
  return '"' + s.replace(/\\/g, '\\\\').replace(/"/g, '\\"') + '"';
}

export function macProfile(writableDir) {
  return [
    '(version 1)',
    '(allow default)',
    '(deny network*)',
    '(allow network* (local unix-socket))',
    '(deny file-write*)',
    `(allow file-write* (subpath ${sbString(writableDir)}) (literal "/dev/null") (literal "/dev/zero") (regex #"^/dev/tty") (subpath "/dev/fd"))`,
  ].join('\n');
}

/** Epoch ms of `sysctl kern.waketime` output ("{ sec = 1796814810, usec = 571944 } Wed Dec ..."), else null. */
export function parseWakeTime(text) {
  const m = /sec = (\d+), usec = (\d+)/.exec(text);
  return m ? Number(m[1]) * 1000 + Math.floor(Number(m[2]) / 1000) : null;
}

/**
 * True when the host woke from sleep after startMs (macOS kern.waketime). Linux timers use CLOCK_MONOTONIC,
 * which stops during suspend, so a suspend there never fires a timeout and this returns false.
 */
export function hostSleptSince(startMs) {
  if (process.platform !== 'darwin') return false;
  try {
    const wake = parseWakeTime(execFileSync('/usr/sbin/sysctl', ['-n', 'kern.waketime'], { encoding: 'utf8' }));
    return wake !== null && wake > startMs;
  } catch {
    return false;
  }
}

/**
 * Run argv under containment. Returns spawnSync's { status, stdout, stderr, signal } plus `containment` and
 * `sleepReruns`. The timeout counts wall-clock time, host sleep included, so a run that times out while the host
 * slept is rerun (at most SLEEP_RERUNS times); a run that times out with the host awake is a real timeout.
 * Throws NO_CONTAINMENT when neither sandbox-exec nor bwrap exists, unless unsafeHostGrading.
 */
export function runSandboxed(argv, { cwd, writableDir, env = {}, timeoutMs = 120_000, unsafeHostGrading = false, containment = detectContainment(), hostSleptSince: slept = hostSleptSince } = {}) {
  const realDir = fs.realpathSync(writableDir);
  const baseEnv = { PATH: '/usr/bin:/bin', HOME: realDir, TMPDIR: realDir, ...env };
  let cmd;
  let args;
  if (containment?.name === 'sandbox-exec') {
    cmd = containment.bin;
    args = ['-p', macProfile(realDir), ...argv];
  } else if (containment?.name === 'bwrap') {
    cmd = containment.bin;
    args = ['--ro-bind', '/', '/', '--dev', '/dev', '--proc', '/proc', '--bind', realDir, realDir, '--unshare-net', '--die-with-parent', '--chdir', cwd, ...argv];
  } else if (unsafeHostGrading) {
    [cmd, ...args] = argv;
  } else {
    const err = new Error('NO_CONTAINMENT: neither sandbox-exec nor bwrap is available; refusing to run agent code on the host (pass --unsafe-host-grading to override)');
    err.code = 'NO_CONTAINMENT';
    throw err;
  }
  let sleepReruns = 0;
  for (;;) {
    const startMs = Date.now();
    const r = spawnSync(cmd, args, { cwd, env: baseEnv, encoding: 'utf8', timeout: timeoutMs, maxBuffer: 64 * 1024 * 1024 });
    const timedOut = r.error?.code === 'ETIMEDOUT';
    if (timedOut && sleepReruns < SLEEP_RERUNS && slept(startMs)) {
      sleepReruns += 1;
      continue;
    }
    return { status: r.status, signal: r.signal, stdout: r.stdout ?? '', stderr: r.stderr ?? '', timedOut, containment: containment?.name ?? 'none', sleepReruns };
  }
}

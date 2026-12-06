// TEST_CASES: LLNG-READY-T-005, LLNG-READY-T-008, LLNG-READY-T-010, PORTAL-T-002, PORTAL-T-003, PORTAL-T-004
// Host-side fixture steps on a disposable stack whose browser runs in a container: the runner
// answers <ANAS_TEST_CONTROL_DIR>/<id>.req ("fixture <test-env/scripts name> <args>") with the
// fixture's last JSON output line in <id>.done, or a line starting with "error".
import {execFileSync} from 'node:child_process';
import {existsSync, readFileSync, writeFileSync} from 'node:fs';

let seq = 0;
export const controlled = () => Boolean(process.env.ANAS_TEST_CONTROL_DIR);
export function controlFixture(script, ...args) {
  const dir = process.env.ANAS_TEST_CONTROL_DIR, id = `${Date.now()}-${++seq}`;
  writeFileSync(`${dir}/${id}.req`, ['fixture', script, ...args].join(' ') + '\n');
  for (const deadline = Date.now() + 600_000; Date.now() < deadline;) {
    if (existsSync(`${dir}/${id}.done`)) {
      const answer = readFileSync(`${dir}/${id}.done`, 'utf8');
      if (answer.startsWith('error')) throw new Error(`fixture ${script} ${args[0]} failed`);
      return JSON.parse(answer);
    }
    execFileSync('sleep', ['0.5']);
  }
  throw new Error(`fixture ${script} ${args[0]} timed out`);
}
// The HTTPS entry for direct API calls with a Host header.
export const entry = () => `https://${process.env.ANAS_TEST_ENTRY_IP || '127.0.0.1'}:18443`;

// 本地实验驱动器；不调用模型、不加载 Pi 用户扩展、不改配置。
import { strict as assert } from 'node:assert';
import { execFileSync, spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { homedir } from 'node:os';
import { basename, join, resolve } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const root = fileURLToPath(new URL('.', import.meta.url));
const win = process.platform === 'win32';
const withPi = process.argv.includes('--pi');
const bash = process.env.ONE2SHELL_TEST_BASH || (win ? join(process.env.ProgramFiles, 'Git/bin/bash.exe') : '/bin/bash');
const work = mkdtempSync(join(root, '.probe-'));
// 允许没有 Go 的测试机直接运行本项目交叉编译的代理。
const prebuilt = process.argv.find(arg => arg.startsWith('--prebuilt='))?.slice('--prebuilt='.length);
const proxy = prebuilt ? resolve(prebuilt) : join(work, 'one2shell-probe' + (win ? '.exe' : ''));
const cwd = join(work, '示例 project');
const env = { ...process.env, DEMO_VALUE: '茶 & coffee' };
delete env.ONE2SHELL_TEST_BASH;
delete env.ONE2SHELL_TEST_EVENTS;
delete env.ONE2SHELL_TEST_SCRIPT;

// 每条都给出预期结果，避免直连和代理同时出错却被判为通过。
const cases = [
  { name: 'basic', command: 'printf "hello\\n"', out: 'hello\n' },
  { name: 'quotes', command: `printf '%s' '中文 a b "c" $x & | *'`, out: '中文 a b "c" $x & | *' },
  { name: 'cwd-env', command: 'printf "%s:%s" "${PWD##*/}" "$DEMO_VALUE"', out: `${basename(cwd)}:茶 & coffee` },
  { name: 'multiline', command: `value='第一行'\nprintf '%s\\n' "$value"\nprintf '第二行'`, out: '第一行\n第二行' },
  { name: 'pipeline', command: `printf 'ok\\n' | (read -r x; printf 'got:%s' "$x")`, out: 'got:ok' },
  { name: 'stderr-exit', command: 'printf failed >&2; exit 23', err: 'failed', code: 23 },
  { name: 'streams', command: 'printf output; printf error >&2', out: 'output', err: 'error', separate: true },
  { name: 'stdin', command: 'IFS= read -r line; printf "%s" "$line"', input: 'from caller\n', out: 'from caller' },
  { name: 'long', command: `v='${'x'.repeat(12000)}'; printf '%s' "\${#v}"`, out: '12000' },
  { name: 'clean-env', command: 'printf "[%s]" "$ONE2SHELL_TEST_SCRIPT$ONE2SHELL_TEST_BASH$ONE2SHELL_TEST_EVENTS"', out: '[]' },
];

function nodeRun(shell, test, env) {
  const r = spawnSync(shell, ['-c', test.command], { cwd, env, input: test.input ?? '', timeout: 10000, windowsHide: true });
  if (r.error) throw r.error;
  return { code: r.status, out: r.stdout, err: r.stderr };
}

async function piRunner() {
  const pkg = process.env.PI_TEST_PACKAGE || join(homedir(), '.pi/agent/install/releases/1.10.0/node_modules/@earendil-works/pi-coding-agent');
  const { createLocalBashOperations } = await import(pathToFileURL(resolve(pkg, 'dist/core/tools/bash.js')).href);
  return async (shell, test, env) => {
    const chunks = [];
    const ops = createLocalBashOperations({ shellPath: shell });
    const { exitCode } = await ops.exec(test.command, cwd, {
      env: { ...env }, timeout: 10, onData: data => chunks.push(Buffer.from(data)),
    });
    // Pi 的回调合流；此处只跑单一输出通道用例，不根据内容猜测来源。
    return { code: exitCode, out: Buffer.concat(chunks), err: Buffer.alloc(0) };
  };
}

let passed = 0, total = 0;
async function check(label, run, test) {
  total++;
  const file = join(work, `${label}-${test.name}.jsonl`);
  const want = { code: test.code ?? 0, out: Buffer.from(test.out ?? ''), err: Buffer.from(test.err ?? '') };
  if (label === 'pi' && test.err) [want.out, want.err] = [want.err, want.out];
  try {
    const baseline = await run(bash, test, env);
    // Git Bash 在本机上直接接收 12k 参数时会截断。单独报告，不把失败基线当作正确答案。
    const truncated = win && label === 'node' && test.name === 'long' && baseline.code === 2 &&
      !baseline.out.length && baseline.err.toString().includes('unexpected EOF');
    if (truncated) {
      console.log('BASELINE node long: direct Git Bash failed (exit=2, unexpected EOF); proxy must return 12000');
    } else {
      assert.deepEqual(baseline, want, 'direct result mismatch');
    }
    const result = await run(proxy, test, { ...env, ONE2SHELL_TEST_BASH: bash, ONE2SHELL_TEST_EVENTS: file });
    assert.deepEqual(result, want, 'proxy result mismatch');
    const events = readFileSync(file, 'utf8').trim().split('\n').map(JSON.parse);
    assert.ok(events[0].shellPid > 0);
    const shellPid = events[0].shellPid;
    assert.deepEqual(events, [{ state: 'started', shellPid }, { state: 'exited', shellPid, exitCode: want.code }]);
    console.log(`PASS ${label} ${test.name}  started(pid=${shellPid}) -> exited(${want.code})`);
    passed++;
  } catch (error) {
    console.error(`FAIL ${label} ${test.name}: ${error.message.slice(0, 240)}`);
  }
}

try {
  mkdirSync(cwd);
  if (!prebuilt) execFileSync('go', ['build', '-o', proxy, '.'], { cwd: root, stdio: 'inherit' });
  for (const test of cases) await check('node', nodeRun, test);
  if (withPi) {
    const run = await piRunner();
    for (const test of cases) if (!test.separate && !test.input) await check('pi', run, test);
  }
  console.log(`${passed}/${total} passed`);
  if (passed !== total) process.exitCode = 1;
} finally {
  rmSync(work, { recursive: true, force: true, maxRetries: 3 });
}

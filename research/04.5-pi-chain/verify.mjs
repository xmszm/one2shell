// 使用已安装的真实 Pi Bash 工具；不发模型请求，不改用户的 Pi 设置。
import assert from 'node:assert/strict';
import { spawn, execFileSync } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import { once } from 'node:events';
import { mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { connect, createServer } from 'node:net';
import { homedir, tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { createInterface } from 'node:readline';
import { setTimeout as delay } from 'node:timers/promises';
import { fileURLToPath, pathToFileURL } from 'node:url';

const cwd = fileURLToPath(new URL('.', import.meta.url));
const windows = process.platform === 'win32';
const version = windows ? '1.10.0' : '1.7.0';
const pkg = process.env.PI_TEST_PACKAGE || join(homedir(), '.pi/agent/install/releases', version, 'node_modules/@earendil-works/pi-coding-agent');
const { createBashTool } = await import(pathToFileURL(join(pkg,'dist/core/tools/bash.js')).href);
console.log('Pi', JSON.parse(readFileSync(join(pkg,'package.json'))).version, process.platform, process.arch);
const work = mkdtempSync(join(tmpdir(), 'one2shell-chain-'));
const prebuilt = process.argv.find(x => x.startsWith('--prebuilt='))?.slice(11);
const exe = prebuilt ? resolve(prebuilt) : join(work, windows ? 'probe.exe' : 'probe');
const runs = new Map();
const acks = [];
let failure, panel, panelExit, address;

async function until(label, test) {
  const deadline = Date.now()+8000;
  do {
    if (failure) throw failure;
    if (test()) return;
    await delay(10);
  } while (Date.now()<deadline);
  throw Error('timeout: '+label);
}

function observe(line) {
  const {address: addr, ack, lost, ref, label, frame, ...rest} = JSON.parse(line);
  if (addr) { address = addr; return; }
  if (ack) { acks.push({ack, ...rest}); return; }
  assert(!lost, 'lost control connection: '+lost);
  const item = runs.get(label);
  assert(item);
  item.ref ??= ref;
  assert.deepEqual(item.ref,ref);
  if (frame.Stream === 'exit') { item.exit = frame.Exit; return; }
  assert.equal(frame.Seq,item.next++);
  const chunk = Buffer.from(frame.Data,'base64').toString();
  item[frame.Stream] += chunk;
  item.observed += chunk;
}

function run(tool, label, command) {
  const item = {label, stdout:'',stderr:'',observed:'',live:'',next:0};
  runs.set(label,item);
  item.done = tool.execute('call-'+label, {command,timeout:22}, undefined, update => {
    item.live = update.content.map(x=>x.text).join('');
  }).then(result => {
    item.result = result;
    if (!item.ref) failure = Error(label+' exited without panel events: '+result.content[0]?.text);
  }).catch(err=>{failure=err});
  return item;
}

async function ready(item) {
  await until('live output '+item.label,()=>item.stdout.includes('\n') && item.live.includes('READY'));
  assert(!item.result && item.exit===undefined,'not live');
  const match = item.stdout.match(/^READY ([AB]) (\d+) (\d+)\n$/);
  assert(match,item.stdout);
  assert.equal(match[1],item.label);
  assert.equal(item.live.trim(),item.stdout.trim());
  item.pid=Number(match[2]);
  item.port=Number(match[3]);
  console.log('LIVE',item.label,'task='+item.ref.Task,'pid='+item.pid,'port='+item.port,'Pi + panel');
}

async function ping(item) {
  const socket = connect(item.port,'127.0.0.1');
  socket.setTimeout(2000,()=>socket.destroy(Error('ping timeout')));
  socket.end('ping\n');
  let response='';
  for await (const part of socket) response+=part;
  assert.equal(response,item.label+':'+item.pid+'\n');
  await until('post-start stderr '+item.label,()=>item.live.includes('PING') && item.stderr.includes('PING'));
  assert.equal(item.stderr,'PING '+item.label+'\n');
}

async function request(ref,expected) {
  panel.stdin.write(JSON.stringify(ref)+'\n');
  await until('panel stop reply',()=>acks.length);
  const {ack,error,state} = acks.shift();
  assert.deepEqual(ack,ref);
  assert.equal(error ?? state,expected);
}

async function finished(item,code) {
  await until('Pi + panel exit '+item.label,()=>item.result && item.exit!==undefined);
  assert.equal(item.result.structuredContent.exit_code,code);
  assert.equal(Boolean(item.result.isError),code!==0);
  assert.equal(item.exit,code);
  assert.equal(item.result.structuredContent.output,item.observed);
}

async function stop(item) {
  await request(item.ref,'stopped');
  await finished(item,130);
  const socket = createServer();
  socket.listen(item.port,'127.0.0.1');
  await once(socket,'listening');
  await new Promise(resolve=>socket.close(resolve));
  console.log('STOP',item.label,'Pi exit=130, output matched, port reclaimed');
}

try {
  if (!prebuilt) execFileSync('go',['build','-o',exe,'.'],{cwd,stdio:'inherit'});
  process.env.LAB_TOKEN=randomBytes(32).toString('hex');
  process.env.LAB_NODE=process.execPath.replaceAll('\\','/');
  process.env.LAB_BASH=process.env.ONE2SHELL_TEST_BASH || (windows ? join(process.env.ProgramFiles,'Git/bin/bash.exe') : '/bin/bash');
  panel=spawn(exe,['--panel'],{cwd,stdio:['pipe','pipe','inherit'],windowsHide:true});
  panelExit=once(panel,'close');
  panelExit.catch(err=>{failure=err});
  createInterface({input:panel.stdout}).on('line',line=>{try{observe(line)} catch(err){failure=err}});
  await until('panel startup',()=>address);
  process.env.LAB_PANEL=address;
  const tool=createBashTool(cwd,{shellPath:exe});
  const reverse = process.argv.includes('--reverse');
  const start = label => run(tool,label,'"$LAB_NODE" service.cjs '+label);
  // 反序用例刻意让 B 先登记，排除按编号、启动顺序或 PID 停止的假象。
  const b=start('B');
  if (reverse) await ready(b);
  const a=start('A');
  await Promise.all([ready(a), ...(reverse ? [] : [ready(b)])]);
  if (reverse) assert(b.ref.Task < a.ref.Task);
  assert.notEqual(a.pid,b.pid);
  assert.notEqual(a.port,b.port);
  assert.notEqual(a.ref.Task,b.ref.Task);
  await request({...b.ref,Run:b.ref.Run+1},'unknown task or mismatched owner');
  await ping(a);
  await stop(a);
  await request(a.ref,'stopped');
  await ping(b);
  console.log('B remains responsive; stale owner rejected and duplicate stop safe');
  const c=run(tool,'C',"printf 'still-alive'");
  await finished(c,0);
  assert.equal(c.stdout,'still-alive');
  await request(c.ref,'exited');
  const d=run(tool,'D',"printf 'expected-error' >&2; exit 23");
  await finished(d,23);
  assert.equal(d.stderr,'expected-error');
  await request(d.ref,'exited');
  assert(!b.result);
  assert.equal(new Set([...runs.values()].map(item=>item.ref.Task)).size,4);
  console.log('Same Pi tool while B runs: C exit=0, D stderr + exit=23');
  await stop(b);
  panel.stdin.end();
  const [exit] = await panelExit;
  assert.equal(exit,0);
  if (failure) throw failure;
  console.log('PASS: A/B live, independent stop, C/D results, both ports released');
} finally {
  if (panel) {
    if (!panel.stdin.writableEnded) panel.stdin.end();
    await panelExit;
    await Promise.all([...runs.values()].map(item=>item.done));
  }
  rmSync(work,{recursive:true,force:true,maxRetries:3});
}

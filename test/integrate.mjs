import {spawnSync} from 'node:child_process';
import {mkdtempSync,mkdirSync,rmdirSync,readFileSync,writeFileSync,existsSync,symlinkSync,rmSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {join,resolve,dirname} from 'node:path';
import assert from 'node:assert/strict';

const exe=resolve(import.meta.dirname,process.platform==='win32'?'../procbox.exe':'../procbox');
const tmp=mkdtempSync(join(tmpdir(),'procbox-integration-'));
const root=join(tmp,'project with spaces');
const cwd=join(root,'src');
const paths=['.claude','.agents','.opencode'].map(d=>join(root,d,'skills','procbox','SKILL.md'));
function run(code,...args) {
  const r=spawnSync(exe,['integrate',...args,'--json'],{cwd,windowsHide:true,encoding:'utf8',timeout:8000});
  assert.equal(r.status,code,r.stderr+r.stdout);
  if(code!==1)return JSON.parse(r.stdout).map(row=>row.state);
}
try {
  mkdirSync(cwd,{recursive:true});
  mkdirSync(join(root,'.git'));
  const missing=['missing','missing','missing'];
  const installed=missing.map(()=>'installed');
  assert.deepEqual(run(0,'status','all'),missing);
  assert.ok(!existsSync(join(root,'.agents')));
  run(1,'install','../other');
  run(1,'unknown','all');
  assert.deepEqual(run(0,'install','codex'),['installed']);
  assert.deepEqual(run(0,'status','all'),['missing','installed','missing']);
  assert.deepEqual(run(0,'install','all'),installed);
  assert.deepEqual(run(0,'install','all'),installed);
  let source=readFileSync(resolve(import.meta.dirname,'../integration/procbox/SKILL.md'),'utf8');
  if(process.platform==='linux')source=source.replace('Windows dev server','Linux or WSL2 dev server').replaceAll('procbox.exe','procbox');
  for (const p of paths)assert.equal(readFileSync(p,'utf8'),source);
  const extra=join(dirname(paths[1]),'notes.md');
  writeFileSync(extra,'keep me');
  writeFileSync(paths[2],'my own skill');
  assert.deepEqual(run(2,'remove','all'),['installed','installed','conflict']);
  assert.ok(paths.every(p=>existsSync(p)));
  run(0,'remove','claude');
  assert.deepEqual(run(2,'install','all'),['missing','installed','conflict']);
  assert.equal(readFileSync(paths[2],'utf8'),'my own skill');
  assert.ok(!existsSync(paths[0]));
  writeFileSync(paths[2],source);
  assert.deepEqual(run(0,'remove','all'),missing);
  assert.deepEqual(run(0,'remove','all'),missing);
  assert.equal(readFileSync(extra,'utf8'),'keep me');
  const outside=join(tmp,'outside');
  mkdirSync(outside);
  rmdirSync(dirname(paths[0]));
  symlinkSync(outside,dirname(paths[0]),process.platform==='win32'?'junction':'dir');
  assert.deepEqual(run(2,'install','claude'),['conflict']);
  assert.ok(!existsSync(join(outside,'SKILL.md')));
  console.log('Passed project discovery, idempotence, conflicts, removal and junction checks.');
} finally {
  rmSync(tmp,{recursive:true,force:true,maxRetries:4});
}

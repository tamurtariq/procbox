import assert from 'node:assert/strict';
import {spawnSync} from 'node:child_process';
import {randomUUID} from 'node:crypto';
import {once} from 'node:events';
import net from 'node:net';
import {resolve} from 'node:path';
import {setTimeout as sleep} from 'node:timers/promises';

const exe=resolve(import.meta.dirname,process.platform==='win32'?'../procbox.exe':'../procbox');
const name='http-'+randomUUID();
const pb=(...args)=>spawnSync(exe,args,{windowsHide:true,timeout:30000,encoding:'utf8'});
async function bind(port=0) {
  const s=net.createServer();
  s.listen(port,'127.0.0.1');
  await once(s,'listening');
  const p=s.address().port;
  s.close();
  await once(s,'close');
  return String(p);
}
const port=await bind();
const server="const http=require('node:http');let tries=0;"+
  "http.createServer((req,res)=>{if(req.url!='/ready')return res.writeHead(404).end();"+
  "if(process.argv[2]==='hang')return;"+
  "if(process.argv[2]==='redirect')return res.writeHead(302,{Location:'/other'}).end();"+
  "res.writeHead(++tries<3?503:204).end()}).listen(+process.argv[1],'127.0.0.1')";
const start=(mode,timeout='15s')=>pb('start','--name',name,'--port',port,'--http','/ready',
  '--timeout',timeout,'--json','--',process.execPath,'-e',server,port,mode);
let run;
try {
  const first=start('delayed');
  assert.equal(first.status,0,first.stderr);
  run=JSON.parse(first.stdout);
  assert.equal(run.portState,'owned');
  assert.equal(run.httpStatus,204);
  const stopped=pb('stop',name,'--force','--id',run.id,'--json');
  assert.equal(stopped.status,0,stopped.stderr);
  assert.ok(JSON.parse(stopped.stdout).verified);
  run=null;
  for (const mode of ['redirect','hang']) {
    const failed=start(mode,'8s');
    if(failed.status===0)run=JSON.parse(failed.stdout);
    assert.equal(failed.status,1,failed.stderr);
    assert.match(failed.stderr,mode==='redirect'?/last status 302/:/HTTP readiness timed out/);
    await sleep(350);
    await bind(+port);
    assert.equal(pb('status',name).status,1);
  }
  console.log('Passed delayed HTTP readiness, redirect refusal, hung response deadline and port rebind.');
} finally {
  if(run)pb('stop',name,'--force','--id',run.id);
}

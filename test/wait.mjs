import {spawnSync} from 'node:child_process';
import {randomUUID} from 'node:crypto';
import {once} from 'node:events';
import {resolve} from 'node:path';
import {setTimeout as sleep} from 'node:timers/promises';
import net from 'node:net';
import assert from 'node:assert/strict';

const exe=resolve(import.meta.dirname,process.platform==='win32'?'../procbox.exe':'../procbox');
const name='wait-'+randomUUID();
const pb=(...args)=>spawnSync(exe,args,{encoding:'utf8',windowsHide:true,timeout:30000});
function report(status,...args){
  const r=pb(...args,'--json');
  assert.equal(r.status,status,r.stderr+r.stdout);
  return JSON.parse(r.stdout);
}
const server=net.createServer();
server.listen(0,'127.0.0.1');
await once(server,'listening');
const port=String(server.address().port);
server.close();
await once(server,'close');
const script="let count=0;require('http').createServer((req,res)=>{"+
  "if(req.url==='/stuck')return;"+
  "res.writeHead(++count<2?503:200).end()}).listen(+process.argv[1],'127.0.0.1',()=>{"+
  "console.log('first line');console.log('second line');console.log(process.argv[2])})";
const start=tag=>{
  const r=pb('start','--name',name,'--port',port,'--json','--',process.execPath,'-e',script,port,tag);
  assert.equal(r.status,0,r.stderr);
  return JSON.parse(r.stdout);
};
const stop=id=>report(0,'stop',name,'--id',id,'--force');
let job;
try{
  job=start('original');
  const id=job.id;
  const ok=report(0,'wait',name,'--id',id,'--http','/ready');
  assert.equal(ok.httpStatus,200);
  assert.equal(ok.id,id);
  assert.equal(report(0,'wait',name).portState,'owned');
  assert.match(report(2,'wait',name,'--http','/stuck','--timeout','1s').error,/timed out/);
  assert.equal(report(0,'status',name,'--id',id)[0].id,id);
  assert.equal(report(0,'logs',name,'--tail','2','--id',id).log.trim().replaceAll('\r',''),'second line\noriginal');
  assert.equal(pb('logs',name,'--tail','0').status,1);
  assert.equal(pb('stop',name,'--id=').status,1);
  assert.equal(pb('wait',name,'--http=').status,1);
  assert.ok(stop(id).verified);
  await sleep(300);
  job=start('replacement');
  assert.notEqual(job.id,id);
  for(const verb of ['status','wait','logs']){
    const response=report(2,verb,name,'--id',id);
    const failure=verb==='status'?response[0]:response;
    assert.match(failure.error,/run ID changed/);
    assert.equal(failure.log,undefined);
  }
  assert.equal(report(0,'wait',name,'--id',job.id,'--http','/ready').httpStatus,200);
  assert.equal(pb('logs',name,'--tail','1').stdout.trim(),'replacement');
  assert.ok(stop(job.id).verified);
  job=null;
  await sleep(300);
  const gone=report(2,'wait',name,'--timeout','1s');
  assert.ok(gone.error);
  assert.equal(gone.active,-1);
  console.log('Passed HTTP retry, non-destructive timeout, log tails, stale and missing run checks.');
}finally{
  if(job)pb('stop',name,'--id',job.id,'--force');
}

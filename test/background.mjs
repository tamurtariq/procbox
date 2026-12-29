import {spawnSync} from 'node:child_process';
import {randomUUID} from 'node:crypto';
import {once} from 'node:events';
import {resolve} from 'node:path';
import {setTimeout as sleep} from 'node:timers/promises';
import net from 'node:net';
import assert from 'node:assert/strict';

const name='test-'+randomUUID();
const fixture=resolve(import.meta.dirname,'fixture.cjs');
const exe=resolve(import.meta.dirname,process.platform==='win32'?'../procbox.exe':'../procbox');
const pb=(...args)=>spawnSync(exe,args,{encoding:'utf8',windowsHide:true,timeout:25000});
const bind=async (port=0)=>{
 const listener=net.createServer();
 listener.listen(port,'127.0.0.1');
 await once(listener,'listening');
 const assigned=listener.address().port;
 listener.close();
 await once(listener,'close');
 return String(assigned);
};
const port=await bind();
const start=(n,p,...argv)=>pb('start','--name',n,'--port',p,'--json','--','node',...argv);
let job;
try{
 const first=start(name,port,fixture,'early',port,name);
 assert.equal(first.status,0,first.stderr);
 job=JSON.parse(first.stdout);
 assert.equal(job.portState,'owned');
 await sleep(350);
 const [live]=JSON.parse(pb('status',name,'--json').stdout);
 assert.equal(live.id,job.id);
 assert.ok(!live.pids.includes(live.rootPid));
 assert.equal(start(name,await bind(),'-v').status,1);
 assert.equal(start(name+'b',port,'-v').status,1);
 assert.equal(start(name+'b',await bind(),'-v').status,1);
 assert.equal(pb('stop',name,'--id','stale','--force').status,2);
 const last=pb('stop',name,'--id',job.id,'--force','--json');
 assert.equal(last.status,0,last.stderr);
 assert.equal(JSON.parse(last.stdout).verified,true);
 await bind(Number(port));
 // The child stays on a different port. A startup timeout must close that
 // job, even though the caller never received a run ID.
 const wrongPort=await bind();
 const timeout=start(name+'c',port,fixture,'direct',wrongPort,name);
 assert.equal(timeout.status,1,timeout.stderr);
 assert.match(timeout.stderr,/did not own TCP port/);
 await sleep(350);
 await bind(Number(wrongPort));
 assert.equal(pb('status',name+'c','--json').status,1);
 console.log('Passed background startup, detached child, duplicate name, occupied port, early failure, stale ID, timeout cleanup and verified stop.');
}finally{
 if(job)pb('stop',name,'--id',job.id,'--force');
}

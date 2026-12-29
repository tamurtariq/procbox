import {spawnSync} from 'node:child_process';
import {randomUUID} from 'node:crypto';
import {resolve} from 'node:path';
import {once} from 'node:events';
import net from 'node:net';
import assert from 'node:assert/strict';

assert.equal(process.platform,'linux');
const name='term-'+randomUUID();
const exe=resolve(import.meta.dirname,'../procbox');
function pb(code,...args){
  const r=spawnSync(exe,args,{encoding:'utf8',timeout:25000});
  assert.equal(r.status,code,r.stderr+r.stdout);
  return r.stdout&&JSON.parse(r.stdout);
}
pb(17,'run','--name',name,'--','sh','-c','exit 17');
const s=net.createServer();
s.listen(0,'127.0.0.1');
await once(s,'listening');
const port=String(s.address().port);
s.close();
await once(s,'close');
const script="process.on('SIGTERM',()=>console.log('term'));require('net').createServer().listen(+process.argv[1],'127.0.0.1')";
const job=pb(0,'start','--name',name,'--port',port,'--json','--',process.execPath,'-e',script,port);
try{
  assert.ok(pb(0,'status','--json').some(r=>r.id===job.id));
  assert.ok(job.listenerPids.includes(job.rootPid));
  const soft=pb(2,'stop',name,'--id',job.id,'--json');
  assert.equal(soft.verified,false);
  assert.equal(soft.portState,'owned');
  assert.equal(pb(0,'logs',name,'--id',job.id,'--json').log.trim(),'term');
  const hard=pb(0,'stop',name,'--id',job.id,'--force','--json');
  assert.ok(hard.verified&&hard.forced);
  assert.equal(hard.active,0);
  assert.equal(hard.portState,'free');
}finally{
  spawnSync(exe,['stop',name,'--id',job.id,'--force'],{timeout:9000});
}
console.log('Passed foreground exit, job listing, listener identity and forced shutdown.');

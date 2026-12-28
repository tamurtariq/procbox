import assert from 'node:assert/strict';
import {spawn,spawnSync} from 'node:child_process';
import {once} from 'node:events';
import {randomUUID} from 'node:crypto';
import net from 'node:net';
import {resolve} from 'node:path';
import {setTimeout as sleep} from 'node:timers/promises';

const exe = resolve(import.meta.dirname,'../procbox.exe');
const fixture = resolve(import.meta.dirname,'fixture.cjs');
const name = 'fixture-'+randomUUID();
const hidden = {windowsHide:true,timeout:10000,encoding:'utf8'};
const call = (...args)=>spawnSync(exe,args,hidden);
const listener=net.createServer();
listener.listen(0,'127.0.0.1');
await once(listener,'listening');
const port=String(listener.address().port);
const args=['run','--name',name,'--port',port,'--','node',fixture,'early',port,name];
try {
  assert.match(call(...args).stderr,/already in use/);
} finally {
  listener.close();
  await once(listener,'close');
}
const supervisor=spawn(exe,args,{...hidden,timeout:30000,stdio:'inherit'});
const done=once(supervisor,'exit');
try {
  let info;
  for(let i=0;i<40;i++){
    await sleep(100);
    const status=call('status',name,'--json');
    if(status.status===0){
      info=JSON.parse(status.stdout)[0];
      if(info.portState==='owned' && !info.pids.includes(info.rootPid)) break;
    }
  }
  assert.equal(info?.portState,'owned');
  assert.ok(!info.pids.includes(info.rootPid));
  const dup=call('run','--name',name,'--','node','-v');
  assert.equal(dup.status,1);
  assert.match(dup.stderr,/cannot reserve/);
  const soft=call('stop',name,'--json');
  assert.equal(soft.status,2);
  assert.equal(JSON.parse(soft.stdout).verified,false);
  supervisor.kill();
  await done;
  for(let i=0;i<60;i++){
    try {
      listener.listen(Number(port),'127.0.0.1');
      await once(listener,'listening');
      break;
    } catch {await sleep(50);}
  }
  assert.ok(listener.listening,'port still held after supervisor crash');
  assert.equal(call('status',name,'--json').status,1);
} finally {
  if(listener.listening)listener.close();
  supervisor.kill();
}
const child=call('run','--name',name,'--','node','-e','process.exit(23)');
assert.equal(child.status,23);
console.log('Passed occupied port, duplicate launch, unverified soft stop, crash cleanup and exit-code checks.');

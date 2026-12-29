import {spawn, execFileSync} from 'node:child_process';
import {randomUUID} from 'node:crypto';
import {once} from 'node:events';
import {copyFileSync,mkdtempSync,writeFileSync,rmSync,existsSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {join, resolve, dirname, basename} from 'node:path';
import net from 'node:net';
import {setTimeout as sleep} from 'node:timers/promises';
import assert from 'node:assert/strict';

const host = '127.0.0.1';
const exe = resolve(import.meta.dirname, process.platform==='win32'?'../procbox.exe':'../procbox');
const lab = resolve(process.env.PROCBOX_LAB || join(import.meta.dirname,'../../.procbox-lab'));
const tools = process.argv.slice(2);
if(!tools.length) tools.push('procbox');
const cases = (process.env.CASES || 'direct,nested,early,pnpm,reuse').split(',');
const hidden = {stdio:'ignore',windowsHide:true};
async function bind(port=0) {
  const s = net.createServer(socket=>socket.destroy());
  s.listen(port,host);
  await once(s,'listening');
  const value = s.address().port;
  s.close();
  await once(s,'close');
  return value;
}
async function ask(port,msg='who') {
  const s = net.connect(port,host);
  s.setTimeout(700,()=>s.destroy());
  let reply='';
  s.on('data',d=>reply+=d);
  try {
    const done = once(s,'close');
    s.write(msg);
    await done;
    return reply;
  } catch { return ''; }
  finally { s.destroy(); }
}
async function waitFor(test,ms=5500){
  const end=Date.now()+ms;
  do {const r=await test(); if(r) return r; await sleep(60);} while(Date.now()<end);
  throw Error('timed out waiting for fixture or supervisor');
}
function cli(cwd,env,cmd,args) {
  const child=spawn(cmd,args,{cwd,env,windowsHide:true,timeout:30000,stdio:['ignore','pipe','pipe']});
  let out='',err='';
  child.stdout.on('data',d=>out+=d);
  child.stderr.on('data',d=>err+=d);
  const done=once(child,'close').then(([code])=>({code,out:out.trim(),err:err.trim()}));
  return {child,done};
}
async function test(tool,scenario){
  const root=mkdtempSync(join(resolve(tmpdir()),'procbox-'));
  const a=join(root,'a'), b=join(root,'b');
  const git=(...args)=>execFileSync('git',args,{...hidden,cwd:root});
  git('init','-q','a');
  git('-C','a','-c','user.name=Test','-c','user.email=test@example.invalid','-c','commit.gpgsign=false','commit','-q','--allow-empty','-m','fixture');
  git('-C','a','worktree','add','-q','--detach',b);
  for(const dir of [a,b])copyFileSync(join(import.meta.dirname,'fixture.cjs'),join(dir,'fixture.cjs'));
  const env={...process.env,BGPROC_DATA_DIR:join(root,'bg'),PORTPILOT_CONFIG_DIR:join(root,'config'),
    PORTPILOT_HOME:join(root,'pp'),PORTPILOT_CORE:join(lab,'portpilot/dist/core')};
  const node=process.execPath;
  const side=await bind();
  const tag=randomUUID();
  const sibling=spawn(node,['fixture.cjs','direct',String(side),tag],{...hidden,cwd:b});
  let handle,decoy;
  const port=await bind();
  const id=randomUUID();
  try{
    const check=await waitFor(()=>ask(side));
    assert.equal(check,tag+':'+sibling.pid);
    let args=['node','fixture.cjs',scenario,String(port),id];
    if(scenario==='pnpm'||scenario==='npm'){
      writeFileSync(join(a,'pnpm-workspace.yaml'),'verifyDepsBeforeRun: false\n');
      writeFileSync(join(a,'package.json'),JSON.stringify({name:'fixture',private:true,packageManager:'pnpm@11.18.0',
        scripts:{dev:'node fixture.cjs direct '+port+' '+id}}));
      const pm=join(lab,'node_modules/pnpm/bin/pnpm.cjs');
      if(scenario==='pnpm'&&!existsSync(pm)) throw Error('Install pnpm@11.18.0 in PROCBOX_LAB for this test');
      args=scenario==='npm'?['npm','run','dev']:['node',pm,'run','dev'];
    }
    const cmd=(exe,args)=>cli(a,env,exe,args);
    let stop,started={code:0};
    if(tool==='native'){
      handle=cmd(args[0],args.slice(1));
      stop=async()=>({code:handle.child.kill()?0:1});
    } else if(tool==='bgproc'){
      const bg=(...args)=>cmd(node,[join(lab,'node_modules/bgproc/dist/cli.mjs'),...args]).done;
      started=await bg('start','-n','web','--',...args);
      stop=()=>bg('stop','web');
    } else if(tool==='portpilot'){
      const pp=(...args)=>cmd(node,[join(import.meta.dirname,'portpilot.mjs'),...args]).done;
      started=await pp('start',String(port),...args);
      stop=()=>pp('stop',String(port));
    } else if(tool==='procbox'){
      handle=cmd(exe,['run','--name','web','--port',String(port),'--',...args]);
      stop=()=>cmd(exe,['stop','web','--verify','--force','--json']).done;
    } else throw Error('Unknown tool '+tool);
    if(started.code)console.error('start:',started);
    // Cold package-manager startup can exceed 5.5s on Windows. Allow the
    // standard 15s startup budget without changing any shutdown checks.
    const packageScript=scenario==='npm'||scenario==='pnpm';
    const before=await waitFor(()=>ask(port),packageScript?15000:5500);
    assert.ok(before.startsWith(id+':'));
    await sleep(350);
    if(tool==='procbox'){
      const status=JSON.parse((await cmd(exe,['status','--json']).done).out);
      assert.equal(status[0].portState,'owned');
      assert.equal(status[0].name,'web');
      const stale=await cmd(exe,['stop','web','--id','stale','--force','--json']).done;
      assert.equal(stale.code,2);
      assert.equal(await ask(port),before);
      assert.deepEqual(JSON.parse((await cli(b,env,exe,['status','--json']).done).out),[]);
      assert.ok((await cmd(exe,['logs','web']).done).out.includes('ready') || ['early','nested'].includes(scenario));
    }
    if(scenario==='reuse'){
      assert.equal(await ask(port,'release-'+id),'released');
      decoy=spawn(node,['fixture.cjs','direct',String(port),tag],{...hidden,cwd:b});
      assert.equal(await waitFor(()=>ask(port)),tag+':'+decoy.pid);
    }
    const result=await stop();
    await sleep(400);
    const after=await ask(port);
    const free=await bind(port).then(()=>true,()=>false);
    const siblingOK=(await ask(side))===check;
    const changed=scenario==='reuse';
    const row={tool,scenario,start:started.code,stop:result.code,listener:after===before?'original':after===tag+':'+decoy?.pid?'replacement':after?'unknown':'none',free,siblingOK};
    console.log(JSON.stringify(row));
    if(process.env.VERBOSE)console.error(result);
    assert.ok(siblingOK);
    if(changed)assert.equal(row.listener,'replacement');
    if(tool==='procbox'){
      const report=JSON.parse(result.out);
      assert.equal(report.verified,!changed);
      assert.equal(report.active,0);
      assert.equal(report.portState,changed?'foreign':'free');
      assert.equal(result.code,changed?2:0);
      assert.equal(free,!changed);
      assert.equal((await handle.done).code,0);
    }
  } finally {
    for(const [p,t] of [[side,tag],[port,decoy?tag:id]]) {
      if((await ask(p)).startsWith(t+':')) await ask(p,'stop-'+t);
    }
    for(const p of [decoy,sibling,handle?.child]) if(p && p.exitCode===null)p.kill();
    if(handle && process.env.VERBOSE) console.error(await handle.done);
    await sleep(180);
    assert.equal(dirname(root),resolve(tmpdir()));
    assert.match(basename(root),/^procbox-[A-Za-z0-9_-]+$/);
    rmSync(root,{recursive:true,force:true,maxRetries:4,retryDelay:200});
  }
}
for(const tool of tools)for(const scenario of cases){
  try{await test(tool,scenario);}
  catch(e){ console.error(tool,scenario,e); process.exitCode=1; }
}

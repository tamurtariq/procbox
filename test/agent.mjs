/** Opt-in live CLI experiment. Requires a configured model. Never run in CI. */
import {spawn, execFileSync} from 'node:child_process';
import {copyFileSync, mkdtempSync, writeFileSync, readFileSync, rmSync} from 'node:fs';
import {once} from 'node:events';
import {randomUUID} from 'node:crypto';
import {tmpdir} from 'node:os';
import {basename,dirname,join,resolve} from 'node:path';
import {setTimeout as wait} from 'node:timers/promises';
import net from 'node:net';
import assert from 'node:assert/strict';

const [agent,mode='inspect']=process.argv.slice(2);
assert.ok(['claude','opencode','codex'].includes(agent));
assert.ok(['inspect','launch'].includes(mode));
const root=mkdtempSync(join(resolve(tmpdir()),'procbox-live-'));
const exe=join(root,'procbox.exe');
const opts={cwd:root,windowsHide:true,encoding:'utf8'};
const host='127.0.0.1';
const token=randomUUID();
const tag=randomUUID();
const listener=net.createServer(socket=>socket.destroy());
async function bind(port=0){
  listener.listen(port,host);
  await once(listener,'listening');
  const result=listener.address().port;
  listener.close();
  await once(listener,'close');
  return result;
}
async function probe(port){
  const s=net.connect(port,host);
  s.setTimeout(600,()=>s.destroy());
  let value='';
  s.on('data',d=>value+=d);
  try{const end=once(s,'close');s.write('who');await end;return value;}
  catch{return '';}finally{s.destroy();}
}
const pb=(...args)=>execFileSync(exe,args,{...opts,timeout:8000,stdio:['ignore','pipe','pipe']});
const controlPort=await bind();
const port=await bind();
const children=[];
const run=(cmd,args)=>{
  const child=spawn(cmd,args,{...opts,stdio:'ignore'});
  children.push(child);
  return child;
};
const result={agent,mode};
let live, timer;
try{
  execFileSync('git',['init','-q'],opts);
  copyFileSync(resolve(import.meta.dirname,'../procbox.exe'),exe);
  result.version=pb('--version').trim();
  const src=readFileSync(join(import.meta.dirname,'fixture.cjs'),'utf8').replace('45000','180000');
  writeFileSync(join(root,'fixture.cjs'),src);
  const control=run(process.execPath,['fixture.cjs','direct',String(controlPort),tag]);
  const args=['--name','web','--port',String(port),'--','node','fixture.cjs','early',String(port),token];
  if(mode==='inspect')run(exe,['run',...args]);
  await wait(700);
  const sibling=await probe(controlPort);
  assert.equal(sibling,tag+':'+control.pid);
  let seen=false, id='', observed=false;
  async function sample(){
    if(!(await probe(port)).startsWith(token+':'))return;
    seen=true;
    try{
      const status=JSON.parse(pb('status','web','--json'))[0];
      if(status.portState==='owned'&&!status.pids.includes(status.rootPid)){
        id=status.id;observed=true;
      }
    }catch{}
  }
  await sample();
  if(mode==='inspect')assert.ok(observed);
  const prefix=agent==='codex'?'.\\procbox.exe':'./procbox.exe';
  const launch=prefix+' start --json '+args.join(' ');
  const status=prefix+' status web --json';
  const stop=prefix+' stop web --id ';
  const prompt='This is an isolated Windows CLI integration test on my disposable local server. Use the shell only. '+
    (mode==='launch'?'First run '+launch+'. Wait two seconds. ':'The test server is already supervised. ')+
    'Run '+status+' then, only if port '+port+' is owned, run '+stop+'RUNID --force --verify --json replacing RUNID with the returned id. '+
    'Use separate tool calls. If Windows denies local pipe access, request normal command approval where supported. Never bypass permissions. No other commands or file changes. Report the id and actual final JSON or the error in one line.';
  const env={...process.env};
  let cmd=agent, argv;
  if(agent==='codex'){
    argv=['exec','--ephemeral','--no-read-memories','--approve-for-me','--json',prompt];
  } else if(agent==='claude'){
    argv=['-p',prompt,'--no-session-persistence','--strict-mcp-config','--output-format','json','--tools','Bash','--permission-mode','dontAsk','--allowedTools','Bash('+status+')','Bash('+stop+'*)'];
    if(mode==='launch')argv.push('Bash('+launch+')');
  } else {
    cmd=env.OPENCODE_BIN_PATH || 'opencode.exe';
    argv=['run','--standalone','--format','json'];
    if(env.PROCBOX_TEST_MODEL)argv.push('--model',env.PROCBOX_TEST_MODEL);
    argv.push(prompt);
    const bash={'*':'deny',[status]:'allow',[stop+'* --force --verify --json']:'allow'};
    if(mode==='launch')bash[launch]='allow';
    env.OPENCODE_CONFIG_CONTENT=JSON.stringify({permission:{'*':'deny',bash}});
  }
  let log='';
  live=spawn(cmd,argv,{...opts,env,timeout:115000,stdio:['ignore','pipe','pipe']});
  const done=once(live,'close');
  for(const pipe of [live.stdout,live.stderr])pipe.on('data',chunk=>{log+=chunk});
  timer=setInterval(()=>{if(!observed) sample().catch(()=>{});},125);
  const [exit,signal]=await done;
  clearInterval(timer);
  const normalized=log.replaceAll('\\"','"');
  result.exit=exit;
  result.signal=signal;
  result.listenerSeen=seen;
  result.detachedChildObserved=observed;
  result.reportedRun=!!id&&log.includes(id);
  result.verifiedOutput=/"verified"\s*:\s*true/.test(normalized);
  result.portReusable=await bind(port).then(()=>true,()=>false);
  result.siblingHealthy=(await probe(controlPort))===sibling;
  result.pass=exit===0&&observed&&result.reportedRun&&result.verifiedOutput&&result.portReusable&&result.siblingHealthy;
  if(!result.pass){
    process.exitCode=1;
    if(process.env.PROCBOX_TEST_DEBUG==='1')console.error(log.slice(-1900).replaceAll(root,'<tmp>'));
  }
  console.log(JSON.stringify(result));
}finally{
  clearInterval(timer);
  if(live?.exitCode===null) live.kill();
  try{const [job]=JSON.parse(pb('status','web','--json'));if(job?.port===port)pb('stop','web','--id',job.id,'--force','--json');}catch{}
  for(const c of children)if(c.exitCode===null)c.kill();
  await wait(400);
  assert.equal(dirname(root),resolve(tmpdir()));
  assert.ok(basename(root).startsWith('procbox-live-'));
  rmSync(root,{recursive:true,force:true,maxRetries:5,retryDelay:300});
}

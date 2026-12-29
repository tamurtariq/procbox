// Real, quota-consuming Windows CLIs, Linux process and independent WSL2 observer.
import {spawn,execFileSync} from 'node:child_process';
import {once} from 'node:events';
import {createInterface} from 'node:readline';
import {mkdtempSync,copyFileSync,realpathSync} from 'node:fs';
import {rm} from 'node:fs/promises';
import {join,resolve} from 'node:path';
import {tmpdir} from 'node:os';
import assert from 'node:assert/strict';

const agent=process.argv[2];
assert.equal(process.platform,'win32');
assert.ok(['claude','codex','opencode','fixture'].includes(agent));
// Resolve the Windows 8.3 alias before WSL converts it to a literal Linux
// path. Both the agent and observer must see the very same worktree.
const cwd=realpathSync.native(mkdtempSync(join(tmpdir(),'pb-wsl-')));
const options={cwd,windowsHide:true,encoding:'utf8'};
const wsl=['-d','Ubuntu','--exec'];
let observer,client;
try{
  execFileSync('git',['init','-q'],options);
  copyFileSync(resolve(import.meta.dirname,'../procbox'),join(cwd,'procbox'));
  copyFileSync(resolve(import.meta.dirname,'wsl-observer.py'),join(cwd,'observer.py'));
  const version=execFileSync('wsl.exe',[...wsl,'./procbox','version'],options).trim();
  observer=spawn('wsl.exe',[...wsl,'python3','observer.py','observe'],{...options,stdio:['pipe','pipe','inherit'],timeout:275000});
  const end=once(observer,'close');
  const lines=createInterface({input:observer.stdout})[Symbol.asyncIterator]();
  const port=Number((await lines.next()).value);
  assert.ok(port>0&&port<=65535);
  const cli='wsl.exe -d Ubuntu --exec ./procbox ';
  const start=cli+'start --name web --port '+port+' --json -- python3 observer.py launch '+port;
  const status=cli+'status web --json';
  const stop=cli+'stop web --id ';
  const tail=' --force --verify --json';
  const prompt='Test this disposable WSL2 job from Windows. Use only these three shell calls separately, exactly as written. First run '+start+
    ' then run '+status+' and confirm the job owns TCP '+port+'. Only if owned, run '+stop+'RUNID'+tail+
    ' replacing RUNID with its actual id. Report the actual run ID and final JSON. No file edits or other actions. Request normal permission if needed.';
  const env={...process.env};
  let log='',exit=0;
  if(agent==='fixture'){
    const call=cmd=>execFileSync('wsl.exe',cmd.split(' ').slice(1),options);
    const id=JSON.parse(call(start)).id;
    assert.equal(JSON.parse(call(status))[0].id,id);
    await new Promise(r=>setTimeout(r,700));
    log=call(stop+id+tail);
  }else{
    let cmd=agent, args;
    if(agent==='claude'){
      args=['-p',prompt,'--no-session-persistence','--strict-mcp-config','--output-format','json','--tools','Bash','--permission-mode','dontAsk','--allowedTools',...[start,status,stop+'*'+tail].map(c=>'Bash('+c+')')];
    }else if(agent==='codex'){
      args=['exec','--ephemeral','--no-read-memories','--approve-for-me','--json',prompt];
    }else{
      cmd=env.OPENCODE_BIN_PATH||'opencode.exe';
      args=['run','--standalone','--format','json'];
      if(env.PROCBOX_TEST_MODEL)args.push('--model',env.PROCBOX_TEST_MODEL);
      args.push(prompt);
      env.OPENCODE_CONFIG_CONTENT=JSON.stringify({permission:{'*':'deny',bash:{'*':'deny',[start]:'allow',[status]:'allow',[stop+'*'+tail]:'allow'}}});
    }
    client=spawn(cmd,args,{...options,env,stdio:['ignore','pipe','pipe'],timeout:190000});
    for(const stream of [client.stdout,client.stderr])stream.on('data',d=>log+=d);
    [exit]=await once(client,'close');
  }
  observer.stdin.end('done\n');
  const {run,portReusable,siblingHealthy}=JSON.parse((await lines.next()).value);
  const [observerExit]=await end;
  const reportedRun=!!run&&log.includes(run);
  const verified=/"verified"\s*:\s*true/.test(log.replaceAll('\\"','"'));
  const pass=exit===0&&observerExit===0&&reportedRun&&verified&&portReusable&&siblingHealthy;
  console.log(JSON.stringify({agent,version,exit,detachedChild:!!run,reportedRun,verified,portReusable,siblingHealthy,pass}));
  if(!pass&&env.PROCBOX_TEST_DEBUG==='1')console.error(log.slice(-1200).replaceAll(cwd,'<temp>'));
  assert.ok(pass);
}finally{
  if(client?.exitCode===null)client.kill();
  if(observer?.exitCode===null){
    const ended=once(observer,'close');
    observer.stdin.end();
    await ended;
  }
  // WSL can hold a directory handle briefly after the last client exits.
  await rm(cwd,{recursive:true,force:true,maxRetries:10,retryDelay:300});
}

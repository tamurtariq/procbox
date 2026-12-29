// Opt-in Windows fixture. No feeds, credentials, persistent SDK changes or external services.
import assert from 'node:assert/strict';
import {spawnSync} from 'node:child_process';
import {randomUUID} from 'node:crypto';
import {once} from 'node:events';
import {mkdtempSync,rmSync,writeFileSync} from 'node:fs';
import http from 'node:http';
import net from 'node:net';
import {tmpdir} from 'node:os';
import {basename,dirname,join,resolve} from 'node:path';

const sdk=spawnSync('dotnet',['--list-sdks'],{encoding:'utf8',windowsHide:true,timeout:10000});
if(sdk.error && sdk.error.code!=='ENOENT')throw sdk.error;
if(!sdk.error && sdk.status!==0)throw Error('Cannot list .NET SDKs');
if(!sdk.stdout?.trim()){
  if(process.argv.includes('--require-sdk'))throw Error('CI requires a .NET SDK');
  console.log('SKIP dotnet run: no .NET SDK installed');
  process.exit(0);
}

const root=mkdtempSync(join(resolve(tmpdir()),'procbox-dotnet-'));
const exe=resolve(import.meta.dirname,'../procbox.exe');
const env={...process.env,DOTNET_CLI_HOME:root,DOTNET_NOLOGO:'1',DOTNET_CLI_TELEMETRY_OPTOUT:'1',
  DOTNET_CLI_WORKLOAD_UPDATE_NOTIFY_DISABLE:'1',NUGET_PACKAGES:join(root,'packages')};
function exec(program,...args){
  const result=spawnSync(program,args,{cwd:root,env,encoding:'utf8',windowsHide:true,timeout:90000});
  if(result.error)throw result.error;
  assert.equal(result.status,0,result.stderr+result.stdout);
  return result.stdout.trim();
}
const name='sdk-'+randomUUID();
const token=randomUUID();
const sibling=http.createServer((req,res)=>res.end(token));
const address='127.0.0.1';
async function bind(port=0){
  const server=net.createServer();
  server.listen(port,address);
  await once(server,'listening');
  const assigned=server.address().port;
  server.close();
  await once(server,'close');
  return assigned;
}
async function check(port,expected){
  const res=await fetch('http://127.0.0.1:'+port+'/health',{signal:AbortSignal.timeout(3000)});
  assert.equal(await res.text(),expected);
}
let job;
try{
  const version=exec('dotnet','--version');
  console.log('Testing dotnet run with SDK',version);
  const major=Number(version.split('.')[0]);
  assert.ok(major>=8,'Use .NET SDK 8 or newer');
  writeFileSync(join(root,'NuGet.Config'),'<configuration><packageSources><clear /></packageSources></configuration>');
  writeFileSync(join(root,'demo.csproj'),'<Project Sdk="Microsoft.NET.Sdk.Web"><PropertyGroup>'+
    '<TargetFramework>net'+major+'.0</TargetFramework><ImplicitUsings>enable</ImplicitUsings>'+
    '</PropertyGroup></Project>');
  writeFileSync(join(root,'Program.cs'),'var app = WebApplication.Create(args);\n'+
    'app.MapGet("/health", () => "owned");\napp.Run();\n');
  exec('dotnet','restore','--configfile','NuGet.Config');
  exec('dotnet','build','--disable-build-servers','--no-restore');
  sibling.listen(0,address);
  await once(sibling,'listening');
  const side=sibling.address().port;
  const port=await bind();
  await check(side,token);
  job=JSON.parse(exec(exe,'start','--name',name,'--port',String(port),'--http','/health',
    '--timeout','45s','--json','--','dotnet','run','--no-build','--no-restore','--no-launch-profile',
    '--','--urls','http://127.0.0.1:'+port));
  assert.equal(job.httpStatus,200);
  assert.equal(job.portState,'owned');
  await check(port,'owned');
  await check(side,token);
  const last=JSON.parse(exec(exe,'stop',name,'--force','--id',job.id,'--verify','--json'));
  assert.equal(last.verified,true);
  assert.equal(last.active,0);
  assert.equal(last.portState,'free');
  job=null;
  await bind(port);
  await check(side,token);
  console.log('Passed dotnet run, HTTP readiness, verified stop, rebind and sibling isolation.');
}finally{
  if(job)spawnSync(exe,['stop',name,'--force','--id',job.id],{cwd:root,windowsHide:true,timeout:10000});
  sibling.close();
  sibling.closeAllConnections();
  assert.equal(dirname(root),resolve(tmpdir()));
  assert.match(basename(root),/^procbox-dotnet-[a-zA-Z0-9_-]+$/);
  rmSync(root,{recursive:true,force:true,maxRetries:5,retryDelay:250});
}

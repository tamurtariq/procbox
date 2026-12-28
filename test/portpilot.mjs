// Run the unmodified core in a fresh CLI process, without proxy, CA or hosts setup.
import {pathToFileURL} from 'node:url';
import {join} from 'node:path';
const core = name => import(pathToFileURL(join(process.env.PORTPILOT_CORE, name+'.js')));
const {addProject} = await core('config');
const {startProject,stopProject} = await core('process');
const [action,port,...args] = process.argv.slice(2);
if(action === 'start'){
  const command = args.map(a=>a.includes(' ') ? '"'+a+'"' : a).join(' ');
  addProject({name:'web',path:process.cwd(),framework:'custom',command},{port:Number(port)});
}
const result = action==='start' ? await startProject('web',{detached:true,readyTimeoutMs:3500}) : await stopProject('web');
console.log(JSON.stringify(result));
process.exitCode = result.success ? 0 : 1;

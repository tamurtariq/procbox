// Reproduce a dev server whose launcher exits before the listening child.
const {spawn} = require('node:child_process');
if (process.argv[2] !== 'worker') {
  const worker = spawn(process.execPath, [__filename, 'worker'], {
    detached: true, windowsHide: true, stdio: 'ignore'
  });
  worker.unref();
} else {
  require('node:http').createServer((req, res) => res.end('Hello from ProcBox\n'))
    .listen(43173, '127.0.0.1');
  setTimeout(() => process.exit(0), 60000);
}

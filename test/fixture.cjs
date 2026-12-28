const net = require('node:net');
const {spawn} = require('node:child_process');
const [mode, port, tag] = process.argv.slice(2);
const deadline = setTimeout(() => process.exit(0), 45000);
if (mode === 'early' || mode === 'nested') {
  const child = spawn(process.execPath, [__filename, 'direct', port, tag],
    {windowsHide:true, detached:true, stdio:'ignore'});
  child.unref();
  if (mode === 'early') clearTimeout(deadline);
} else {
  const server = net.createServer(s => {
    s.on('error', () => {});
    s.setTimeout(1200, () => s.destroy());
    s.once('data', data => {
      const cmd = data.toString();
      if (cmd === 'stop-' + tag) {
        s.end('bye', () => process.exit(0));
      } else if (cmd === 'release-' + tag) {
        server.close();
        s.end('released');
      } else {
        s.end(tag + ':' + process.pid);
      }
    });
  });
  server.listen(+port, '127.0.0.1', () => console.log('ready', tag, process.pid));
}

// Fail if the port cannot actually be rebound.
const socket = require('node:net').createServer();
socket.listen(43173, '127.0.0.1', () => {
  console.log('Bound 127.0.0.1:43173 successfully.');
  socket.close();
});

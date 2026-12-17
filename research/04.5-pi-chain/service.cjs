// 受控服务：只监听环回地址，两个任务内容相同但 PID、端口和标记不同。
const net = require('node:net');
const tag = process.argv[2];
const server = net.createServer(socket => {
  socket.setTimeout(2000, () => socket.destroy());
  socket.on('data', () => {
    process.stderr.write('PING ' + tag + '\n');
    socket.end(tag + ':' + process.pid + '\n');
  });
});
server.listen(0, '127.0.0.1', () => {
  process.stdout.write('READY ' + tag + ' ' + process.pid + ' ' + server.address().port + '\n');
});
setTimeout(() => process.exit(70), 22000).unref();

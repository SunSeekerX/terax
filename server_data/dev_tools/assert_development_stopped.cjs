const net = require("node:net");

const probe = (host, port) => new Promise((resolve, reject) => {
  const socket = net.createConnection({ host, port });
  socket.setTimeout(1500);
  socket.once("connect", () => { socket.destroy(); resolve(true); });
  socket.once("timeout", () => {
    socket.destroy();
    reject(new Error("无法确认本机 " + port + " 是否空闲, 已拒绝重建"));
  });
  socket.once("error", (error) => {
    socket.destroy();
    if (["ECONNREFUSED", "EADDRNOTAVAIL", "ENETUNREACH"].includes(error.code)) resolve(false);
    else reject(new Error("检查本机 " + port + " 失败, 已拒绝重建", { cause: error }));
  });
});

exports.assertDevelopmentStopped = async (ports, services) => {
  const probes = await Promise.all(ports.flatMap((port) => ["127.0.0.1", "::1"].map(async (host) => await probe(host, port) ? port : null)));
  const occupied = [...new Set(probes.filter((port) => port !== null))];
  if (occupied.length) throw new Error("本机 " + occupied.join(", ") + " 正在监听, 请先停止本项目 " + services + " 后重跑原命令; 不会自动杀进程");
};

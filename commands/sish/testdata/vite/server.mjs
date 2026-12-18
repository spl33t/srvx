import { createServer } from 'vite';
import { writeFileSync } from 'node:fs';

if (!process.env.SRVX_SISH_VITE_IP) {
  throw new Error('Set SRVX_SISH_VITE_IP to the test VPS public IPv4');
}
const server = await createServer({
  root: import.meta.dirname,
  server: {
    host: '127.0.0.1', port: 39656, strictPort: true,
    hmr: { protocol: 'wss', host: process.env.SRVX_SISH_VITE_IP, clientPort: 8445 },
  },
});
await server.listen();
writeFileSync(new URL('./ready.json', import.meta.url), JSON.stringify({ token: server.config.webSocketToken }));
console.log('VITE_READY');

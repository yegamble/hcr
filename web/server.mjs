// Production entry point (`npm start`). It exists for one reason: Next.js
// keeps an X-Forwarded-For header sent by the visitor, and the API limits
// reports and sign-ins by that address. Here the header is replaced with an
// address the visitor cannot choose before Next.js sees the request.
import { createServer } from "node:http";
import next from "next";
import { clientAddress, trustedHopsFrom } from "./client-address.mjs";

const port = Number.parseInt(process.env.PORT ?? "3000", 10);
const hostname = process.env.HOSTNAME ?? "0.0.0.0";
const trustedHops = trustedHopsFrom(process.env.TRUSTED_PROXY_HOPS);

const app = next({ dev: false, hostname, port });
const handle = app.getRequestHandler();

await app.prepare();
createServer((req, res) => {
  req.headers["x-forwarded-for"] = clientAddress(req.headers["x-forwarded-for"], req.socket.remoteAddress, trustedHops);
  handle(req, res);
}).listen(port, hostname, () => {
  console.log(`web listening on ${hostname}:${port} (trusting ${trustedHops} proxy hop(s) for client addresses)`);
});

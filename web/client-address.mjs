// Works out the address a request really came from, so the API's per-client
// limits cannot be dodged by sending a made-up X-Forwarded-For header.
//
// trustedHops is how many proxies we run in front of this server. With none,
// only the socket's own address is believed. With n, each of our proxies has
// appended the address it saw, so the client is the n-th entry from the right;
// anything further left was written by the visitor.
export function clientAddress(forwardedFor, socketAddress, trustedHops) {
  const socket = normalize(socketAddress);
  if (!(trustedHops > 0)) return socket;
  const chain = [forwardedFor ?? ""]
    .flat()
    .join(",")
    .split(",")
    .map((part) => normalize(part))
    .filter(Boolean);
  return chain.at(-trustedHops) ?? socket;
}

export function trustedHopsFrom(value) {
  const n = Number.parseInt(value ?? "0", 10);
  return Number.isInteger(n) && n > 0 && n <= 10 ? n : 0;
}

function normalize(address) {
  return String(address ?? "")
    .trim()
    .replace(/^::ffff:/i, "");
}

import { createServer as createHttp } from 'node:http';
import { createServer as createTcp } from 'node:net';
import { ircControlPort, ircPort } from './ports.mjs';
import { body, send } from './http.mjs';

/**
 * Starts a fake IRC network (plain TCP, no real server is ever reached) and a small control server beside it.
 * The IRC side welcomes a client after CAP, NICK and USER, echoes JOIN, answers PING and QUIT, and refuses channels
 * listed as locked. The control side: POST /announce {channel, nick, text} says a channel line to every client,
 * POST /lock {channel, reason} makes JOIN fail, POST /reset forgets locks and received lines, POST /drop closes
 * every connection, GET /state reads back what clients sent.
 */
export function startIrcFake() {
	/** @type {Set<import('node:net').Socket>} */
	const clients = new Set();
	/** @type {string[]} */
	let seen = [];
	let connections = 0;
	/** @type {Map<string, string>} */
	let locked = new Map();

	const irc = createTcp((sock) => {
		clients.add(sock);
		connections++;
		let nick = '*';
		let buf = '';
		const say = (/** @type {string} */ line) => sock.write(line + '\r\n');
		sock.setEncoding('utf8');
		sock.on('data', (chunk) => {
			buf += chunk;
			let at;
			while ((at = buf.indexOf('\n')) >= 0) {
				const line = buf.slice(0, at).replace(/\r$/, '');
				buf = buf.slice(at + 1);
				seen.push(line);
				const [cmd, ...rest] = line.split(' ');
				switch (cmd.toUpperCase()) {
					case 'CAP':
						if (rest[0]?.toUpperCase() === 'LS') say(':srv CAP * LS :multi-prefix');
						break;
					case 'NICK':
						nick = rest[0] ?? nick;
						break;
					case 'USER':
						say(`:srv 001 ${nick} :Welcome`);
						say(`:srv 005 ${nick} CASEMAPPING=rfc1459 :are supported by this server`);
						break;
					case 'JOIN':
						for (const ch of (rest[0] ?? '').split(',')) {
							const why = locked.get(ch.toLowerCase());
							if (why) say(`:srv ${why} ${nick} ${ch} :${why === '473' ? 'Cannot join channel (+i)' : 'Cannot join channel'}`);
							else say(`:${nick}!u@h JOIN ${ch}`);
						}
						break;
					case 'PING':
						say(`:srv PONG srv :${(rest.join(' ')).replace(/^:/, '')}`);
						break;
					case 'QUIT':
						sock.end();
						break;
				}
			}
		});
		sock.on('error', () => {});
		sock.on('close', () => clients.delete(sock));
	}).listen(ircPort, '127.0.0.1');

	const control = createHttp(async (req, res) => {
		const path = (req.url ?? '').split('?')[0];
		if (req.method === 'GET' && path === '/state') return send(res, 200, { connected: clients.size, connections, seen });
		if (req.method === 'POST' && path === '/announce') {
			const a = JSON.parse((await body(req)) || '{}');
			for (const c of clients) c.write(`:${a.nick}!bot@tracker PRIVMSG ${a.channel} :${a.text}\r\n`);
			return send(res, 200, { sent: clients.size });
		}
		if (req.method === 'POST' && path === '/lock') {
			const a = JSON.parse((await body(req)) || '{}');
			locked.set(String(a.channel).toLowerCase(), String(a.reason ?? '473'));
			return send(res, 200, {});
		}
		if (req.method === 'POST' && path === '/drop') {
			for (const c of clients) c.destroy();
			return send(res, 200, {});
		}
		if (req.method === 'POST' && path === '/reset') {
			locked = new Map();
			seen = [];
			return send(res, 200, {});
		}
		send(res, 404, { error: 'not found' });
	}).listen(ircControlPort, '127.0.0.1');

	return {
		close() {
			for (const c of clients) c.destroy();
			irc.close();
			control.close();
		}
	};
}

// The RoGrind Discord bot. It runs as a Supabase edge function: Discord sends each command here as a
// signed request, and a timer wakes it every 5 minutes. No secrets live in this file.

export const RAW = 'https://raw.githubusercontent.com/RoGrind/RoGrind/main/data/';
const SITE = 'https://github.com/RoGrind/RoGrind/releases/latest';
const GET = SITE + '/download/RoGrind-Setup.exe';
const MINT = 0x5fe08a, RED = 0xff5d6c, BLUE = 0x63b3ff, GOLD = 0xffd35a;

class Oops extends Error {}
const sleep = ms => new Promise(r => setTimeout(r, ms));
const bit = n => 1n << BigInt(n);
const P = { KICK: bit(1), BAN: bit(2), CHANNELS: bit(4), GUILD: bit(5), VIEW: bit(10), SEND: bit(11), MESSAGES: bit(13), EMBED: bit(14), FILES: bit(15), HISTORY: bit(16), CONNECT: bit(20), SPEAK: bit(21), NICKS: bit(27), COMMANDS: bit(31), THREADS: bit(34), THREADSEND: bit(38), MODERATE: bit(40) };
// what the bot asks for when it's invited (not Administrator)
export const INVITE_PERMS = [0, 1, 2, 4, 5, 6, 10, 11, 13, 14, 15, 16, 18, 20, 21, 27, 28, 30, 31, 34, 35, 38, 40, 43, 49].map(bit).reduce((a, b) => a | b).toString();

const esc = s => String(s ?? '').replace(/[\\`*_~|>#\[\]()<@]/g, '\\$&');
const cut = (s, n) => [...String(s ?? '')].slice(0, n).join('');
const num = n => Number(n || 0).toLocaleString('en');
const hm = m => m >= 60 ? `${Math.floor(m / 60)}h ${m % 60}m` : `${m}m`;
const bar = (a, b) => { const n = Math.max(0, Math.min(10, Math.round(a / b * 10))); return '▰'.repeat(n) + '▱'.repeat(10 - n); };

// ---- roles, channels and looks ----

export const LEVELS = [[1, '🌱 Starter', 0x7bd88f, 'lvl1'], [5, '⛏️ Grinder', 0x63b3ff, 'lvl2'], [15, '🔥 Tryhard', 0xff8a3c, 'lvl3'], [30, '💎 Elite', 0xb496ff, 'lvl4'], [50, '🏆 Legend', 0xffd35a, 'lvl5']];
const MODPERMS = P.KICK | P.BAN | P.MODERATE | P.MESSAGES | P.CHANNELS | P.NICKS | P.THREADS;
export const ROLES = [
  ['owner', '👑 Owner', GOLD, true, MODPERMS], ['mod', '🛡️ Mod', BLUE, true, MODPERMS],
  ...[...LEVELS].reverse().map(([, n, c, k]) => [k, n, c, true, 0n]),
  ['maker', '⚡ Macro Maker', 0x3be0d0, false, 0n], ['streak', '📆 Streaker', 0xff6f8f, false, 0n], ['linked', '✅ Linked', MINT, false, 0n],
  ['member', '👤 Member', 0, false, 0n], ['p_up', '📢 Updates', 0, false, 0n], ['p_gw', '🎁 Giveaways', 0, false, 0n], ['p_mac', '🆕 New macros', 0, false, 0n]];
// who: all = everyone, in = members, staff. ro = read only
export const LAYOUT = [
  ['c_start', '📌 START HERE', 'all', [['welcome', '👋・welcome', 1], ['rules', '📜・rules', 1], ['safe', '🔒・is-it-safe', 1], ['updates', '📢・updates', 1], ['link', '🔗・link-account', 1], ['gw', '🎁・giveaways', 1], ['polls', '📊・polls', 1]]],
  ['c_chat', '💬 HANG OUT', 'in', [['general', '💬・general'], ['show', '📸・showcase'], ['off', '🎲・off-topic'], ['bot', '🤖・bot-commands']]],
  ['c_mac', '⚡ MACROS', 'in', [['newmac', '🆕・new-macros', 1], ['machelp', '🧠・macro-help'], ['board', '🏆・leaderboard', 1]]],
  ['c_help', '🛠️ HELP', 'in', [['support', '🎫・support', 1], ['bugs', '🐛・bugs', 1], ['ideas', '💡・ideas', 1]]],
  ['c_voice', '🔊 VOICE', 'in', [['v1', '🎧・Hangout', 0, 2], ['v2', '🎮・Grinding 1', 0, 2], ['v3', '🎮・Grinding 2', 0, 2], ['afk', '😴・AFK', 0, 2]]],
  ['c_staff', '🔒 STAFF', 'staff', [['modchat', '🛡️・mod-chat'], ['modlog', '📋・mod-log'], ['reports', '🚨・reports']]],
  ['c_tick', '🎫 TICKETS', 'staff', []]];
export const EMOJI = { rogrind: '🔼', rcoin: '🪙', rup: '⬆️', rdown: '⬇️', rstreak: '🔥', rlevel: '⭐', rmacro: '⚡', rcheck: '✅', rquest: '📋', rtrophy: '🏆', rgift: '🎁', rclock: '⏰' };

// ---- commands ----

const STR = 3, INT = 4, USER = 6, CHAN = 7;
const opt = (name, description, type = STR, x = {}) => ({ name, description, type, required: true, ...x });
const may = { required: false };
const pick = (...l) => ({ choices: l.map(([value, name]) => ({ name, value })) });
const who = opt('member', 'Who', USER), why = opt('reason', 'Why', STR, { ...may, max_length: 300 });
const BOARDS = { week: 'Playtime this week', level: 'Level', streak: 'Streak', maker: 'Macro upvotes', coins: 'Coins' };

// each: [group, description, options, run, {priv, perm}]. perm 'owner' is only for the RoGrind owner.
export const CMD = {
  help: ['you', 'See what the bot can do', [], cHelp, { priv: 1 }],
  link: ['you', 'Connect your RoGrind account', [opt('code', 'The code from RoGrind, in Settings', STR, { min_length: 6, max_length: 6 })], c => doLink(c, c.o.code), { priv: 1 }],
  unlink: ['you', 'Disconnect your RoGrind account', [], cUnlink, { priv: 1 }],
  profile: ['you', "See a RoGrind profile", [opt('member', 'Someone in this server', USER, may), opt('username', 'Or a RoGrind username', STR, { ...may, max_length: 20 })], cProfile],
  coins: ['you', 'See your coins', [], cCoins, { priv: 1 }],
  daily: ['you', 'Get 25 free coins every day', [], cDaily],
  quests: ['you', "See today's quests", [], cQuests, { priv: 1 }],
  leaderboard: ['you', 'See the top players', [opt('type', 'Which one', STR, { ...may, ...pick(...Object.entries(BOARDS)) })], cBoard],
  macros: ['rogrind', 'Find macros people posted', [opt('search', 'A game, macro or player', STR, { ...may, max_length: 40 })], cMacros],
  codes: ['rogrind', 'Get codes for a game', [opt('game', 'Which game', STR, { autocomplete: true })], cCodes],
  game: ['rogrind', 'See how a game is doing right now', [opt('game', 'Which game', STR, { autocomplete: true })], cGame],
  safe: ['rogrind', 'See why RoGrind is safe, with proof', [], c => safeCard(c)],
  download: ['rogrind', 'Get RoGrind', [], cDownload],
  suggest: ['rogrind', 'Send an idea for RoGrind', [opt('idea', 'Your idea', STR, { min_length: 8, max_length: 800 })], c => cIdea(c, 'ideas', c.o.idea), { priv: 1 }],
  bug: ['rogrind', 'Report something broken', [opt('what', 'What went wrong', STR, { min_length: 8, max_length: 800 })], c => cIdea(c, 'bugs', c.o.what), { priv: 1 }],
  invite: ['rogrind', 'Get a link to invite friends here', [], cInvite, { priv: 1 }],
  server: ['rogrind', 'See how big we are', [], cServer],

  warn: ['mod', 'Warn someone', [who, opt('reason', 'Why', STR, { max_length: 300 })], cWarn, { priv: 1, perm: P.MODERATE }],
  warnings: ['mod', "See someone's warnings", [who], cWarnings, { priv: 1, perm: P.MODERATE }],
  clearwarnings: ['mod', "Clear someone's warnings", [who], cClearWarns, { priv: 1, perm: P.MODERATE }],
  timeout: ['mod', 'Stop someone from talking for a while', [who, opt('minutes', 'How many minutes', INT, { min_value: 1, max_value: 40320 }), why], cTimeout, { priv: 1, perm: P.MODERATE }],
  untimeout: ['mod', 'Let someone talk again', [who], cUntimeout, { priv: 1, perm: P.MODERATE }],
  kick: ['mod', 'Kick someone', [who, why], cKick, { priv: 1, perm: P.KICK }],
  ban: ['mod', 'Ban someone', [who, why, opt('delete_days', 'Delete their messages from the last few days', INT, { ...may, min_value: 0, max_value: 7 })], cBan, { priv: 1, perm: P.BAN }],
  unban: ['mod', 'Let a banned person back in', [opt('user_id', 'Their Discord ID', STR, { min_length: 15, max_length: 22 })], cUnban, { priv: 1, perm: P.BAN }],
  purge: ['mod', 'Delete recent messages here', [opt('count', 'How many', INT, { min_value: 2, max_value: 100 }), opt('member', 'Only from this person', USER, may)], cPurge, { priv: 1, perm: P.MESSAGES }],
  slowmode: ['mod', 'Slow down this channel', [opt('seconds', '0 turns it off', INT, { min_value: 0, max_value: 21600 })], cSlow, { priv: 1, perm: P.CHANNELS }],
  lock: ['mod', 'Stop everyone from talking here', [], c => cLock(c, true), { perm: P.CHANNELS }],
  unlock: ['mod', 'Let everyone talk here again', [], c => cLock(c, false), { perm: P.CHANNELS }],
  nick: ['mod', "Change someone's nickname", [who, opt('name', 'Leave empty to reset it', STR, { ...may, max_length: 32 })], cNick, { priv: 1, perm: P.NICKS }],
  userinfo: ['mod', 'Look someone up', [who], cInfo, { priv: 1, perm: P.MODERATE }],
  poll: ['mod', 'Start a poll', [opt('question', 'The question', STR, { max_length: 300 }), opt('answers', 'Split them with commas', STR, { max_length: 500 }), opt('hours', 'How long (normally 24)', INT, { ...may, min_value: 1, max_value: 168 })], cPoll, { priv: 1, perm: P.MESSAGES }],

  setup: ['owner', 'Build or fix the whole server', [], cSetup, { priv: 1, perm: 'owner' }],
  announce: ['owner', 'Post a big announcement', [opt('ping', 'Ping the people who want updates?', STR, { ...may, ...pick(['no', 'No'], ['yes', 'Yes']) })], null, { perm: 'owner' }],
  say: ['owner', 'Talk as the bot', [opt('text', 'What to say', STR, { max_length: 1800 }), opt('channel', 'Where', CHAN, { ...may, channel_types: [0, 5] })], cSay, { priv: 1, perm: 'owner' }],
  giveaway: ['owner', 'Start a giveaway', [opt('prize', 'What they win', STR, { max_length: 100 }), opt('minutes', 'How long', INT, { min_value: 5, max_value: 43200 }), opt('winners', 'How many winners', INT, { ...may, min_value: 1, max_value: 20 }), opt('coins', 'RoGrind coins each winner gets', INT, { ...may, min_value: 0, max_value: 100000 })], cGive, { priv: 1, perm: 'owner' }],
  endgiveaway: ['owner', 'End the newest giveaway now', [], cEndGive, { priv: 1, perm: 'owner' }],
  givecoins: ['owner', 'Give RoGrind coins to a player', [opt('username', 'Their RoGrind username', STR, { max_length: 20 }), opt('coins', 'How many', INT, { min_value: 1, max_value: 100000 })], c => cGiveCoins(c, 1), { priv: 1, perm: 'owner' }],
  takecoins: ['owner', 'Take RoGrind coins from a player', [opt('username', 'Their RoGrind username', STR, { max_length: 20 }), opt('coins', 'How many', INT, { min_value: 1, max_value: 100000 })], c => cGiveCoins(c, -1), { priv: 1, perm: 'owner' }],
  suspend: ['owner', 'Suspend a RoGrind account', [opt('username', 'Their RoGrind username', STR, { max_length: 20 }), opt('time', 'How long', STR, pick(['day', '1 day'], ['week', '1 week'], ['ban', 'Forever']))], cSuspend, { priv: 1, perm: 'owner' }],
  unsuspend: ['owner', 'Let a RoGrind account back in', [opt('username', 'Their RoGrind username', STR, { max_length: 20 })], cUnsuspend, { priv: 1, perm: 'owner' }],
  deletemacro: ['owner', 'Delete a posted macro', [opt('number', 'The macro number', INT, { min_value: 1 })], cDelMacro, { priv: 1, perm: 'owner' }],
  addmod: ['owner', 'Make someone a mod', [who], c => cMod(c, true), { priv: 1, perm: 'owner' }],
  removemod: ['owner', "Take away someone's mod", [who], c => cMod(c, false), { priv: 1, perm: 'owner' }],
  lockdown: ['owner', 'Close or open the whole server', [opt('mode', 'Which', STR, pick(['on', 'Close it'], ['off', 'Open it']))], cLockdown, { priv: 1, perm: 'owner' }],
  sync: ['owner', "Update everyone's roles now", [], cSync, { priv: 1, perm: 'owner' }],
  stats: ['owner', 'See how RoGrind is doing', [], cStats, { priv: 1, perm: 'owner' }],
};

export const commandList = () => Object.entries(CMD).map(([name, [, description, options, , x = {}]]) => ({
  name, description, options: options.length ? [...options].sort((a, b) => b.required - a.required) : undefined, contexts: [0], integration_types: [0],
  ...(x.perm ? { default_member_permissions: x.perm === 'owner' ? '0' : x.perm.toString() } : {}),
}));

// ---- plumbing ----

export function makeBot(env) {
  const f = env.fetch || fetch;
  async function api(method, path, body, reason) {
    for (let n = 0; ; n++) {
      const r = await f('https://discord.com/api/v10' + path, { method, headers: { authorization: 'Bot ' + env.token, 'content-type': 'application/json', 'user-agent': 'DiscordBot (https://github.com/RoGrind/RoGrind, 1)', ...(reason ? { 'x-audit-log-reason': encodeURIComponent(cut(reason, 300)) } : {}) }, body: body === undefined ? undefined : JSON.stringify(body) });
      const j = r.status === 204 ? null : await r.json().catch(() => null);
      if (r.status === 429 && n < 6 && (j?.retry_after ?? 1) < 30) { await sleep((j?.retry_after ?? 1) * 1000 + 100); continue; }
      if (!r.ok) { const e = new Error(`${method} ${path.replace(/\/webhooks\/.*/, '/webhooks')}: ${r.status} ${j?.message || ''} ${JSON.stringify(j?.errors || '').slice(0, 200)}`); e.status = r.status; e.code = j?.code; throw e; }
      return j;
    }
  }
  async function rest(method, path, body, prefer) {
    const r = await f(env.url + '/rest/v1/' + path, { method, headers: { apikey: env.key, authorization: 'Bearer ' + env.key, 'content-type': 'application/json', ...(prefer ? { prefer } : {}) }, body: body === undefined ? undefined : JSON.stringify(body) });
    const t = await r.text(); const j = t ? JSON.parse(t) : null;
    if (!r.ok) throw j?.code === 'P0001' ? new Oops(j.message) : new Error('db ' + path.split('?')[0] + ': ' + (j?.message || r.status));
    return j;
  }
  const rpc = (name, body = {}) => rest('POST', 'rpc/' + name, body);
  const get = async k => (await rest('GET', 'bot_kv?select=v&k=eq.' + k))[0]?.v;
  const set = (k, v) => rest('POST', 'bot_kv', { k, v }, 'resolution=merge-duplicates');
  const site = async u => { try { const r = await f(u, { headers: { 'user-agent': 'RoGrind' }, signal: AbortSignal.timeout(4000) }); return r.ok ? await r.json() : null; } catch { return null; } };
  return { env, f, api, rest, rpc, get, set, site };
}

const hex = s => new Uint8Array((s.match(/../g) || []).map(x => parseInt(x, 16)));
export async function verify(key, sig, time, body) {
  try {
    if (!/^[0-9a-f]{128}$/i.test(sig) || Math.abs(Date.now() / 1000 - Number(time)) > 300) return false;
    const k = await crypto.subtle.importKey('raw', hex(key), { name: 'Ed25519' }, false, ['verify']);
    return await crypto.subtle.verify({ name: 'Ed25519' }, k, hex(sig), new TextEncoder().encode(time + body));
  } catch { return false; }
}

const json = (o, s = 200) => new Response(JSON.stringify(o), { status: s, headers: { 'content-type': 'application/json' } });
const quiet = { allowed_mentions: { parse: [] } };

// a nice looking message
function card(title, text, x = {}) {
  const { color = MINT, rows, thumb, image, fields, foot, content, mentions, author } = x;
  return { content, embeds: [{ title: title && cut(title, 250), description: text && cut(text, 4000), color, thumbnail: thumb ? { url: thumb } : undefined, image: image ? { url: image } : undefined, fields, footer: { text: foot || 'RoGrind', icon_url: RAW + 'logo.png' }, author }], components: rows, allowed_mentions: mentions || quiet.allowed_mentions };
}
const row = (...b) => ({ type: 1, components: b });
const btn = (label, custom_id, style = 2, emoji) => ({ type: 2, style, label, custom_id, emoji: emoji ? { name: emoji } : undefined });
const url = (label, u, emoji) => ({ type: 2, style: 5, label, url: u, emoji: emoji ? { name: emoji } : undefined });

export async function handle(req, env) {
  if (req.method !== 'POST') return new Response('RoGrind bot', { status: 200 });
  const body = await req.text(), bot = makeBot(env);
  const tickKey = req.headers.get('x-rogrind-tick');
  if (tickKey) {
    const want = await bot.get('key');
    if (!want || tickKey.length !== want.length || tickKey !== want) return json({ error: 'no' }, 401);
    if (!env.token) return json({ error: 'no token yet' });
    env.wait(tick(bot).catch(e => bot.set('error', { at: new Date().toISOString(), e: String(e.message).slice(0, 500) })));
    return json({ ok: true });
  }
  if (!await verify(env.publicKey, req.headers.get('x-signature-ed25519') || '', req.headers.get('x-signature-timestamp') || '', body)) return new Response('bad signature', { status: 401 });
  const i = JSON.parse(body);
  if (i.type === 1) return json({ type: 1 });
  return json(await interaction(bot, i));
}

const isOwner = async c => { const id = await c.get('app_owner'); return !!id && id === c.user.id; };
const canPerm = (c, p) => (BigInt(c.i.member?.permissions || 0) & (p | bit(3))) !== 0n;

export async function interaction(bot, i) {
  const c = { ...bot, i, user: i.member?.user || i.user, o: Object.fromEntries((i.data?.options || []).map(x => [x.name, x.value])) };
  c.name = c.user?.global_name || c.user?.username;
  const reply = m => ({ type: 4, data: { ...m, flags: 64 } });
  const later = (type, flags, fn) => {
    bot.env.wait((async () => {
      const done = m => bot.api('PATCH', `/webhooks/${bot.env.app}/${i.token}/messages/@original`, m);
      c.edit = done;
      try { const m = await fn(); if (m) await done(m); } catch (e) {
        if (!(e instanceof Oops)) await bot.set('error', { at: new Date().toISOString(), e: String(e.message).slice(0, 500), cmd: i.data?.name || i.data?.custom_id }).catch(() => 0);
        const t = e instanceof Oops ? e.message : e.code === 50013 ? "I'm not allowed to do that. Move my RoGrind role to the top in Server Settings, then Roles." : 'Something went wrong. Try again in a minute.';
        const m = card(null, '❌ ' + t, { color: RED });
        if (type === 6) await bot.api('POST', `/webhooks/${bot.env.app}/${i.token}`, { ...m, flags: 64 }).catch(() => 0); else await done(m).catch(() => 0);
      }
    })());
    return { type, data: flags ? { flags } : undefined };
  };
  if (!i.guild_id) return reply(card(null, 'Use me in the RoGrind server.'));
  const name = i.data?.name, id = i.data?.custom_id || '';

  if (i.type === 4) { // suggestions while typing
    const l = await games(c), q = String(i.data.options.find(x => x.focused)?.value || '').toLowerCase();
    return { type: 8, data: { choices: l.filter(g => g.name.toLowerCase().includes(q)).slice(0, 25).map(g => ({ name: cut(g.name, 100), value: String(g.place) })) } };
  }
  // the bot only works in one server, the one the owner set up
  c.g = await bot.get('guild');
  if (name !== 'setup' && c.g?.id !== i.guild_id) return reply(card(null, c.g ? 'I only work in the RoGrind server.' : 'The owner needs to type `/setup` first.'));

  if (i.type === 2) {
    const d = CMD[name]; if (!d) return reply(card(null, "I don't know that one."));
    const x = d[4] || {};
    if (x.perm === 'owner' ? !await isOwner(c) : x.perm && !canPerm(c, x.perm)) return reply(card(null, "❌ You can't use that one.", { color: RED }));
    if (name === 'announce') return { type: 9, data: { custom_id: 'announce:' + (c.o.ping || 'no'), title: 'New announcement', components: [row({ type: 4, custom_id: 'title', label: 'Title', style: 1, max_length: 200 }), row({ type: 4, custom_id: 'text', label: 'What do you want to say?', style: 2, max_length: 3500 })] } };
    return later(5, x.priv ? 64 : 0, () => d[3](c));
  }
  if (i.type === 5) {
    c.v = Object.fromEntries(i.data.components.flatMap(r => r.components || [r.component]).map(x => [x.custom_id, x.value]));
    if (id === 'link') return later(5, 64, () => doLink(c, c.v.code));
    if (id === 'ticket') return later(5, 64, () => openTicket(c, c.v.what));
    if (id.startsWith('announce:')) return await isOwner(c) ? later(5, 64, () => doAnnounce(c, id.endsWith('yes'))) : reply(card(null, 'No.'));
  }
  if (i.type === 3) {
    if (id === 'link') return { type: 9, data: { custom_id: 'link', title: 'Connect RoGrind', components: [row({ type: 4, custom_id: 'code', label: 'Code from RoGrind (Settings, Account)', style: 1, min_length: 6, max_length: 6, placeholder: 'ABC234' })] } };
    if (id === 'ticket') return { type: 9, data: { custom_id: 'ticket', title: 'Get help', components: [row({ type: 4, custom_id: 'what', label: 'What do you need help with?', style: 2, min_length: 5, max_length: 900 })] } };
    if (id === 'agree') return later(5, 64, () => agree(c));
    if (id.startsWith('role:')) return later(5, 64, () => toggleRole(c, id.slice(5)));
    if (id.startsWith('gw:')) return later(5, 64, () => enter(c, id.slice(3)));
    if (id.startsWith('tk:')) return later(5, 64, () => ticketBtn(c, id.slice(3)));
    if (id.startsWith('idea:')) return canPerm(c, P.MODERATE) ? later(6, 0, () => ideaBtn(c, id.slice(5))) : reply(card(null, 'Only staff can do that.'));
    if (id.startsWith('mac:')) return await isOwner(c) ? later(6, 0, () => macroBtn(c, id.slice(4))) : reply(card(null, 'Only the owner can do that.'));
    if (id === 'unlinkme') return later(5, 64, () => cUnlink(c));
  }
  return reply(card(null, "I don't know that one."));
}

// ---- helpers ----

const E = (c, n) => c.g?.emoji?.[n] ? `<:${n}:${c.g.emoji[n]}>` : EMOJI[n];
const ch = (c, k) => c.g?.ids?.[k];
const inCh = (c, k) => ch(c, k) ? `<#${ch(c, k)}>` : '#' + k;
let gameCache, gameAt = 0;
async function games(c) {
  if (!gameCache || Date.now() - gameAt > 600000) { const j = await c.site(RAW + 'games.json'); if (j) { gameCache = j.games; gameAt = Date.now(); } }
  return gameCache || [];
}
async function findGame(c) {
  const l = await games(c), q = String(c.o.game).toLowerCase(), g = l.find(x => String(x.place) === q) || l.find(x => x.name.toLowerCase() === q) || l.find(x => x.name.toLowerCase().includes(q));
  if (!g) throw new Oops("I don't have that game. Pick one from the list.");
  return g;
}
const gameIcon = async (c, p) => { const j = await c.site(`https://thumbnails.roblox.com/v1/places/gameicons?placeIds=${p}&size=256x256&format=Png&isCircular=false`); const u = j?.data?.[0]?.imageUrl; return /^https:\/\/[\w.-]+\.rbxcdn\.com\//.test(u || '') ? u : undefined; };
async function face(c, u) {
  if (/^[0-9a-f-]{36}\/[0-9a-f-]{36}\.jpg$/.test(u.pic || '')) return c.env.url + '/storage/v1/object/public/avatars/' + u.pic;
  if (!u.roblox_id) return RAW + 'logo.png';
  const j = await c.site(`https://thumbnails.roblox.com/v1/users/avatar-headshot?userIds=${u.roblox_id}&size=150x150&format=Png`); const x = j?.data?.[0]?.imageUrl;
  return /^https:\/\/[\w.-]+\.rbxcdn\.com\//.test(x || '') ? x : RAW + 'logo.png';
}
const rankOf = l => [...LEVELS].reverse().find(x => l >= x[0]) || LEVELS[0];
const needLink = c => new Oops(`Connect your RoGrind account first. Go to ${inCh(c, 'link')}.`);
async function log(c, text, color = BLUE) { if (ch(c, 'modlog')) await c.api('POST', `/channels/${ch(c, 'modlog')}/messages`, card(null, text, { color })).catch(() => 0); }
const limit = async (c, k, n) => { if (await c.rpc('hit_limit', { k: `bot:${k}:${c.user.id}`, most: n })) throw new Oops("You're doing that too much. Try again later."); };
const clean = async (c, t) => { if (await c.rpc('bad_text', { t })) throw new Oops('Keep it clean, with no links or contact info.'); };

// puts the right roles and nickname on someone
export async function syncMember(c, did, u) {
  let m; try { m = await c.api('GET', `/guilds/${c.g.id}/members/${did}`); } catch (e) { if (e.status === 404) return false; throw e; }
  const R = c.g.ids, mine = new Set([...LEVELS.map(x => R[x[3]]), R.maker, R.streak, R.linked]);
  const want = new Set(m.roles.filter(r => !mine.has(r)));
  if (u) { want.add(R.linked).add(R[rankOf(u.level)[3]]); if (u.votes >= 10) want.add(R.maker); if (u.streak >= 7) want.add(R.streak); }
  want.delete(undefined);
  const b = {};
  if (want.size !== m.roles.length || m.roles.some(r => !want.has(r))) b.roles = [...want];
  if (u && m.nick !== u.username && did !== c.g.owner) b.nick = u.username;
  if (Object.keys(b).length) try { await c.api('PATCH', `/guilds/${c.g.id}/members/${did}`, b, 'RoGrind account'); } catch (e) {
    if (e.code !== 50013 || !b.roles) throw e;
    await c.api('PATCH', `/guilds/${c.g.id}/members/${did}`, { roles: b.roles }, 'RoGrind account'); // can't rename people above the bot
  }
  return true;
}

// ---- things everyone can do ----

function cHelp(c) {
  const list = g => Object.entries(CMD).filter(([, d]) => d[0] === g).map(([n, d]) => `**/${n}** ${d[1]}`).join('\n');
  const fields = [{ name: '👤 You', value: list('you') }, { name: `⚡ RoGrind`, value: list('rogrind') }];
  if (canPerm(c, P.MODERATE)) fields.push({ name: '🛡️ Mods', value: list('mod') });
  return (async () => { if (await isOwner(c)) fields.push({ name: '👑 Owner', value: list('owner') }); for (const f of fields) f.value = cut(f.value, 1020); return card('What I can do', null, { fields }); })();
}

async function doLink(c, code) {
  if (!/^[A-Za-z0-9]{6}$/.test(String(code).trim())) throw new Oops('The code is 6 letters and numbers. Get it in RoGrind, in Settings.');
  const u = await c.rpc('bot_link', { c: code, did: c.user.id, dname: c.user.username });
  await syncMember(c, c.user.id, u).catch(() => 0);
  return card(`${E(c, 'rcheck')} You're connected!`, `Your Discord is linked to **${esc(u.username)}**.\n\nYou're **${rankOf(u.level)[1]}** at level ${u.level}. Your roles update by themselves.\n\nTry **/daily** for free coins.`, { thumb: await face(c, u) });
}

async function cUnlink(c) {
  const r = await c.rest('DELETE', 'discord_links?discord_id=eq.' + c.user.id, undefined, 'return=representation');
  if (!r?.length) throw new Oops("You aren't connected.");
  await syncMember(c, c.user.id, null);
  return card(null, 'Disconnected. Your RoGrind account is still there.');
}

async function cProfile(c) {
  const did = c.o.member || (c.o.username ? null : c.user.id), u = await c.rpc('bot_card', { did, uname: c.o.username || null });
  if (!u || did && did !== c.user.id && !u.visible) throw did === c.user.id ? needLink(c) : new Oops("Couldn't find them on RoGrind.");
  const r = rankOf(u.level), nx = LEVELS.find(x => x[0] > u.level);
  return card(`${u.username}${u.owner ? '  👑' : u.verified ? '  ✅' : ''}`, `${u.online ? '🟢 On RoGrind now' : '⚫ Offline'}${u.bio ? `\n\n> ${esc(u.bio).replace(/\n/g, ' ')}` : ''}`, {
    color: r[2], thumb: await face(c, u), fields: [
      { name: `${E(c, 'rlevel')} Level`, value: `**${u.level}** ${r[1]}`, inline: true }, { name: `${E(c, 'rstreak')} Streak`, value: `${u.streak} ${u.streak === 1 ? 'day' : 'days'}`, inline: true }, { name: `${E(c, 'rclock')} Played`, value: `${num(u.hours)} hours`, inline: true },
      ...(did === c.user.id ? [{ name: `${E(c, 'rcoin')} Coins`, value: num(u.coins), inline: true }] : []), { name: '🏅 Badges', value: String(u.badges), inline: true }, { name: '🎒 Items', value: String(u.items), inline: true }, { name: `${E(c, 'rmacro')} Macros`, value: `${u.macros} posted, ${u.votes} upvotes`, inline: true },
      ...(nx ? [{ name: `Next: ${nx[1]}`, value: `${bar(u.level, nx[0])} level ${u.level} of ${nx[0]}` }] : [])],
    rows: u.roblox_id ? [row(url('Roblox profile', `https://www.roblox.com/users/${u.roblox_id}/profile`, '🎮'))] : undefined });
}
async function cCoins(c) { const u = await c.rpc('bot_card', { did: c.user.id, uname: null }); if (!u) throw needLink(c); return card(`${E(c, 'rcoin')} ${num(u.coins)} coins`, 'Earn more by playing, doing quests and using **/daily**. Spend them in the RoGrind market.', { color: GOLD }); }
async function cDaily(c) {
  const got = await c.rpc('bot_daily', { did: c.user.id }), t = Math.ceil((Date.now() + 1) / 864e5) * 86400;
  return got ? card(`${E(c, 'rcoin')} +${got} coins`, `Come back <t:${t}:R> for more.`, { color: GOLD }) : card(null, `You already got today's coins. Come back <t:${t}:R>.`, { color: GOLD });
}
async function cQuests(c) {
  const q = await c.rpc('bot_quests', { did: c.user.id }); if (!q) throw needLink(c);
  return card(`${E(c, 'rquest')} Today's quests`, q.map(x => `${x.claimed ? '✅' : x.now >= x.goal ? '🎁' : '⬜'} **${x.label}**\n${bar(x.now, x.goal)} ${x.now} of ${x.goal}, ${E(c, 'rcoin')} ${x.coins}`).join('\n\n') + '\n\nCollect your coins on the Home page in RoGrind.');
}
const val = (k, v) => ({ week: hm(v), level: 'Level ' + v, streak: v + (v === 1 ? ' day' : ' days'), maker: num(v) + (v === 1 ? ' upvote' : ' upvotes'), coins: num(v) + ' coins' })[k];
async function boardText(c, k, n = 10) { const l = (await c.rpc('bot_board', { kind: k })).slice(0, n); return l.map((x, i) => `${['🥇', '🥈', '🥉'][i] || `**${i + 1}.**`} ${esc(x.username)}, ${val(k, x.val)}`).join('\n') || 'Nobody yet. Be the first!'; }
async function cBoard(c) { const k = BOARDS[c.o.type] ? c.o.type : 'level'; return card(`${E(c, 'rtrophy')} ${BOARDS[k]}`, await boardText(c, k), { color: GOLD }); }

const macLine = (c, m) => `${E(c, 'rmacro')} **${esc(m.name)}** for ${esc(m.game)}\n${m.about ? esc(m.about) + '\n' : ''}${E(c, 'rup')} ${m.score}, ${m.adds} ${m.adds === 1 ? 'download' : 'downloads'}, by ${esc(m.author)} (#${m.id})`;
async function cMacros(c) {
  const l = await c.rpc('bot_macros', { q: c.o.search || '', after: null });
  return card(`${E(c, 'rmacro')} ${c.o.search ? 'Macros for ' + cut(c.o.search, 40) : 'Top macros'}`, l.map(m => macLine(c, m)).join('\n\n') || 'Nobody has posted one yet. Record one in RoGrind and post it!', { foot: 'Get these in RoGrind, under Macros' });
}
async function cCodes(c) {
  const g = await findGame(c), l = g.codes || [];
  return card(`${E(c, 'rgift')} ${g.name} codes`, l.slice(0, 20).map(x => `\`${String(x.code).replace(/`/g, '')}\` ${esc(x.reward)}`).join('\n') || "I don't have codes for this one yet.", { thumb: await gameIcon(c, g.place), rows: [row(url('Play', 'https://www.roblox.com/games/' + g.place, '🎮'))] });
}
async function cGame(c) {
  const g = await findGame(c), j = await c.site(`https://games.roblox.com/v1/games?universeIds=${g.universe}`), x = j?.data?.[0];
  if (!x) throw new Oops("Roblox isn't answering right now. Try again soon.");
  return card(g.name, null, { thumb: await gameIcon(c, g.place), fields: [{ name: '🟢 Playing', value: num(x.playing), inline: true }, { name: '👀 Visits', value: num(x.visits), inline: true }, { name: '⭐ Favorites', value: num(x.favoritedCount), inline: true }, { name: '🛠️ Updated', value: `<t:${Math.floor(Date.parse(x.updated) / 1000)}:R>`, inline: true }], rows: [row(url('Play', 'https://www.roblox.com/games/' + g.place, '🎮'))] });
}
const getRow = () => row(url('Download RoGrind', GET, '📥'), url('See the code', 'https://github.com/RoGrind/RoGrind', '📂'));
function cDownload(c) { return card(`${E(c, 'rogrind')} Get RoGrind`, 'A free Windows app for Roblox players.\n\n⚡ Record macros and share them\n⏰ Timers that alert your phone\n🎁 Codes for your game\n🛍️ Coins, a market and profiles\n👥 Friends and leaderboards', { rows: [getRow()] }); }
async function cIdea(c, where, text) {
  await limit(c, where, 4); await clean(c, text);
  const m = await c.api('POST', `/channels/${ch(c, where)}/messages`, card(where === 'ideas' ? '💡 New idea' : '🐛 Bug report', esc(text), { color: where === 'ideas' ? GOLD : RED, foot: 'From ' + c.name, rows: [row(...(where === 'ideas' ? [btn('Accept', 'idea:yes', 3), btn('No', 'idea:no', 4)] : [btn('Fixed', 'idea:fixed', 3), btn("Can't fix", 'idea:no', 4)]))] }));
  for (const e of ['👍', '👎']) await c.api('PUT', `/channels/${ch(c, where)}/messages/${m.id}/reactions/${encodeURIComponent(e)}/@me`).catch(() => 0);
  return card(null, `Thanks! It's in ${inCh(c, where)}.`);
}
async function ideaBtn(c, a) {
  const e = c.i.message.embeds[0], t = { yes: '✅ Accepted', no: '❌ Not now', fixed: '✅ Fixed' }[a];
  if (!t) return;
  return { embeds: [{ ...e, title: `${e.title.split(' (')[0]} (${t})`, color: a === 'no' ? RED : MINT }], components: [] };
}
function cInvite(c) { return card(null, c.g.invite ? `Invite your friends:\n${c.g.invite}` : 'There isn\'t a link yet.'); }
async function cServer(c) { const g = await c.api('GET', `/guilds/${c.g.id}?with_counts=true`), s = await c.rpc('bot_stats'); return card(g.name, null, { fields: [{ name: '👥 Members', value: num(g.approximate_member_count), inline: true }, { name: '🟢 Here now', value: num(g.approximate_presence_count), inline: true }, { name: '🔗 Linked', value: num(s.links), inline: true }, { name: `${E(c, 'rogrind')} On RoGrind`, value: num(s.online), inline: true }, { name: '🙋 Accounts', value: num(s.accounts), inline: true }, { name: `${E(c, 'rmacro')} Macros`, value: num(s.macros), inline: true }] }); }

async function agree(c) {
  if (c.i.member.roles.includes(ch(c, 'member'))) return card(null, `You're already in! Say hi in ${inCh(c, 'general')}.`);
  await c.api('PUT', `/guilds/${c.g.id}/members/${c.user.id}/roles/${ch(c, 'member')}`);
  const u = await c.rpc('bot_card', { did: c.user.id, uname: null }); if (u) await syncMember(c, c.user.id, u).catch(() => 0);
  await c.api('POST', `/channels/${ch(c, 'general')}/messages`, card(null, `👋 Welcome <@${c.user.id}>! Connect your account in ${inCh(c, 'link')} to get your level role.`)).catch(() => 0);
  return card(`${E(c, 'rcheck')} You're in!`, `Say hi in ${inCh(c, 'general')}, pick your pings in ${inCh(c, 'roles')} and connect RoGrind in ${inCh(c, 'link')}.`);
}
async function toggleRole(c, k) {
  if (!['p_up', 'p_gw', 'p_mac'].includes(k)) throw new Oops("That's not a role.");
  const has = c.i.member.roles.includes(ch(c, k));
  await c.api(has ? 'DELETE' : 'PUT', `/guilds/${c.g.id}/members/${c.user.id}/roles/${ch(c, k)}`);
  return card(null, has ? `Removed <@&${ch(c, k)}>.` : `You have <@&${ch(c, k)}> now.`);
}

// ---- tickets ----

async function openTicket(c, what) {
  await limit(c, 'ticket', 3);
  const all = await c.api('GET', `/guilds/${c.g.id}/channels`), old = all.find(x => x.parent_id === ch(c, 'c_tick') && x.topic === c.user.id);
  if (old) throw new Oops(`You already have one open: <#${old.id}>`);
  if (all.filter(x => x.parent_id === ch(c, 'c_tick')).length >= 45) throw new Oops('Too many people need help right now. Try again later.');
  const see = (P.VIEW | P.SEND | P.HISTORY | P.FILES | P.EMBED).toString();
  const t = await c.api('POST', `/guilds/${c.g.id}/channels`, { name: cut('ticket-' + c.user.username, 60), type: 0, parent_id: ch(c, 'c_tick'), topic: c.user.id, permission_overwrites: [{ id: c.g.id, type: 0, deny: P.VIEW.toString() }, { id: c.user.id, type: 1, allow: see }, { id: ch(c, 'mod'), type: 0, allow: see }, { id: c.env.app, type: 1, allow: see }] });
  await c.api('POST', `/channels/${t.id}/messages`, card('🎫 Support', `<@${c.user.id}> needs help:\n\n> ${esc(what).replace(/\n/g, '\n> ')}\n\nSomeone will be here soon.`, { content: `<@${c.user.id}> <@&${ch(c, 'mod')}>`, mentions: { users: [c.user.id], roles: [ch(c, 'mod')] }, rows: [row(btn('Close', 'tk:close', 4, '🔒'))] }));
  return card(null, `Done! Go to <#${t.id}>.`);
}
async function ticketBtn(c, a) {
  const t = await c.api('GET', '/channels/' + c.i.channel_id), staff = canPerm(c, P.MODERATE);
  if (t.parent_id !== ch(c, 'c_tick') || !staff && t.topic !== c.user.id) throw new Oops("You can't do that.");
  if (a === 'close') {
    await c.api('DELETE', `/channels/${t.id}/permissions/${t.topic}`).catch(() => 0);
    await c.api('PATCH', '/channels/' + t.id, { name: cut('closed-' + t.name.replace(/^ticket-/, ''), 60), topic: 'closed' });
    await c.api('POST', `/channels/${t.id}/messages`, card(null, `🔒 Closed by <@${c.user.id}>. Staff can delete it when they're done.`, { rows: [row(btn('Delete', 'tk:delete', 4, '🗑️'))] }));
    return card(null, 'Closed.');
  }
  if (!staff) throw new Oops('Only staff can do that.');
  await log(c, `🗑️ <@${c.user.id}> deleted **${esc(t.name)}**`);
  await c.api('DELETE', '/channels/' + t.id);
}

// ---- mod commands ----

// the person being punished. Staff and the owner are off limits.
async function target(c) {
  const id = c.o.member, r = c.i.data.resolved, m = r?.members?.[id];
  if (id === c.user.id) throw new Oops("You can't do that to yourself.");
  if (id === c.env.app || id === c.g.owner || m && (m.roles.includes(ch(c, 'mod')) || m.roles.includes(ch(c, 'owner')) || (BigInt(m.permissions || 0) & (bit(3) | P.MODERATE | P.BAN)) !== 0n)) throw new Oops("You can't do that to staff.");
  return { id, here: !!m, tag: `<@${id}>`, name: r?.users?.[id]?.username || id };
}
async function dm(c, id, text) { try { const d = await c.api('POST', '/users/@me/channels', { recipient_id: id }); await c.api('POST', `/channels/${d.id}/messages`, card('RoGrind server', text, { color: RED })); } catch { } }
const said = c => c.o.reason ? `\nReason: ${esc(c.o.reason)}` : '';
const by = c => `${c.user.username}: ${c.o.reason || 'no reason'}`;

async function cWarn(c) {
  const t = await target(c);
  await c.rest('POST', 'discord_warns', { discord_id: t.id, by_id: c.user.id, reason: c.o.reason });
  const n = (await c.rest('GET', 'discord_warns?select=id&discord_id=eq.' + t.id)).length, mins = n >= 5 ? 1440 : n >= 3 ? 60 : 0;
  if (mins && t.here) await c.api('PATCH', `/guilds/${c.g.id}/members/${t.id}`, { communication_disabled_until: new Date(Date.now() + mins * 6e4).toISOString() }, n + ' warnings');
  await dm(c, t.id, `You got a warning.${said(c)}\n\nYou have ${n}.`);
  await log(c, `⚠️ <@${c.user.id}> warned ${t.tag} (${n} now)${said(c)}${mins ? `\nTimed out for ${hm(mins)}` : ''}`, GOLD);
  return card(null, `⚠️ Warned ${t.tag}. They have ${n}.${mins ? ` They're timed out for ${hm(mins)}.` : ''}`, { color: GOLD });
}
async function cWarnings(c) { const l = await c.rest('GET', `discord_warns?select=*&order=id.desc&limit=15&discord_id=eq.${c.o.member}`); return card('Warnings', l.map(w => `<t:${Math.floor(Date.parse(w.at) / 1000)}:d> ${esc(w.reason)}, by <@${w.by_id}>`).join('\n') || `<@${c.o.member}> has none.`, { color: GOLD }); }
async function cClearWarns(c) { const t = await target(c); await c.rest('DELETE', 'discord_warns?discord_id=eq.' + t.id); await log(c, `🧽 <@${c.user.id}> cleared ${t.tag}'s warnings`); return card(null, `Cleared ${t.tag}'s warnings.`); }
async function cTimeout(c) { const t = await target(c); if (!t.here) throw new Oops("They aren't in the server."); await c.api('PATCH', `/guilds/${c.g.id}/members/${t.id}`, { communication_disabled_until: new Date(Date.now() + Math.min(c.o.minutes, 40319) * 6e4).toISOString() }, by(c)); await dm(c, t.id, `You can't talk for ${hm(c.o.minutes)}.${said(c)}`); await log(c, `🔇 <@${c.user.id}> timed out ${t.tag} for ${hm(c.o.minutes)}${said(c)}`, GOLD); return card(null, `🔇 ${t.tag} can't talk for ${hm(c.o.minutes)}.`); }
async function cUntimeout(c) { const t = await target(c); await c.api('PATCH', `/guilds/${c.g.id}/members/${t.id}`, { communication_disabled_until: null }, by(c)); await log(c, `🔊 <@${c.user.id}> let ${t.tag} talk again`); return card(null, `🔊 ${t.tag} can talk again.`); }
async function cKick(c) { const t = await target(c); if (!t.here) throw new Oops("They aren't in the server."); await dm(c, t.id, `You were kicked.${said(c)}`); await c.api('DELETE', `/guilds/${c.g.id}/members/${t.id}`, undefined, by(c)); await log(c, `👢 <@${c.user.id}> kicked ${t.tag} (${esc(t.name)})${said(c)}`, RED); return card(null, `👢 Kicked ${t.tag}.`); }
async function cBan(c) { const t = await target(c); if (t.here) await dm(c, t.id, `You were banned.${said(c)}`); await c.api('PUT', `/guilds/${c.g.id}/bans/${t.id}`, { delete_message_seconds: (c.o.delete_days || 0) * 86400 }, by(c)); await log(c, `🔨 <@${c.user.id}> banned ${t.tag} (${esc(t.name)}, ID ${t.id})${said(c)}`, RED); return card(null, `🔨 Banned ${t.tag}.`); }
async function cUnban(c) { const id = c.o.user_id; if (!/^\d{15,22}$/.test(id)) throw new Oops("That isn't a Discord ID."); try { await c.api('DELETE', `/guilds/${c.g.id}/bans/${id}`, undefined, by(c)); } catch (e) { if (e.status === 404) throw new Oops("They aren't banned."); throw e; } await log(c, `🕊️ <@${c.user.id}> unbanned <@${id}>`); return card(null, `Unbanned <@${id}>.`); }
async function cPurge(c) {
  let l = await c.api('GET', `/channels/${c.i.channel_id}/messages?limit=${c.o.member ? 100 : Math.min(100, c.o.count)}`);
  l = l.filter(m => Date.now() - Date.parse(m.timestamp) < 13.9 * 864e5 && !m.pinned && (!c.o.member || m.author.id === c.o.member)).slice(0, c.o.count).map(m => m.id);
  if (!l.length) throw new Oops("There's nothing to delete. Messages older than 2 weeks have to be deleted by hand.");
  if (l.length === 1) await c.api('DELETE', `/channels/${c.i.channel_id}/messages/${l[0]}`); else await c.api('POST', `/channels/${c.i.channel_id}/messages/bulk-delete`, { messages: l }, c.user.username);
  await log(c, `🧹 <@${c.user.id}> deleted ${l.length} messages in <#${c.i.channel_id}>`); return card(null, `🧹 Deleted ${l.length}.`);
}
async function cSlow(c) { await c.api('PATCH', '/channels/' + c.i.channel_id, { rate_limit_per_user: c.o.seconds }, c.user.username); await log(c, `🐌 <@${c.user.id}> set slow mode to ${c.o.seconds}s in <#${c.i.channel_id}>`); return card(null, c.o.seconds ? `🐌 One message every ${c.o.seconds} seconds.` : 'Slow mode is off.'); }
async function setLock(c, id, on) {
  const x = await c.api('GET', '/channels/' + id), m = c.g.id, o = x.permission_overwrites.find(p => p.id === m) || { allow: '0', deny: '0' };
  const deny = BigInt(o.deny), allow = BigInt(o.allow) & ~P.SEND;
  await c.api('PUT', `/channels/${id}/permissions/${m}`, { type: 0, allow: allow.toString(), deny: (on ? deny | P.SEND : deny & ~P.SEND).toString() }, c.user.username);
}
const talk = () => LAYOUT.filter(x => x[2] === 'in').flatMap(x => x[3]).filter(x => !x[2] && !x[3]).map(x => x[0]);
async function cLock(c, on) {
  if (!talk().some(k => ch(c, k) === c.i.channel_id)) throw new Oops('You can only lock chat channels.');
  await setLock(c, c.i.channel_id, on); await log(c, `${on ? '🔒' : '🔓'} <@${c.user.id}> ${on ? 'locked' : 'unlocked'} <#${c.i.channel_id}>`);
  return card(null, on ? '🔒 This channel is locked.' : '🔓 This channel is open again.', { color: on ? RED : MINT });
}
async function cNick(c) { const t = await target(c); await c.api('PATCH', `/guilds/${c.g.id}/members/${t.id}`, { nick: c.o.name || null }, c.user.username); await log(c, `✏️ <@${c.user.id}> changed ${t.tag}'s nickname`); return card(null, `Changed ${t.tag}'s nickname.`); }
async function cInfo(c) {
  const id = c.o.member, m = c.i.data.resolved?.members?.[id], w = await c.rest('GET', 'discord_warns?select=id&discord_id=eq.' + id), u = await c.rpc('bot_card', { did: id, uname: null });
  const made = Number((BigInt(id) >> 22n) + 1420070400000n) / 1000 | 0;
  return card('About ' + (c.i.data.resolved?.users?.[id]?.username || id), `<@${id}>`, { color: BLUE, fields: [{ name: 'Discord made', value: `<t:${made}:R>`, inline: true }, { name: 'Joined', value: m ? `<t:${Math.floor(Date.parse(m.joined_at) / 1000)}:R>` : 'Not here', inline: true }, { name: 'Warnings', value: String(w.length), inline: true }, { name: 'RoGrind', value: u ? `${esc(u.username)}, level ${u.level}` : 'Not linked', inline: true }, { name: 'ID', value: id, inline: true }] });
}
async function cPoll(c) {
  const a = c.o.answers.split(',').map(x => x.trim()).filter(Boolean).slice(0, 10);
  if (a.length < 2) throw new Oops('Give at least 2 answers, split by commas.');
  await c.api('POST', `/channels/${ch(c, 'polls')}/messages`, { poll: { question: { text: cut(c.o.question, 300) }, answers: a.map(t => ({ poll_media: { text: cut(t, 55) } })), duration: c.o.hours || 24, allow_multiselect: false }, ...quiet });
  return card(null, `📊 Your poll is in ${inCh(c, 'polls')}.`);
}

// ---- owner commands ----

async function doAnnounce(c, ping) {
  const r = ch(c, 'p_up');
  await c.api('POST', `/channels/${ch(c, 'updates')}/messages`, card('📢 ' + c.v.title, c.v.text, { content: ping ? `<@&${r}>` : undefined, mentions: ping ? { roles: [r] } : undefined, rows: [getRow()] }));
  return card(null, `Posted in ${inCh(c, 'updates')}.`);
}
async function cSay(c) { const id = c.o.channel || c.i.channel_id; await c.api('POST', `/channels/${id}/messages`, { content: cut(c.o.text, 1900), ...quiet }); await log(c, `💬 <@${c.user.id}> talked as the bot in <#${id}>`); return card(null, `Sent in <#${id}>.`); }
async function cGive(c) {
  const ends = new Date(Date.now() + c.o.minutes * 6e4), w = c.o.winners || 1, coins = c.o.coins || 0;
  const [g] = await c.rest('POST', 'giveaways', { channel: ch(c, 'gw'), prize: c.o.prize, coins, winners: w, ends: ends.toISOString() }, 'return=representation');
  const r = ch(c, 'p_gw'), m = await c.api('POST', `/channels/${ch(c, 'gw')}/messages`, card(`${E(c, 'rgift')} Giveaway: ${c.o.prize}`, `${coins ? `${E(c, 'rcoin')} **${num(coins)}** coins for each winner\n` : ''}👑 ${w} ${w === 1 ? 'winner' : 'winners'}\n${E(c, 'rclock')} Ends <t:${Math.floor(ends / 1000)}:R>${coins ? `\n\nYou need a linked account to enter.` : ''}`, { color: GOLD, content: `<@&${r}>`, mentions: { roles: [r] }, rows: [row(btn('Enter', 'gw:' + g.id, 3, '🎉'))] }));
  await c.rest('PATCH', 'giveaways?id=eq.' + g.id, { message: m.id });
  return card(null, `🎁 Your giveaway is in ${inCh(c, 'gw')}.`);
}
async function enter(c, id) {
  if (!/^\d+$/.test(id)) throw new Oops('That giveaway is gone.');
  const [g] = await c.rest('GET', `giveaways?select=*&id=eq.${id}`);
  if (!g || g.done || Date.parse(g.ends) < Date.now()) throw new Oops('That giveaway is over.');
  if (g.coins && !await c.rpc('bot_card', { did: c.user.id, uname: null })) throw needLink(c);
  const r = await c.rest('POST', 'giveaway_entries', { giveaway: g.id, discord_id: c.user.id }, 'resolution=ignore-duplicates,return=representation');
  return card(null, r?.length ? "🎉 You're in. Good luck!" : "You're already in.");
}
async function endGive(c, g) {
  // claim it first, so it can only be drawn once
  const mine = await c.rest('PATCH', `giveaways?id=eq.${g.id}&done=is.false`, { done: true }, 'return=representation');
  if (!mine?.length) return;
  const pool = (await c.rest('GET', `giveaway_entries?select=discord_id&giveaway=eq.${g.id}&limit=10000`)).map(x => x.discord_id), win = [];
  while (pool.length && win.length < g.winners) {
    const a = new Uint32Array(1); crypto.getRandomValues(a); const [id] = pool.splice(a[0] % pool.length, 1);
    try { await c.api('GET', `/guilds/${c.g.id}/members/${id}`); } catch { continue; }
    if (g.coins) { const u = await c.rpc('bot_card', { did: id, uname: null }); if (!u) continue; await c.rpc('bot_coins', { uname: u.username, n: g.coins }); }
    win.push(id);
  }
  const t = win.map(x => `<@${x}>`).join(', ');
  await c.api('POST', `/channels/${g.channel}/messages`, card(`${E(c, 'rgift')} ${g.prize}`, win.length ? `🎉 ${t} won!${g.coins ? ` The coins are in your RoGrind account.` : ''}` : 'Nobody won this time.', { color: GOLD, content: t || undefined, mentions: { users: win } }));
  if (g.message) await c.api('PATCH', `/channels/${g.channel}/messages/${g.message}`, { components: [row({ ...btn('Ended', 'x', 2), disabled: true })] }).catch(() => 0);
}
async function cEndGive(c) { const [g] = await c.rest('GET', 'giveaways?select=*&done=is.false&order=id.desc&limit=1'); if (!g) throw new Oops('There are no giveaways right now.'); await endGive(c, g); return card(null, 'Ended it.'); }
async function cGiveCoins(c, s) { const r = await c.rpc('bot_coins', { uname: c.o.username, n: s * c.o.coins }); await log(c, `🪙 <@${c.user.id}> ${s > 0 ? 'gave' : 'took'} ${num(c.o.coins)} coins ${s > 0 ? 'to' : 'from'} **${esc(r.username)}**`, GOLD); return card(null, `${E(c, 'rcoin')} **${esc(r.username)}** has ${num(r.coins)} coins now.`, { color: GOLD }); }
async function cSuspend(c) { const r = await c.rpc('bot_mod', { uname: c.o.username, act: c.o.time }); await log(c, `⛔ <@${c.user.id}> suspended **${esc(r.username)}** on RoGrind (${c.o.time === 'ban' ? 'forever' : '1 ' + c.o.time})`, RED); return card(null, `⛔ Suspended **${esc(r.username)}**.`); }
async function cUnsuspend(c) { const r = await c.rpc('bot_mod', { uname: c.o.username, act: 'unban' }); await log(c, `🕊️ <@${c.user.id}> let **${esc(r.username)}** back on RoGrind`); return card(null, `**${esc(r.username)}** can use RoGrind again.`); }
async function cDelMacro(c) { await c.rpc('bot_macro', { m: c.o.number, act: 'delete' }); await log(c, `🗑️ <@${c.user.id}> deleted macro #${c.o.number}`, RED); return card(null, `Deleted macro #${c.o.number}.`); }
async function macroBtn(c, a) { const [act, m] = a.split(':'); if (!['keep', 'delete'].includes(act) || !/^\d+$/.test(m)) return; await c.rpc('bot_macro', { m: Number(m), act }); const e = c.i.message.embeds[0]; return { embeds: [{ ...e, title: e.title + (act === 'keep' ? ' (kept)' : ' (deleted)') }], components: [] }; }
async function cMod(c, on) { await c.api(on ? 'PUT' : 'DELETE', `/guilds/${c.g.id}/members/${c.o.member}/roles/${ch(c, 'mod')}`, undefined, c.user.username); await log(c, `🛡️ <@${c.user.id}> ${on ? 'made' : 'removed'} <@${c.o.member}> ${on ? 'a mod' : 'as a mod'}`); return card(null, on ? `🛡️ <@${c.o.member}> is a mod now.` : `<@${c.o.member}> isn't a mod anymore.`); }
async function cLockdown(c) { const on = c.o.mode === 'on'; for (const k of talk()) if (ch(c, k)) await setLock(c, ch(c, k), on); await c.api('POST', `/channels/${ch(c, 'general')}/messages`, card(null, on ? '🔒 The server is closed for a bit.' : '🔓 The server is open again!', { color: on ? RED : MINT })); await log(c, `${on ? '🔒' : '🔓'} <@${c.user.id}> ${on ? 'closed' : 'opened'} the server`, RED); return card(null, on ? 'Closed.' : 'Opened.'); }
async function syncSome(c, n) { const l = await c.rest('GET', `discord_links?select=discord_id&order=synced.asc&limit=${n}`); let k = 0; for (const x of l) { const u = await c.rpc('bot_card', { did: x.discord_id, uname: null }); if (await syncMember(c, x.discord_id, u).catch(() => false)) k++; await c.rest('PATCH', 'discord_links?discord_id=eq.' + x.discord_id, { synced: new Date().toISOString() }); } return k; }
async function cSync(c) { return card(null, `Updated ${await syncSome(c, 60)} people.`); }
async function cStats(c) { const s = await c.rpc('bot_stats'), r = await c.rpc('bot_reports'), e = await c.get('error'); return card('📈 RoGrind', null, { color: BLUE, fields: [['🟢 On now', s.online], ['🙋 Accounts', s.accounts], ['🆕 This week', s.week], ['📅 Active today', s.active], ['⚡ Macros', s.macros], ['🔗 On Discord', s.links], ['🚨 Reports', r.macros.length + r.players.length]].map(([name, v]) => ({ name, value: num(v), inline: true })).concat(e ? [{ name: 'Last bot problem', value: cut(`${e.at.slice(0, 16)} ${e.e}`, 300) }] : []) }); }

// ---- is it safe? everything here is checked against the app's code ----

const REPO = 'https://github.com/RoGrind/RoGrind';
function safeCard(c) {
  return card('🔒 Is RoGrind safe?', `Good question. You should ask that about anything you download. **You don't have to trust us, because you can check.**`, {
    foot: 'Only download RoGrind from github.com/RoGrind/RoGrind', color: BLUE, fields: [
      { name: '❌ What RoGrind never does', value: `• Ask for your **Roblox password** or touch your **cookies**\n• Inject into Roblox or change the game\n• Ask for admin access\n• Read your files, photos or messages\n• Watch your keyboard when you aren't recording` },
      { name: '👀 What it does do', value: `• Reads **Roblox's log files** to see what game you're in\n• **Only while recording**, saves the keys and mouse you use **in Roblox**\n• Plays macros back like a normal keyboard and mouse, only while Roblox is in front\n• Goes online for accounts, game info, phone alerts and updates` },
      { name: '🔎 Proof 1: you can read the code', value: `All of it is [public](${REPO}). It uses **no outside code** that could hide something. Know a programmer? Ask them, or paste it into an AI and ask.` },
      { name: '🏗️ Proof 2: GitHub makes the download', value: `The app isn't built on our PC. [GitHub builds it in public](${REPO}/actions) and [signs a record](${REPO}/attestations) showing which code it came from. To check a file you downloaded:\n\`gh attestation verify RoGrind-Setup.exe --repo RoGrind/RoGrind\`` },
      { name: '🧪 Proof 3: scan it yourself', value: `Drop the file into [VirusTotal](https://www.virustotal.com/gui/home/upload) and about 70 antiviruses check it. A few might flag it, because it's new and macro apps press keys for you. Ask us about anything you see.` },
      { name: '⚠️ Why does Windows warn me?', value: `Apps need a paid certificate to skip the "unknown publisher" box, and RoGrind doesn't have one yet. The warning means Windows **doesn't know it**, not that it found a virus.` },
      { name: '🗑️ Change your mind?', value: `Uninstall it from Windows Settings like any app. You can delete your account in RoGrind, in Settings.` },
      { name: '🎮 Can I get banned?', value: `Some games ban macros, so check the rules first. RoGrind doesn't hide them.` }],
    rows: [row(url('Read the code', REPO, '📂'), url('Watch it get built', REPO + '/actions', '🏗️'), url('Build records', REPO + '/attestations', '📜'), url('Scan it', 'https://www.virustotal.com/gui/home/upload', '🧪'))] });
}

// ---- building the server ----

const RULES = `**1. Be nice.** No bullying, hate or drama.
**2. Keep it clean.** No swearing at people, nothing gross or 18+.
**3. No spam, ads or invite links.**
**4. Stay safe.** Never share passwords, cookies or personal info, like your real name, school or address. Staff will never ask.
**5. No scams or account trading.**
**6. No cheats or exploits.** RoGrind macros only press keys and move the mouse. Check a game's rules before you use one.
**7. Listen to staff.** Need help? Open a ticket.

Follow [Discord's rules](https://discord.com/guidelines) too.`;

function overs(c, kind, ro, staffTalk) {
  const R = c.g.ids, v = P.VIEW | P.HISTORY | P.CONNECT, me = { id: c.env.app, type: 1, allow: (P.VIEW | P.SEND | P.EMBED | P.FILES | P.HISTORY | P.MESSAGES | P.CHANNELS).toString(), deny: '0' };
  const mod = { id: R.mod, type: 0, allow: (v | P.SEND).toString(), deny: '0' };
  if (kind === 'staff') return [{ id: c.g.id, type: 0, allow: '0', deny: P.VIEW.toString() }, mod, me];
  if (kind === 'all') return [{ id: c.g.id, type: 0, allow: (P.VIEW | P.HISTORY).toString(), deny: ro ? P.SEND.toString() : '0' }, me];
  return [{ id: c.g.id, type: 0, allow: v.toString(), deny: ro ? P.SEND.toString() : '0' }, ...(staffTalk ? [mod] : []), me];
}

// the messages that stay in each channel
function posts(c) {
  return {
    welcome: card(`${E(c, 'rogrind')} Welcome to RoGrind!`, `The free Windows app that makes grinding on Roblox easier.\n\n🔗 **Connect your account** in ${inCh(c, 'link')}\n🔒 **Is it safe?** See the proof in ${inCh(c, 'safe')}\n💬 **Say hi** in ${inCh(c, 'general')}\n🎫 **Need help?** Go to ${inCh(c, 'support')}\n🔔 **Change your pings** in <id:customize>`, { thumb: RAW + 'logo.png', rows: [getRow()] }),
    rules: card('📜 Rules', RULES, { rows: [] }),
    safe: safeCard(c),
    link: card('🔗 Connect your RoGrind account', `**1.** Open RoGrind and go to **Settings, Account**\n**2.** Press **Connect Discord** to get a code\n**3.** Press the button below and type it in\n\n**You get:**\n${E(c, 'rlevel')} A role for your level: ${LEVELS.map(x => x[1]).join(', ')}\n${E(c, 'rcoin')} 25 free coins a day with **/daily**\n${E(c, 'rgift')} Into coin giveaways\n\n🔒 We'll never ask for your password.`, { rows: [row(btn('Type my code', 'link', 3, '🔗'), url('Get RoGrind', GET, '📥'))] }),
    support: card('🎫 Need help?', 'Press the button to talk to staff in private. Only you and staff can see it.', { rows: [row(btn('Open a ticket', 'ticket', 1, '🎫'))] }),
    ideas: card('💡 Ideas', 'Type **/suggest** in ' + inCh(c, 'bot') + ' to send an idea. Vote with 👍 and 👎.', { color: GOLD }),
    bugs: card('🐛 Bugs', 'Type **/bug** in ' + inCh(c, 'bot') + ' to tell us what broke.', { color: RED }),
    modchat: card('🛡️ Staff guide', `**Commands:** type **/help** to see them all\n**3 warnings** is an hour timeout, and **5** is a day\n**Everything** gets written in ${inCh(c, 'modlog')}\n**Tickets** show up at the bottom of the list\n**Never** ask anyone for a password or personal info`, { color: BLUE }),
  };
}

// Discord's own welcome steps: questions for new people and a rules screen. Needs Community turned on.
async function onboarding(c) {
  const open = LAYOUT.filter(x => x[2] !== 'staff').flatMap(x => x[3]).filter(x => ch(c, x[0])), id = n => String((BigInt(Date.now() - 1420070400000) << 22n) + BigInt(n));
  const o = (title, description, emoji_name, role_ids, channel_ids) => ({ title, description, emoji_name, role_ids: role_ids.map(k => ch(c, k)), channel_ids: channel_ids.map(k => ch(c, k)) });
  const ask = (n, title, options) => ({ id: id(n), type: 0, title, options, single_select: false, required: false, in_onboarding: true });
  const body = { enabled: true, mode: 0, default_channel_ids: open.filter(x => !x[3]).map(x => ch(c, x[0])), prompts: [
    ask(1, 'What do you want pings for?', [o('Updates', 'When RoGrind gets something new', '📢', ['p_up'], []), o('Giveaways', 'When you can win stuff', '🎁', ['p_gw'], []), o('New macros', 'When someone posts one', '🆕', ['p_mac'], [])]),
    ask(2, 'What are you here for?', [o('Macros', 'Find them, make them, share them', '⚡', [], ['newmac', 'machelp']), o('Competing', 'Climb the leaderboards', '🏆', [], ['board']), o('Hanging out', 'Chat and meet people', '💬', [], ['general', 'off']), o('Getting help', 'Talk to staff', '🎫', [], ['support'])])] };
  await c.api('PUT', `/guilds/${c.g.id}/onboarding`, body);
  await c.api('PATCH', `/guilds/${c.g.id}/member-verification`, { enabled: true, description: 'Welcome to RoGrind!', form_fields: [{ field_type: 'TERMS', label: 'Read and agree to the server rules', required: true, values: RULES.split('\n').filter(x => /^\*\*\d/.test(x)).map(x => x.replace(/\*\*/g, '').replace(/^\d\. /, '')) }] });
}

export async function cSetup(c) {
  const gid = c.i.guild_id, g0 = await c.api('GET', '/guilds/' + gid);
  if (g0.owner_id !== c.user.id) throw new Oops('Only the server owner can do that.');
  const old = await c.get('guild');
  if (old && old.id !== gid) throw new Oops("I'm already set up in another server.");
  const lock = await c.get('setup_lock'); if (lock && Date.now() - lock < 150000) throw new Oops("I'm still building. Give it a minute.");
  await c.set('setup_lock', Date.now());
  c.g = { id: gid, owner: g0.owner_id, ids: old?.ids || {}, emoji: old?.emoji || {}, posts: old?.posts || {}, invite: old?.invite };
  const keep = () => c.set('guild', c.g), step = t => c.edit(card('🔨 Building your server', t)).catch(() => 0), skipped = [];
  const tryIt = async (what, fn) => { try { await fn(); } catch (e) { skipped.push(`${what}: ${cut(e.message.replace(/^.*?: /, ''), 120)}`); } };
  try {
    await step('Making roles…');
    const roles = await c.api('GET', `/guilds/${gid}/roles`);
    for (const [k, name, color, hoist, perms] of ROLES) {
      const r = roles.find(x => x.id === c.g.ids[k]) || roles.find(x => x.name === name && !x.managed);
      if (r) c.g.ids[k] = r.id; else { c.g.ids[k] = (await c.api('POST', `/guilds/${gid}/roles`, { name, color, hoist, permissions: perms.toString(), mentionable: false })).id; await keep(); }
    }
    await tryIt('Role order', async () => { // the first one in the list goes highest
      const now = await c.api('GET', `/guilds/${gid}/roles`), mine = now.find(x => x.tags?.bot_id === c.env.app);
      const top = mine ? mine.position : ROLES.length + 1, list = ROLES.map(x => c.g.ids[x[0]]);
      await c.api('PATCH', `/guilds/${gid}/roles`, list.map((id, n) => ({ id, position: Math.max(1, Math.min(top - 1, list.length) - n) })));
    });
    await tryIt('Owner role', () => c.api('PUT', `/guilds/${gid}/members/${c.user.id}/roles/${c.g.ids.owner}`));
    await c.api('PUT', `/guilds/${gid}/members/${c.user.id}/roles/${c.g.ids.member}`);

    await step('Making channels…');
    const chans = await c.api('GET', `/guilds/${gid}/channels`);
    for (const [k, name, kind, list] of LAYOUT) {
      let cat = chans.find(x => x.id === c.g.ids[k]) || chans.find(x => x.type === 4 && x.name === name);
      if (!cat) cat = await c.api('POST', `/guilds/${gid}/channels`, { name, type: 4, permission_overwrites: overs(c, kind, kind === 'all') });
      c.g.ids[k] = cat.id;
      for (const [ck, cn, ro, type = 0] of list) {
        const x = chans.find(y => y.id === c.g.ids[ck]) || chans.find(y => y.parent_id === cat.id && y.type === type && y.name === cn);
        if (x) { c.g.ids[ck] = x.id; continue; }
        c.g.ids[ck] = (await c.api('POST', `/guilds/${gid}/channels`, { name: cn, type, parent_id: cat.id, permission_overwrites: overs(c, kind, !!ro, kind === 'in' && ro) })).id;
        await keep();
      }
    }
    await keep();

    await step('Adding emojis and the logo…');
    const have = await c.api('GET', `/guilds/${gid}/emojis`);
    for (const n of Object.keys(EMOJI)) await tryIt('Emoji ' + n, async () => { const e = have.find(x => x.name === n) || await c.api('POST', `/guilds/${gid}/emojis`, { name: n, image: await b64(c, RAW + 'emoji/' + n + '.png'), roles: [] }); c.g.emoji[n] = e.id; });
    await keep();
    await tryIt('Server settings', async () => c.api('PATCH', '/guilds/' + gid, { name: 'RoGrind', icon: await b64(c, RAW + 'logo.png'), verification_level: 2, default_message_notifications: 1, explicit_content_filter: 2, afk_channel_id: c.g.ids.afk, afk_timeout: 900, system_channel_id: null }));

    await step('Turning on AutoMod…');
    const auto = await c.api('GET', `/guilds/${gid}/auto-moderation/rules`).catch(() => []), stop = [{ type: 1, metadata: { custom_message: 'That isn\'t allowed here.' } }, { type: 2, metadata: { channel_id: c.g.ids.modlog } }], skip = { exempt_roles: [c.g.ids.owner, c.g.ids.mod] };
    for (const [name, trigger_type, trigger_metadata] of [['RoGrind: bad words', 4, { presets: [2, 3], allow_list: [] }], ['RoGrind: spam', 3, {}], ['RoGrind: mass pings', 5, { mention_total_limit: 6 }], ['RoGrind: invites and scams', 1, { keyword_filter: ['*discord.gg/*', '*discord.com/invite/*', '*free robux*', '*robux generator*', '*.ROBLOSECURITY*'] }]])
      if (!auto.some(a => a.name === name)) await tryIt(name, () => c.api('POST', `/guilds/${gid}/auto-moderation/rules`, { name, event_type: 1, trigger_type, trigger_metadata, actions: trigger_type === 3 || trigger_type === 5 || trigger_type === 1 || trigger_type === 4 ? stop : [], enabled: true, ...skip }));

    await step('Writing the messages…');
    const put = (k, m) => tryIt('Message in ' + k, async () => {
      const id = c.g.ids[k];
      if (c.g.posts[k]) try { await c.api('PATCH', `/channels/${id}/messages/${c.g.posts[k]}`, m); return; } catch (e) { if (e.status !== 404) throw e; }
      c.g.posts[k] = (await c.api('POST', `/channels/${id}/messages`, m)).id; await keep();
    });
    for (const [k, m] of Object.entries(posts(c))) await put(k, m);
    if (g0.features?.includes('COMMUNITY')) await tryIt('Onboarding', () => onboarding(c));
    await tryIt('Leaderboard', () => liveBoard(c));
    await tryIt('Invite link', async () => { if (!c.g.invite) c.g.invite = 'https://discord.gg/' + (await c.api('POST', `/channels/${c.g.ids.welcome}/invites`, { max_age: 0, max_uses: 0, unique: true })).code; });
    await keep();
    const st = await c.get('tick') || {}; if (st.macro === undefined) { st.macro = 0; await c.set('tick', st); }
    const extra = chans.filter(x => !Object.values(c.g.ids).includes(x.id)).map(x => x.type === 4 ? `**${esc(x.name)}**` : `<#${x.id}>`);
    return card('🎉 Your server is ready!', `Start in ${inCh(c, 'welcome')}.${c.g.invite ? `\n\n**Invite link:** ${c.g.invite}` : ''}${extra.length ? `\n\nThese were already here, so I left them. You can delete them:\n${extra.slice(0, 15).join(', ')}` : ''}${skipped.length ? `\n\n**I couldn't do these:**\n${skipped.map(x => '• ' + x).join('\n')}\n\nType **/setup** again to retry.` : ''}`);
  } finally { await keep(); await c.set('setup_lock', 0); }
}

async function liveBoard(c) {
  const m = card(`${E(c, 'rtrophy')} Leaderboards`, null, { color: GOLD, foot: 'Updates every hour', fields: await Promise.all(['level', 'week', 'streak', 'maker'].map(async k => ({ name: BOARDS[k], value: cut(await boardText(c, k, 5), 1000), inline: true }))) });
  if (c.g.posts.board) try { return await c.api('PATCH', `/channels/${ch(c, 'board')}/messages/${c.g.posts.board}`, m); } catch (e) { if (e.status !== 404) throw e; }
  c.g.posts.board = (await c.api('POST', `/channels/${ch(c, 'board')}/messages`, m)).id; await c.set('guild', c.g);
}

const b64 = async (c, u) => { const r = await c.f(u); if (!r.ok) throw new Error('image ' + r.status); const a = new Uint8Array(await r.arrayBuffer()); let s = ''; for (const x of a) s += String.fromCharCode(x); return 'data:image/png;base64,' + btoa(s); };

// ---- every 5 minutes ----

export async function boot(c) {
  const me = await c.api('GET', '/applications/@me');
  if (me.id !== c.env.app) throw new Error('wrong app');
  await c.set('app_owner', me.team ? me.team.owner_user_id : me.owner.id);
  await c.api('PUT', `/applications/${c.env.app}/commands`, commandList());
  await c.api('PATCH', '/applications/@me', { interactions_endpoint_url: c.env.url + '/functions/v1/discord', description: 'The RoGrind bot. Connect your account, get codes, find macros and more.\n' + SITE });
  if (await c.get('icon') !== 1) {
    const logo = await b64(c, RAW + 'logo.png');
    await c.api('PATCH', '/applications/@me', { icon: logo });
    await c.api('PATCH', '/users/@me', { avatar: logo });
    await c.set('icon', 1);
  }
}

export async function tick(c) {
  const ver = JSON.stringify(commandList()).length + ':' + c.env.version, done = await c.get('boot');
  if (done !== ver) { await boot(c); await c.set('boot', ver); }
  c.g = await c.get('guild'); if (!c.g?.ids?.general) return;
  const s = await c.get('tick') || {}, ok = async (what, fn) => { try { await fn(); } catch (e) { await c.set('error', { at: new Date().toISOString(), e: what + ': ' + String(e.message).slice(0, 400) }); } };
  // one-time changes to the server
  if (s.order !== 3) await ok('order', async () => {
    const at = await c.api('GET', `/guilds/${c.g.id}/channels`), bad = [], go = async (n, fn) => { try { await fn(); } catch (e) { bad.push(n + ': ' + e.message); } };
    for (const [k, , kind, list] of LAYOUT) {
      if (kind === 'in') await go(k, () => c.api('PATCH', '/channels/' + ch(c, k), { permission_overwrites: overs(c, kind, false) }));
      for (const [x, name, ro, type = 0] of list) await go(x, async () => {
        const po = overs(c, kind === 'staff' ? kind : 'in', !!ro, !!ro && (kind === 'in' || x === 'gw' || x === 'polls'));
        if (!ch(c, x)) { c.g.ids[x] = (at.find(y => y.parent_id === ch(c, k) && y.name === name) || await c.api('POST', `/guilds/${c.g.id}/channels`, { name, type, parent_id: ch(c, k), permission_overwrites: po })).id; await c.set('guild', c.g); }
        else if (kind === 'in' || x === 'gw' || x === 'polls') await c.api('PATCH', '/channels/' + ch(c, x), { permission_overwrites: po });
      });
    }
    if (ch(c, 'roles')) await go('hide pick-roles', () => c.api('PATCH', '/channels/' + ch(c, 'roles'), { parent_id: ch(c, 'c_staff'), permission_overwrites: overs(c, 'staff') }));
    await go('announcements', () => c.api('PATCH', '/channels/' + ch(c, 'updates'), { type: 5 }));
    await go('join messages', () => c.api('PATCH', '/guilds/' + c.g.id, { system_channel_id: ch(c, 'general'), system_channel_flags: 4 }));
    for (const [k, m] of Object.entries(posts(c))) if (c.g.posts[k]) await go('post ' + k, () => c.api('PATCH', `/channels/${ch(c, k)}/messages/${c.g.posts[k]}`, m));
    await go('order', () => c.api('PATCH', `/guilds/${c.g.id}/channels`, LAYOUT[1][3].map(([x], position) => ({ id: ch(c, x), position }))));
    await go('onboarding', () => onboarding(c));
    await c.set('migrated', bad);
    s.order = 3;
  });
  await ok('macros', async () => {
    const l = await c.rpc('bot_macros', { q: '', after: s.macro || 0 });
    for (const m of l.sort((a, b) => a.id - b.id)) { s.macro = m.id; await c.set('tick', s); const r = ch(c, 'p_mac'); await c.api('POST', `/channels/${ch(c, 'newmac')}/messages`, card('🆕 ' + m.name, `${m.about ? esc(m.about) + '\n\n' : ''}🎮 ${esc(m.game)}\n👤 ${esc(m.author)}`, { thumb: await gameIcon(c, m.place), foot: `Macro #${m.id}. Get it in RoGrind, under Macros`, content: `<@&${r}>`, mentions: { roles: [r] } })); }
  });
  await ok('giveaways', async () => { for (const g of await c.rest('GET', `giveaways?select=*&done=is.false&ends=lt.${encodeURIComponent(new Date().toISOString())}&limit=5`)) await endGive(c, g); });
  await ok('reports', async () => {
    const r = await c.rpc('bot_reports'), was = s.reported || {}, now = {};
    for (const m of r.macros) { now['m' + m.id] = m.n; if (!(was['m' + m.id] >= m.n)) await c.api('POST', `/channels/${ch(c, 'reports')}/messages`, card('🚨 Reported macro', `**${esc(m.name)}** for ${esc(m.game)}\nBy ${esc(m.author)}${m.about ? `\n> ${esc(m.about)}` : ''}\n\n${m.n} ${m.n === 1 ? 'report' : 'reports'}`, { color: RED, foot: 'Macro #' + m.id, rows: [row(btn('Keep it', `mac:keep:${m.id}`, 3), btn('Delete it', `mac:delete:${m.id}`, 4))] })); }
    for (const p of r.players) { now['p' + p.id] = p.n; if (!(was['p' + p.id] >= p.n)) await c.api('POST', `/channels/${ch(c, 'reports')}/messages`, card('🚨 Reported player', `**${esc(p.username)}** for ${esc(p.why)}\n\n${p.n} ${p.n === 1 ? 'report' : 'reports'}. Check it in RoGrind, in Settings, Moderation.`, { color: RED })); }
    s.reported = now;
  });
  await ok('update', async () => {
    if (Date.now() - (s.relAt || 0) < 18e5) return; s.relAt = Date.now();
    const r = await c.site('https://api.github.com/repos/RoGrind/RoGrind/releases/latest'), v = r?.tag_name?.match(/^v(\d+\.\d+)\./)?.[1];
    if (v && s.rel && v !== s.rel) await c.api('POST', `/channels/${ch(c, 'updates')}/messages`, card(`${E(c, 'rogrind')} RoGrind ${v} is out!`, 'Reopen RoGrind and it updates itself.', { rows: [getRow()] }));
    if (v) s.rel = v;
  });
  await ok('board', async () => { if (Date.now() - (s.boardAt || 0) > 36e5) { s.boardAt = Date.now(); await liveBoard(c); } });
  await ok('roles', () => syncSome(c, 12));
  await c.set('tick', s);
}

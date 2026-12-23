// lumex. — the Discord bot for Lumex Studios. It runs as a Supabase edge function: Discord sends each
// command here as a signed request, and a timer wakes it every 5 minutes. No secrets live in this file.
const IMG = 'https://raw.githubusercontent.com/RoGrind/RoGrind/a93918ac284a87638cbe3341b717222eb930a025/data/lumex/';

export const GROUP = 516757718;
const GROUP_URL = `https://www.roblox.com/communities/${GROUP}`;
const BLUE = 0x78aaff, RED = 0xff5d6c, GOLD = 0xf2c94c, INK = 0x111111;
const KEY = 'lx', TICKKEY = 'lxtick';

class Oops extends Error {}
const sleep = ms => new Promise(r => setTimeout(r, ms));
const bit = n => 1n << BigInt(n);
const P = { KICK: bit(1), BAN: bit(2), CHANNELS: bit(4), GUILD: bit(5), VIEW: bit(10), SEND: bit(11), MESSAGES: bit(13), EMBED: bit(14), FILES: bit(15), HISTORY: bit(16), CONNECT: bit(20), SPEAK: bit(21), NICKS: bit(27), ROLES: bit(28), MANAGE_ROLES: bit(28), COMMANDS: bit(31), THREADS: bit(34), THREADSEND: bit(38), MODERATE: bit(40) };
export const INVITE_PERMS = [0, 1, 2, 4, 5, 6, 10, 11, 13, 14, 15, 16, 18, 20, 21, 27, 28, 30, 31, 34, 35, 38, 40, 43, 49].map(bit).reduce((a, b) => a | b).toString();

const esc = s => String(s ?? '').replace(/[\\`*_~|>#\[\]()<@]/g, '\\$&');
const cut = (s, n) => { const a = [...String(s ?? '')]; return a.length > n ? a.slice(0, n - 1).join('').trimEnd() + '…' : a.join(''); };
const num = n => Number(n || 0).toLocaleString('en');
const short = n => n >= 1e9 ? (n / 1e9).toFixed(1).replace(/\.0$/, '') + 'B' : n >= 1e6 ? (n / 1e6).toFixed(1).replace(/\.0$/, '') + 'M' : n >= 1e4 ? (n / 1e3).toFixed(1).replace(/\.0$/, '') + 'K' : num(n);
const hm = m => m >= 60 ? `${Math.floor(m / 60)}h ${m % 60}m` : `${m}m`;
const ts = (d, f = 'R') => `<t:${Math.floor(new Date(d) / 1000)}:${f}>`;
let LOGO_URL = '';

// ---- the server's layout. /setup makes what's missing and reuses channels and roles with these exact names ----

const MODPERMS = P.KICK | P.BAN | P.MODERATE | P.MESSAGES | P.CHANNELS | P.NICKS | P.THREADS;
// top role first
export const ROLES = [['owner', '👑 Owner', 0xffffff, true, 0n], ['mod', '🛡️ Mod', BLUE, true, MODPERMS], ['creator', '🎥 Content Creator', 0xff6f8f, true, 0n], ['partner', '🤝 Partner', 0x9b8cff, true, 0n], ['bots', '🤖 Bots', 0x5c6b80, true, 0n],
  ['r_test', '🧪 Playtester', 0x9bc2ff, false, 0n], ['r_news', '📰 Game news', 0, false, 0n], ['r_gw', '🎁 Giveaways', 0, false, 0n]];
// [key, category, [channel key, name, who: read | talk | staff | creator, type 0 text / 2 voice / 5 announcements]]
export const LAYOUT = [
  ['c_start', '📌 START HERE', [['welcome', '👋・welcome', 'read'], ['rules', '📜・rules', 'read'], ['ann', '📢・announcements', 'read', 5], ['roles', '🔔・roles', 'read']]],
  ['c_chat', '💬 CHAT', [['general', '💬・general', 'talk'], ['media', '📸・media', 'talk'], ['cmds', '🤖・commands', 'talk']]],
  ['c_games', '🎮 LUMEX GAMES', [['games', '🎮・games', 'read'], ['wrng', '⚔️・weapon-rng', 'read'], ['test', '🧪・playtesting', 'read'], ['bugs', '🐛・bug-reports', 'read']]],
  ['c_com', '🧰 COMMUNITY', [['ideas', '💡・ideas', 'read'], ['gw', '🎁・giveaways', 'read'], ['polls', '📊・polls', 'read'], ['support', '🎫・support', 'read'], ['apps', '📝・applications', 'read']]],
  ['c_content', '🎬 CONTENT', [['partners', '🤝・partnerships', 'read'], ['crules', '📜・creator-rules', 'read'], ['videos', '🎬・videos', 'creatorpost'], ['cchat', '🎥・creator-chat', 'creator']]],
  ['c_voice', '🎧 VOICE', [['v1', '🎧・Hangout', 'talk', 2], ['v2', '🎮・Gaming', 'talk', 2], ['v3', '🎥・Creators', 'creator', 2]]],
  ['c_staff', '🔒 STAFF', [['sann', '📢・staff-announcements', 'staffread'], ['staff', '🛡️・staff-chat', 'staff'], ['modlog', '📋・mod-log', 'staffread']]],
  ['c_tick', '🎫 TICKETS', []]];
const norm = n => String(n || '').toLowerCase().replace(/[^a-z0-9]/g, '');
const catKind = l => l.length && l.every(x => x[2].startsWith('staff')) ? 'staffread' : '';

// ---- commands ----

const STR = 3, INT = 4, USER = 6, CHAN = 7;
const opt = (name, description, type = STR, x = {}) => ({ name, description, type, required: true, ...x });
const may = { required: false };
const pick = (...l) => ({ choices: l.map(([value, name]) => ({ name, value })) });
const who = opt('member', 'Who', USER), why = opt('reason', 'Why', STR, { ...may, max_length: 300 });
const gameOpt = (req = true) => opt('game', 'Which game', STR, { autocomplete: true, required: req });

// each: [group, description, options, run, {priv, perm}]. perm 'owner' is only for the studio owner.
export const CMD = {
  help: ['all', 'See what I can do', [], cHelp, { priv: 1 }],
  games: ['all', 'See all Lumex games', [], cGames],
  game: ['all', 'See how one of our games is doing', [gameOpt()], cGame],
  bug: ['all', 'Report a bug in one of our games', [gameOpt(false)], null],
  suggest: ['all', 'Send an idea for our games', [opt('idea', 'Your idea', STR, { min_length: 8, max_length: 800 })], cIdea, { priv: 1 }],
  roles: ['all', 'Pick which pings you get', [], cRoles, { priv: 1 }],
  invite: ['all', 'Get a link to invite friends', [], cInvite, { priv: 1 }],
  server: ['all', 'See how big we are', [], cServer],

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

  setup: ['owner', 'Build or fix the bot\'s channels and roles', [], cSetup, { priv: 1, perm: 'owner' }],
  gamechannel: ['owner', 'Pick where updates for a game get posted', [gameOpt(), opt('channel', 'The channel for its updates', CHAN, { channel_types: [0, 5] })], cGameCh, { priv: 1, perm: 'owner' }],
  addgame: ['owner', 'Add a game to the games channel', [opt('link', 'The Roblox game link', STR, { max_length: 200 })], cAddGame, { priv: 1, perm: 'owner' }],
  removegame: ['owner', 'Take a game off the games channel', [gameOpt()], cRemoveGame, { priv: 1, perm: 'owner' }],
  newgame: ['owner', 'Show off a new game and post its launch', [gameOpt(), opt('ping', 'Ping people who want game news?', STR, { ...may, ...pick(['yes', 'Yes'], ['no', 'No']) })], cNewGame, { priv: 1, perm: 'owner' }],
  gameupdate: ['owner', 'Post an update for a game', [gameOpt(), opt('ping', 'Ping people who want game news?', STR, { ...may, ...pick(['yes', 'Yes'], ['no', 'No']) })], null, { perm: 'owner' }],
  playtest: ['owner', 'Plan a playtest', [gameOpt(), opt('minutes', 'Starts in how many minutes (0 is now)', INT, { min_value: 0, max_value: 20160 }), opt('note', 'What to test', STR, { ...may, max_length: 300 })], cPlaytest, { priv: 1, perm: 'owner' }],
  announce: ['owner', 'Post a big announcement', [opt('channel', 'Where', CHAN, { ...may, channel_types: [0, 5] }), opt('ping', 'Who to ping', STR, { ...may, ...pick(['no', 'Nobody'], ['news', 'Game news'], ['everyone', 'Everyone']) })], null, { perm: 'owner' }],
  say: ['owner', 'Talk as the bot', [opt('text', 'What to say', STR, { max_length: 1800 }), opt('channel', 'Where', CHAN, { ...may, channel_types: [0, 5] })], cSay, { priv: 1, perm: 'owner' }],
  giveaway: ['owner', 'Start a giveaway', [opt('prize', 'What they win', STR, { max_length: 100 }), opt('minutes', 'How long', INT, { min_value: 5, max_value: 43200 }), opt('winners', 'How many winners', INT, { ...may, min_value: 1, max_value: 20 })], cGive, { priv: 1, perm: 'owner' }],
  endgiveaway: ['owner', 'End the newest giveaway now', [], cEndGive, { priv: 1, perm: 'owner' }],
  creator: ['mod', 'Give or take the Content Creator role', [who, opt('action', 'Give or take', STR, { ...may, ...pick(['give', 'Give'], ['take', 'Take away']) })], cCreator, { priv: 1, perm: P.MANAGE_ROLES }],
  addmod: ['owner', 'Make someone a mod', [who], c => cMod(c, true), { priv: 1, perm: 'owner' }],
  removemod: ['owner', "Take away someone's mod", [who], c => cMod(c, false), { priv: 1, perm: 'owner' }],
};

export const commandList = () => Object.entries(CMD).map(([name, [, description, options, , x = {}]]) => ({
  name, description, options: options.length ? [...options].sort((a, b) => b.required - a.required) : undefined, contexts: [0], integration_types: [0],
  ...(x.perm ? { default_member_permissions: x.perm === 'owner' ? '0' : x.perm.toString() } : {}),
}));

export function makeBot(env) {
  const f = env.fetch || fetch;
  async function api(method, path, body, reason) {
    for (let n = 0; ; n++) {
      const r = await f('https://discord.com/api/v10' + path, { method, headers: { authorization: 'Bot ' + env.token, 'content-type': 'application/json', 'user-agent': 'DiscordBot (lumex, 1)', ...(reason ? { 'x-audit-log-reason': encodeURIComponent(cut(reason, 300)) } : {}) }, body: body === undefined ? undefined : JSON.stringify(body) });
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
  const { color = BLUE, rows, thumb, image, fields, foot, content, mentions, author } = x;
  return { content, embeds: [{ title: title && cut(title, 250), description: text && cut(text, 4000), color, thumbnail: thumb ? { url: thumb } : undefined, image: image ? { url: image } : undefined, fields, footer: { text: foot || 'lumex. studios', icon_url: LOGO_URL || undefined }, author }], components: rows, allowed_mentions: mentions || quiet.allowed_mentions };
}
const row = (...b) => ({ type: 1, components: b });
const btn = (label, custom_id, style = 2, emoji) => ({ type: 2, style, label, custom_id, emoji: emoji ? { name: emoji } : undefined });
const url = (label, u, emoji) => ({ type: 2, style: 5, label, url: u, emoji: emoji ? { name: emoji } : undefined });
export async function handle(req, env) {
  if (req.method !== 'POST') return new Response('lumex. bot', { status: 200 });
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
  LOGO_URL ||= bot.env.url + '/storage/v1/object/public/brand/lumex.png';
  const c = { ...bot, i, user: i.member?.user || i.user, o: Object.fromEntries((i.data?.options || []).map(x => [x.name, x.value])) };
  c.name = c.user?.global_name || c.user?.username;
  const reply = m => ({ type: 4, data: { ...m, flags: 64 } });
  const later = (type, flags, fn) => {
    bot.env.wait((async () => {
      const done = m => bot.api('PATCH', `/webhooks/${bot.env.app}/${i.token}/messages/@original`, m);
      c.edit = done;
      try { const m = await fn(); if (m) await done(m); } catch (e) {
        if (!(e instanceof Oops)) await bot.set('lxerror', { at: new Date().toISOString(), e: String(e.message).slice(0, 500), cmd: i.data?.name || i.data?.custom_id }).catch(() => 0);
        const t = e instanceof Oops ? e.message : e.code === 50013 ? "I'm not allowed to do that. In Server Settings, then Roles, drag my role near the top." : 'Something went wrong. Try again in a minute.';
        const m = card(null, '❌ ' + t, { color: RED });
        if (type === 6) await bot.api('POST', `/webhooks/${bot.env.app}/${i.token}`, { ...m, flags: 64 }).catch(() => 0); else await done(m).catch(() => 0);
      }
    })());
    return { type, data: flags ? { flags } : undefined };
  };
  if (!i.guild_id) return reply(card(null, 'Use me in the Lumex server.'));
  const name = i.data?.name, id = i.data?.custom_id || '';

  if (i.type === 4) { // suggestions while typing a game
    const l = (await bot.get('lxgames'))?.list || [], q = String(i.data.options.find(x => x.focused)?.value || '').toLowerCase();
    return { type: 8, data: { choices: l.filter(g => g.name.toLowerCase().includes(q)).slice(0, 25).map(g => ({ name: cut(g.name, 100), value: String(g.u) })) } };
  }
  c.g = await bot.get(KEY);
  if (name !== 'setup' && c.g?.id !== i.guild_id) return reply(card(null, c.g ? 'I only work in the Lumex server.' : 'The owner needs to type `/setup` first.'));

  if (i.type === 2) {
    const d = CMD[name]; if (!d) return reply(card(null, "I don't know that one."));
    const x = d[4] || {};
    if (x.perm === 'owner' ? !await isOwner(c) : x.perm && !canPerm(c, x.perm)) return reply(card(null, "❌ You can't use that one.", { color: RED }));
    if (name === 'announce') return modal('announce:' + (c.o.ping || 'no') + ':' + (c.o.channel || ''), 'New announcement', [['title', 'Title', 1, 200], ['text', 'What do you want to say?', 2, 3500]]);
    if (name === 'gameupdate') { const g = await findGame(c, c.o.game); return modal(`upd:${g.u}:${c.o.ping || 'yes'}`, cut('Update for ' + g.name, 45), [['title', 'Update name', 1, 100, 'Winter update'], ['text', "What's new?", 2, 3000, '- New weapons\n- Bug fixes']]); }
    if (name === 'bug') return bugModal(c.o.game || '0');
    return later(5, x.priv ? 64 : 0, () => d[3](c));
  }
  if (i.type === 5) {
    c.v = Object.fromEntries(i.data.components.flatMap(r => r.components || [r.component]).map(x => [x.custom_id, x.value]));
    if (id === 'ticket') return later(5, 64, () => openTicket(c, c.v.what));
    if (id.startsWith('apply:') && APPS[id.slice(6)]) { const [t, f] = APPS[id.slice(6)]; return later(5, 64, () => openTicket(c, `**${t}**\n\n` + f.map(([k, l]) => `**${l}**\n${c.v[k] || '-'}`).join('\n\n'))); }
    if (id.startsWith('bugm:')) return later(5, 64, () => doBug(c, id.slice(5)));
    if (id.startsWith('announce:')) return await isOwner(c) ? later(5, 64, () => doAnnounce(c, id.split(':')[1], id.split(':')[2])) : reply(card(null, 'No.'));
    if (id.startsWith('upd:')) return await isOwner(c) ? later(5, 64, () => doUpdate(c, id.split(':')[1], id.split(':')[2] === 'yes')) : reply(card(null, 'No.'));
  }
  if (i.type === 3) {
    if (id.startsWith('apply:')) return modal(id, APPS[id.slice(6)]?.[0] || 'Apply', (APPS[id.slice(6)] || APPS.staff)[1]);
    if (id === 'ticket') return modal('ticket', 'Get help', [['what', 'What do you need help with?', 2, 900]]);
    if (id.startsWith('bug:')) return bugModal(id.slice(4));
    if (id.startsWith('role:')) return later(5, 64, () => toggleRole(c, id.slice(5)));
    if (id.startsWith('gw:')) return later(5, 64, () => enter(c, id.slice(3)));
    if (id.startsWith('pt:')) return later(5, 64, () => signUp(c, id.slice(3)));
    if (id.startsWith('tk:')) return later(5, 64, () => ticketBtn(c, id.slice(3)));
    if (id.startsWith('idea:') || id.startsWith('fix:')) return canPerm(c, P.MODERATE) ? later(6, 0, () => staffBtn(c, id)) : reply(card(null, 'Only staff can do that.'));
  }
  return reply(card(null, "I don't know that one."));
}
const modal = (custom_id, title, fields) => ({ type: 9, data: { custom_id, title, components: fields.map(([id, label, style, max, placeholder]) => row({ type: 4, custom_id: id, label, style, max_length: max, min_length: style === 2 ? 5 : 1, placeholder })) } });
const bugModal = u => modal('bugm:' + (/^\d+$/.test(u) ? u : '0'), 'Report a bug', [['what', 'What went wrong?', 2, 1000, 'What you did, what happened, and what should have happened'], ['where', 'Your device (PC, phone, console…)', 1, 60]]);

// ---- helpers ----

const ch = (c, k) => c.g?.ids?.[k];
const inCh = (c, k) => ch(c, k) ? `<#${ch(c, k)}>` : '#' + k;
async function log(c, text, color = BLUE) { if (ch(c, 'modlog')) await c.api('POST', `/channels/${ch(c, 'modlog')}/messages`, card(null, text, { color })).catch(() => 0); }
const limit = async (c, k, n) => { if (await c.rpc('hit_limit', { k: `lx:${k}:${c.user.id}`, most: n })) throw new Oops("You're doing that too much. Try again later."); };
const clean = async (c, t) => { if (await c.rpc('bad_text', { t })) throw new Oops('Keep it clean, with no links or contact info.'); };
const play = g => `https://www.roblox.com/games/${g.place}`;
const newsCh = (c, g) => c.g.gameCh?.[g.u] || (/weapon/i.test(g.name) && ch(c, 'wrng')) || ch(c, 'games');

// ---- games, straight from Roblox ----

const rbx = async (c, u) => { const j = await c.site(u); return j?.data || []; };
const img = u => /^https:\/\/[\w.-]+\.rbxcdn\.com\//.test(u || '') ? u : undefined;
// every game in the Lumex group, plus any added with /addgame
export async function loadGames(c) {
  const st = await c.get('lxgames') || { extra: [], hidden: [], featured: null, list: [] };
  const group = (await rbx(c, `https://games.roblox.com/v2/groups/${GROUP}/games?accessFilter=Public&limit=50&sortOrder=Desc`)).map(g => g.id);
  const ids = [...new Set([...group, ...st.extra])].filter(u => !st.hidden.includes(u)).slice(0, 30);
  if (!ids.length) { st.list = []; return st; }
  const q = ids.join(','), [info, votes, icons, thumbs] = await Promise.all([
    rbx(c, `https://games.roblox.com/v1/games?universeIds=${q}`), rbx(c, `https://games.roblox.com/v1/games/votes?universeIds=${q}`),
    rbx(c, `https://thumbnails.roblox.com/v1/games/icons?universeIds=${q}&returnPolicy=PlaceHolder&size=512x512&format=Png&isCircular=false`),
    rbx(c, `https://thumbnails.roblox.com/v1/games/multiget/thumbnails?universeIds=${q}&countPerUniverse=1&defaults=true&size=768x432&format=Png&isCircular=false`)]);
  if (!info.length) return st; // Roblox didn't answer, so keep what we had
  const old = Object.fromEntries(st.list.map(g => [g.u, g]));
  st.list = info.map(g => {
    const v = votes.find(x => x.id === g.id), all = (v?.upVotes || 0) + (v?.downVotes || 0);
    return { u: g.id, place: g.rootPlaceId, name: g.name, about: g.description || '', playing: g.playing || 0, visits: g.visits || 0, favs: g.favoritedCount || 0,
      rating: all ? Math.round(v.upVotes / all * 100) : null, updated: g.updated, created: g.created, posted: old[g.id]?.posted || 0,
      icon: img(icons.find(x => x.targetId === g.id)?.imageUrl), thumb: img(thumbs.find(x => x.universeId === g.id)?.thumbnails?.[0]?.imageUrl) };
  }).sort((a, b) => (b.u === st.featured) - (a.u === st.featured) || Date.parse(b.created) - Date.parse(a.created));
  return st;
}
async function findGame(c, v) {
  const st = await c.get('lxgames'), l = st?.list || [], q = String(v || '').toLowerCase();
  const g = l.find(x => String(x.u) === q || String(x.place) === q) || l.find(x => x.name.toLowerCase() === q) || l.find(x => x.name.toLowerCase().includes(q));
  if (!g) throw new Oops("I can't find that game. Pick one from the list, or the owner can add it with /addgame.");
  return g;
}
function gameCard(g, st, x = {}) {
  const isNew = st?.featured === g.u;
  return {
    embeds: [{ title: cut((isNew ? '🆕 ' : '') + g.name, 250), url: play(g), description: cut(g.about.replace(/\n{3,}/g, '\n\n'), x.long ? 1200 : 350) || undefined, color: isNew ? BLUE : INK,
      thumbnail: g.icon ? { url: g.icon } : undefined, image: g.thumb ? { url: g.thumb } : undefined,
      fields: [['🟢 Playing now', num(g.playing)], ['👀 Visits', short(g.visits)], ['⭐ Favorites', short(g.favs)], ...(g.rating !== null ? [['👍 Liked', g.rating + '%']] : []), ['🛠️ Updated', ts(g.updated)]].map(([name, value]) => ({ name, value, inline: true })),
      footer: { text: 'lumex. studios · stats update every hour', icon_url: LOGO_URL || undefined } }],
    components: [row(url('Play', play(g), '▶️'), url('Join the group', GROUP_URL, '👥'), btn('Report a bug', 'bug:' + g.u, 2, '🐛'))], allowed_mentions: { parse: [] } };
}
async function cGames(c) {
  const st = await c.get('lxgames'), l = st?.list || [];
  if (!l.length) throw new Oops('There are no games yet.');
  return card('🎮 Lumex games', l.map(g => `**[${esc(g.name)}](${play(g)})**${st.featured === g.u ? ' 🆕' : ''}\n🟢 ${num(g.playing)} playing · 👀 ${short(g.visits)} visits`).join('\n\n') + `\n\nSee them all in ${inCh(c, 'games')}.`, { thumb: LOGO_URL });
}
async function cGame(c) { const st = await c.get('lxgames'); return gameCard(await findGame(c, c.o.game), st, { long: 1 }); }

// the games channel: a header, then one card per game, kept up to date
export async function drawGames(c, st) {
  const id = ch(c, 'games'); if (!id) return;
  c.g.posts ||= {}; c.g.gameMsgs ||= {};
  const put = async (k, m, store) => {
    if (store[k]) try { await c.api('PATCH', `/channels/${id}/messages/${store[k]}`, m); return; } catch (e) { if (e.status !== 404) throw e; }
    store[k] = (await c.api('POST', `/channels/${id}/messages`, m)).id; await c.set(KEY, c.g);
  };
  const order = st.list.map(g => String(g.u)), have = Object.keys(c.g.gameMsgs);
  // games added, removed or moved: post the cards again, in order
  if (have.length !== order.length || have.some((k, n) => k !== order[n])) {
    for (const m of Object.values(c.g.gameMsgs)) await c.api('DELETE', `/channels/${id}/messages/${m}`).catch(() => 0);
    c.g.gameMsgs = {};
  }
  await put('games', { embeds: [{ title: 'lumex. studios', description: `Every game we make, with live stats.\n\nPress **Play** to jump in, or **Report a bug** if something breaks.`, color: INK, image: { url: c.env.url + '/storage/v1/object/public/brand/banner.png' } }],
    components: [row(url('Our Roblox group', GROUP_URL, '👥'), btn('Game news pings', 'role:r_news', 2, '📰'), btn('Become a playtester', 'role:r_test', 2, '🧪'))], allowed_mentions: { parse: [] } }, c.g.posts);
  for (const g of st.list) await put(String(g.u), gameCard(g, st), c.g.gameMsgs);
  if (!st.list.length) await put('none', card(null, 'Our games show up here.'), c.g.gameMsgs);
}
async function refresh(c) { const st = await loadGames(c); await c.set('lxgames', st); await drawGames(c, st); return st; }

function parsePlace(s) { const m = String(s).match(/roblox\.com\/(?:[a-z]{2}\/)?games\/(\d+)/i) || String(s).trim().match(/^(\d{4,20})$/); return m?.[1]; }
async function cAddGame(c) {
  const p = parsePlace(c.o.link); if (!p) throw new Oops('Paste the game link, like https://www.roblox.com/games/123456/My-Game');
  const j = await c.site(`https://apis.roblox.com/universes/v1/places/${p}/universe`); if (!j?.universeId) throw new Oops("Roblox doesn't know that game. Is it public?");
  const st = await c.get('lxgames') || { extra: [], hidden: [], featured: null, list: [] };
  st.extra = [...new Set([...st.extra, j.universeId])]; st.hidden = st.hidden.filter(x => x !== j.universeId);
  await c.set('lxgames', st);
  const n = await refresh(c), g = n.list.find(x => x.u === j.universeId);
  return card(null, g ? `Added **${esc(g.name)}** to ${inCh(c, 'games')}. Use **/newgame** to show it off.` : 'Added it, but Roblox is slow right now. It shows up within the hour.');
}
async function cGameCh(c) {
  const g = await findGame(c, c.o.game);
  c.g.gameCh = { ...c.g.gameCh, [g.u]: c.o.channel }; await c.set(KEY, c.g);
  return card(null, `Updates for **${esc(g.name)}** go in <#${c.o.channel}> now.`);
}
async function cRemoveGame(c) {
  const g = await findGame(c, c.o.game), st = await c.get('lxgames');
  st.extra = st.extra.filter(x => x !== g.u); st.hidden = [...new Set([...st.hidden, g.u])]; if (st.featured === g.u) st.featured = null;
  await c.set('lxgames', st); await refresh(c);
  return card(null, `Took **${esc(g.name)}** off ${inCh(c, 'games')}.`);
}
async function cNewGame(c) {
  const g = await findGame(c, c.o.game), st = await c.get('lxgames'), ping = c.o.ping !== 'no', r = ch(c, 'r_news');
  st.featured = g.u; await c.set('lxgames', st); const n = await refresh(c), x = n.list.find(y => y.u === g.u) || g;
  const m = gameCard(x, n, { long: 1 });
  m.embeds[0].title = '🆕 OUT NOW: ' + cut(x.name, 200); m.embeds[0].footer.text = 'lumex. studios';
  const to = newsCh(c, x) === ch(c, 'games') ? null : newsCh(c, x);
  if (to) await c.api('POST', `/channels/${to}/messages`, { ...m, content: ping ? `<@&${r}>` : undefined, allowed_mentions: { roles: ping ? [r] : [] } });
  return card(null, `🆕 **${esc(x.name)}** is at the top of ${inCh(c, 'games')}.${to ? ` The launch post is in <#${to}>.` : ' Use **/gamechannel** to give it its own updates channel.'}`);
}
async function doUpdate(c, u, ping) {
  const g = await findGame(c, u), r = ch(c, 'r_news');
  await c.api('POST', `/channels/${newsCh(c, g)}/messages`, { content: ping ? `<@&${r}>` : undefined, allowed_mentions: { roles: ping ? [r] : [] },
    embeds: [{ author: { name: g.name, icon_url: g.icon }, title: '🛠️ ' + cut(c.v.title, 200), url: play(g), description: cut(c.v.text, 3500), color: BLUE, image: g.thumb ? { url: g.thumb } : undefined, footer: { text: 'lumex. studios', icon_url: LOGO_URL } }],
    components: [row(url('Play now', play(g), '▶️'))] });
  return card(null, `Posted in <#${newsCh(c, g)}>.`);
}

// ---- playtests ----

async function cPlaytest(c) {
  const g = await findGame(c, c.o.game), at = new Date(Date.now() + c.o.minutes * 6e4), r = ch(c, 'r_test');
  const [t] = await c.rest('POST', 'playtests', { game: g.u, name: g.name, place: g.place, at: at.toISOString(), note: c.o.note || '', channel: ch(c, 'test'), started: c.o.minutes === 0 }, 'return=representation');
  const m = await c.api('POST', `/channels/${ch(c, 'test')}/messages`, { ...ptCard(t, 0, g), content: `<@&${r}>`, allowed_mentions: { roles: [r] } });
  await c.rest('PATCH', 'playtests?id=eq.' + t.id, { message: m.id });
  return card(null, `🧪 Posted in ${inCh(c, 'test')}. ${c.o.minutes ? 'I\'ll ping everyone who signs up when it starts.' : ''}`);
}
function ptCard(t, n, g) {
  return { embeds: [{ title: '🧪 Playtest: ' + cut(t.name, 200), url: `https://www.roblox.com/games/${t.place}`, description: `${t.started ? '**Happening now!**' : `Starts ${ts(t.at)} (${ts(t.at, 't')})`}${t.note ? `\n\n**What to test:** ${esc(t.note)}` : ''}\n\n✋ **${n}** signed up\n\nFound a bug? Press **Report a bug** on the game in the games channel.`, color: BLUE, thumbnail: g?.icon ? { url: g.icon } : undefined, footer: { text: 'lumex. studios', icon_url: LOGO_URL } }],
    components: [row(btn("I'm in", 'pt:' + t.id, 3, '✋'), url('Play', `https://www.roblox.com/games/${t.place}`, '▶️'))] };
}
async function signUp(c, id) {
  if (!/^\d+$/.test(id)) throw new Oops('That playtest is gone.');
  const [t] = await c.rest('GET', 'playtests?select=*&id=eq.' + id); if (!t) throw new Oops('That playtest is gone.');
  if (Date.parse(t.at) < Date.now() - 3 * 36e5) throw new Oops('That playtest is over.');
  const r = await c.rest('POST', 'playtest_signups', { playtest: t.id, discord_id: c.user.id }, 'resolution=ignore-duplicates,return=representation');
  const n = (await c.rest('GET', 'playtest_signups?select=discord_id&playtest=eq.' + t.id)).length;
  if (t.message) await c.api('PATCH', `/channels/${t.channel}/messages/${t.message}`, ptCard(t, n, (await c.get('lxgames'))?.list?.find(g => g.u === t.game))).catch(() => 0);
  return card(null, r?.length ? `✋ You're in! ${t.started ? 'Jump in now.' : `I'll ping you ${ts(t.at)}.`}` : "You're already signed up.");
}

// ---- bugs and ideas ----

async function doBug(c, u) {
  await limit(c, 'bug', 6); await clean(c, c.v.what);
  let g = null; if (u !== '0') g = await findGame(c, u).catch(() => null);
  const m = await c.api('POST', `/channels/${ch(c, 'bugs')}/messages`, { embeds: [{ author: g ? { name: g.name, icon_url: g.icon } : undefined, title: '🐛 Bug report', description: cut(esc(c.v.what), 3000), color: RED,
    fields: c.v.where ? [{ name: 'Device', value: cut(esc(c.v.where), 100), inline: true }] : undefined, footer: { text: 'From ' + c.name, icon_url: LOGO_URL } }],
    components: [row(btn('Fixed', 'fix:yes', 3), btn("Can't fix", 'fix:no', 4))], allowed_mentions: { parse: [] } });
  return card(null, `Thanks! It's in ${inCh(c, 'bugs')}.`);
}
async function cIdea(c) {
  await limit(c, 'idea', 4); await clean(c, c.o.idea);
  const m = await c.api('POST', `/channels/${ch(c, 'ideas')}/messages`, card('💡 New idea', esc(c.o.idea), { color: GOLD, foot: 'From ' + c.name, rows: [row(btn('Accept', 'idea:yes', 3), btn('No', 'idea:no', 4))] }));
  for (const e of ['👍', '👎']) await c.api('PUT', `/channels/${ch(c, 'ideas')}/messages/${m.id}/reactions/${encodeURIComponent(e)}/@me`).catch(() => 0);
  return card(null, `Thanks! It's in ${inCh(c, 'ideas')}.`);
}
async function staffBtn(c, id) {
  const e = c.i.message.embeds[0], t = { 'idea:yes': '✅ Accepted', 'idea:no': '❌ Not now', 'fix:yes': '✅ Fixed', 'fix:no': "❌ Can't fix" }[id];
  if (!t) return;
  return { embeds: [{ ...e, title: `${e.title.split(' (')[0]} (${t})`, color: id.endsWith('no') ? INK : BLUE }], components: [] };
}

// ---- everyone ----

function cHelp(c) {
  const list = g => Object.entries(CMD).filter(([, d]) => d[0] === g).map(([n, d]) => `**/${n}** ${d[1]}`).join('\n');
  const fields = [{ name: '🎮 Everyone', value: list('all') }];
  if (canPerm(c, P.MODERATE)) fields.push({ name: '🛡️ Mods', value: list('mod') });
  return (async () => { if (await isOwner(c)) fields.push({ name: '👑 Owner', value: list('owner') }); for (const f of fields) f.value = cut(f.value, 1020); return card('What I can do', null, { fields }); })();
}
function cRoles(c) { return card('🔔 Pick your pings', 'Press one to get it. Press it again to remove it.', { rows: [roleRow()] }); }
const roleRow = () => row(btn('Game news', 'role:r_news', 2, '📰'), btn('Playtester', 'role:r_test', 2, '🧪'), btn('Giveaways', 'role:r_gw', 2, '🎁'));
async function toggleRole(c, k) {
  if (!['r_news', 'r_test', 'r_gw'].includes(k) || !ch(c, k)) throw new Oops("That's not a role.");
  const has = c.i.member.roles.includes(ch(c, k));
  await c.api(has ? 'DELETE' : 'PUT', `/guilds/${c.g.id}/members/${c.user.id}/roles/${ch(c, k)}`);
  return card(null, has ? `Removed <@&${ch(c, k)}>.` : `You have <@&${ch(c, k)}> now.${k === 'r_test' ? ' You\'ll get pinged when we need playtesters.' : ''}`);
}
function cInvite(c) { return card(null, c.g.invite ? `Invite your friends:\n${c.g.invite}` : "There isn't a link yet."); }
async function cServer(c) {
  const g = await c.api('GET', `/guilds/${c.g.id}?with_counts=true`), l = (await c.get('lxgames'))?.list || [];
  return card(g.name, null, { thumb: LOGO_URL, fields: [['👥 Members', num(g.approximate_member_count)], ['🟢 Online', num(g.approximate_presence_count)], ['🎮 Games', num(l.length)], ['🕹️ Playing our games now', num(l.reduce((a, x) => a + x.playing, 0))], ['👀 Total visits', short(l.reduce((a, x) => a + x.visits, 0))]].map(([name, value]) => ({ name, value, inline: true })) });
}
async function doAnnounce(c, ping, where) {
  const id = /^\d+$/.test(where || '') ? where : ch(c, 'ann') || ch(c, 'games'), r = ch(c, 'r_news');
  const content = ping === 'everyone' ? '@everyone' : ping === 'news' ? `<@&${r}>` : undefined;
  await c.api('POST', `/channels/${id}/messages`, { ...card('📢 ' + c.v.title, c.v.text), content, allowed_mentions: ping === 'everyone' ? { parse: ['everyone'] } : { roles: ping === 'news' ? [r] : [] } });
  return card(null, `Posted in <#${id}>.`);
}
async function cCreator(c) {
  const on = c.o.action !== 'take';
  await c.api(on ? 'PUT' : 'DELETE', `/guilds/${c.g.id}/members/${c.o.member}/roles/${ch(c, 'creator')}`, undefined, c.user.username);
  if (on && ch(c, 'cchat')) await c.api('POST', `/channels/${ch(c, 'cchat')}/messages`, { content: `🎥 Welcome <@${c.o.member}>! Read ${inCh(c, 'crules')} if you haven't yet.`, allowed_mentions: { users: [c.o.member] } }).catch(() => 0);
  await log(c, `🎥 <@${c.user.id}> ${on ? 'gave' : 'took'} the creator role ${on ? 'to' : 'from'} <@${c.o.member}>`);
  return card(null, on ? `🎥 <@${c.o.member}> is a content creator now.` : `<@${c.o.member}> isn't a content creator anymore.`);
}
async function cMod(c, on) { await c.api(on ? 'PUT' : 'DELETE', `/guilds/${c.g.id}/members/${c.o.member}/roles/${ch(c, 'mod')}`, undefined, c.user.username); await log(c, `🛡️ <@${c.user.id}> ${on ? 'made' : 'removed'} <@${c.o.member}> ${on ? 'a mod' : 'as a mod'}`); return card(null, on ? `🛡️ <@${c.o.member}> is a mod now.` : `<@${c.o.member}> isn't a mod anymore.`); }

// ---- building ----

const APPS = {
  staff: ['🛡️ Staff application', [['age', 'How old are you?', 1, 10], ['tz', 'What time zone are you in?', 1, 40], ['why', 'Why do you want to be staff?', 2, 900], ['exp', 'Have you been staff before? Where?', 2, 600]]],
  creator: ['🎥 Content creator application', [['link', 'Link to your channel', 1, 200], ['subs', 'How many followers or subscribers?', 1, 40], ['what', 'What do you make?', 2, 600]]],
  partner: ['🤝 Partnership application', [['link', 'Your server or group invite link', 1, 200], ['size', 'How many members?', 1, 40], ['what', 'What is it about, and what would we do together?', 2, 800]]],
};
const RULES = `**1. Be kind.** No bullying, hate, drama or harassment.
**2. Keep it clean.** Nothing 18+, gross or gory.
**3. No spam, ads or invite links.** Want to partner? Open a ticket.
**4. Stay safe.** Never share passwords, cookies or personal info. Staff will never ask.
**5. No scams, trading or begging for Robux.**
**6. No exploits or leaks.** Found a bug? Report it, don't abuse it.
**7. Listen to staff.** Need help? Open a ticket in the support channel.

Follow [Discord's rules](https://discord.com/guidelines) and [Roblox's rules](https://en.help.roblox.com/hc/articles/203313410) too.`;
const CREATOR_RULES = `**Who gets the role:** anyone who makes videos or streams of Lumex games. Press the button below to apply.

**What you get:**
🎥 The Content Creator role and the creator chat
📣 Your videos shared by us when they're about our games
🧪 Early looks at updates before anyone else

**The rules:**
**1.** Keep videos about our games honest and family friendly.
**2.** Don't leak anything from playtests or the creator chat until we post it.
**3.** Link the game in your description.
**4.** Mark sponsored videos as sponsored.
**5.** No clickbait that lies about what's in the game.

Break these and the role comes off.`;

function posts(c) {
  return {
    welcome: card('Welcome to lumex. studios', `We make Roblox games, and this is where our players hang out.\n\n📜 **Read the rules** in ${inCh(c, 'rules')}\n🎮 **Play our games** in ${inCh(c, 'games')}\n🔔 **Pick your pings** in ${inCh(c, 'roles')}\n🎫 **Need help?** Go to ${inCh(c, 'support')}`, { image: c.env.url + '/storage/v1/object/public/brand/banner.png', color: INK, rows: [row(url('Our Roblox group', GROUP_URL, '👥'))] }),
    rules: card('📜 Rules', RULES, { color: INK }),
    roles: card('🔔 Pick your pings', '📰 **Game news:** launches and updates\n🧪 **Playtester:** help test new stuff early\n🎁 **Giveaways:** when you can win things\n\nPress one to get it. Press it again to remove it.', { rows: [roleRow()] }),
    wrng: card('⚔️ Weapon RNG', 'Updates for our weapon RNG game show up here.', { rows: [row(btn('Game news pings', 'role:r_news', 2, '📰'))] }),
    test: card('🧪 Playtesting', 'Help us test new games and updates before anyone else.\n\nGet the **Playtester** role, and we\'ll ping you when a test starts.', { rows: [row(btn('Become a playtester', 'role:r_test', 1, '🧪'))] }),
    bugs: card('🐛 Bug reports', 'Found something broken? Press **Report a bug** on the game in ' + inCh(c, 'games') + ', or type **/bug**.', { color: RED }),
    ideas: card('💡 Ideas', 'Type **/suggest** to send an idea. Vote with 👍 and 👎.', { color: GOLD }),
    support: card('🎫 Need help?', 'Press the button to talk to staff in private. Use it for help, reports, partnerships and creator roles.', { rows: [row(btn('Open a ticket', 'ticket', 1, '🎫'))] }),
    partners: card('🤝 Partnerships', 'Want to partner with Lumex? Press **Partner** in ' + inCh(c, 'apps') + ' and fill in the form.\n\nOur partners show up here.'),
    crules: card('🎥 Content creators', CREATOR_RULES, { color: 0xff6f8f, rows: [row(btn('Apply', 'apply:creator', 1, '🎥'))] }),
    videos: card('🎬 Videos', 'Our content creators post their Lumex videos here. Want to post too? Read ' + inCh(c, 'crules') + '.', { color: 0xff6f8f }),
    general: card('💬 General', 'Talk about anything here. Keep it friendly and follow ' + inCh(c, 'rules') + '.'),
    media: card('📸 Media', 'Share screenshots, clips and fan art. Keep it clean.'),
    cmds: card('🤖 Commands', 'Use the bot here so other chats stay clean.\n\n**/games** our games\n**/bug** report a bug\n**/suggest** send an idea\n**/roles** pick your pings\n**/help** everything else'),
    ann: card('📢 Announcements', 'Big news about Lumex Studios goes here. Get the **Game news** role to be pinged.', { rows: [row(btn('Game news pings', 'role:r_news', 2, '📰'))] }),
    gw: card('🎁 Giveaways', 'Giveaways show up here. Press the button on one to enter.', { rows: [row(btn('Giveaway pings', 'role:r_gw', 2, '🎁'))] }),
    polls: card('📊 Polls', 'Vote on what we make next. New polls show up here.'),
    apps: card('📝 Applications', 'Want to join the team? Press a button and fill in the form. A private ticket opens with your answers, and staff will reply there.\n\n🛡️ **Staff:** help run the server\n🎥 **Content creator:** get the creator role and chat\n🤝 **Partner:** partner your server or group with us', { rows: [row(btn('Staff', 'apply:staff', 1, '🛡️'), btn('Content creator', 'apply:creator', 1, '🎥'), btn('Partner', 'apply:partner', 1, '🤝'))] }),
    cchat: card('🎥 Creator chat', 'Welcome, creators! Plan videos, ask for early looks and share ideas here. What you see here stays here until we post it.', { color: 0xff6f8f }),
    sann: card('📢 Staff announcements', 'Updates for the staff team go here. Only the owner posts.'),
    modlog: card('📋 Mod log', 'Every warning, timeout, kick and ban gets written here.'),
    staff: card('🛡️ Staff guide', `Type **/help** to see every command. **3 warnings** is an hour timeout, and **5** is a day. Everything gets written in ${inCh(c, 'modlog')}. Give creators their role with **/creator**.`),
  };
}


function overs(c, kind) {
  const v = P.VIEW | P.HISTORY | P.CONNECT, say = P.SEND | P.THREADSEND | P.SPEAK, me = { id: c.env.app, type: 1, allow: (v | P.SEND | P.EMBED | P.FILES | P.MESSAGES | P.CHANNELS).toString(), deny: '0' };
  const mod = { id: ch(c, 'mod'), type: 0, allow: (v | say | P.FILES | P.EMBED).toString(), deny: '0' }, all = c.g.id;
  if (kind === 'staff') return [{ id: all, type: 0, allow: '0', deny: P.VIEW.toString() }, mod, me];
  if (kind === 'staffread') return [{ id: all, type: 0, allow: '0', deny: P.VIEW.toString() }, { ...mod, allow: v.toString(), deny: say.toString() }, me];
  if (kind === 'creatorpost') return [{ id: all, type: 0, allow: v.toString(), deny: say.toString() }, { id: ch(c, 'creator'), type: 0, allow: (say | P.FILES | P.EMBED).toString(), deny: '0' }, mod, me];
  if (kind === 'creator') return [{ id: all, type: 0, allow: '0', deny: P.VIEW.toString() }, { id: ch(c, 'creator'), type: 0, allow: (v | say | P.FILES | P.EMBED).toString(), deny: '0' }, mod, me];
  if (kind === 'talk') return [{ id: all, type: 0, allow: v.toString(), deny: '0' }, me];
  return [{ id: all, type: 0, allow: v.toString(), deny: say.toString() }, mod, me];
}
export async function cSetup(c) {
  const gid = c.i.guild_id, g0 = await c.api('GET', '/guilds/' + gid);
  if (g0.owner_id !== c.user.id) throw new Oops('Only the server owner can do that.');
  const old = await c.get(KEY);
  if (old && old.id !== gid) throw new Oops("I'm already set up in another server.");
  c.g = { id: gid, ids: {}, posts: {}, gameMsgs: {}, ...old };
  const keep = () => c.set(KEY, c.g), skipped = [], made = [];
  const tryIt = async (what, fn) => { try { await fn(); } catch (e) { skipped.push(`${what}: ${cut(e.message.replace(/^.*?: /, ''), 120)}`); } };
  await c.edit(card('🔨 Setting up', 'Making roles and channels…')).catch(() => 0);
  const roles = await c.api('GET', `/guilds/${gid}/roles`);
  for (const [k, name, color, hoist, perms] of ROLES) {
    const r = roles.find(x => x.id === c.g.ids[k]) || roles.find(x => x.name === name && !x.managed) || (k === 'mod' && roles.find(x => !x.managed && /\b(mod|mods|moderator|staff)\b/i.test(x.name)));
    if (r) c.g.ids[k] = r.id; else { c.g.ids[k] = (await c.api('POST', `/guilds/${gid}/roles`, { name, color, hoist, permissions: perms.toString(), mentionable: false })).id; made.push(name); await keep(); }
  }
  await tryIt('Your owner role', () => c.api('PUT', `/guilds/${gid}/members/${c.user.id}/roles/${c.g.ids.owner}`));
  await tryIt('Bots role (turn on Server Members Intent)', () => tagBots(c));
  await tryIt('Role order', async () => {
    const now = await c.api('GET', `/guilds/${gid}/roles`), top = now.find(x => x.tags?.bot_id === c.env.app)?.position || ROLES.length + 1;
    await c.api('PATCH', `/guilds/${gid}/roles`, ROLES.map(([k], n) => ({ id: c.g.ids[k], position: Math.max(1, Math.min(top - 1, ROLES.length) - n) })));
  });
  const chans = await c.api('GET', `/guilds/${gid}/channels`), community = g0.features?.includes('COMMUNITY');
  for (const [k, name, list] of LAYOUT) {
    const cat = chans.find(x => x.id === c.g.ids[k]) || chans.find(x => x.type === 4 && norm(x.name) === norm(name)) || await c.api('POST', `/guilds/${gid}/channels`, { name, type: 4, permission_overwrites: overs(c, catKind(list) || 'talk') });
    if (!chans.includes(cat)) made.push(name);
    c.g.ids[k] = cat.id;
    for (const [ck, cn, kind, type = 0] of list) {
      const x = chans.find(y => y.id === c.g.ids[ck]) || chans.find(y => y.type !== 4 && norm(y.name) === norm(cn));
      if (x) { c.g.ids[ck] = x.id; continue; }
      c.g.ids[ck] = (await c.api('POST', `/guilds/${gid}/channels`, { name: cn, type: type === 5 && !community ? 0 : type, parent_id: cat.id, permission_overwrites: overs(c, kind) })).id;
      made.push(type === 2 ? '🔊' + cn : '#' + cn); await keep();
    }
  }
  if (community) await tryIt('Community channels', () => c.api('PATCH', '/guilds/' + gid, { rules_channel_id: ch(c, 'rules'), public_updates_channel_id: ch(c, 'sann'), system_channel_id: ch(c, 'general'), system_channel_flags: 1 | 4 | 8 }));
  else await tryIt('Join messages', () => c.api('PATCH', '/guilds/' + gid, { system_channel_id: ch(c, 'general'), system_channel_flags: 1 | 4 | 8 }));
  await tryIt('AFK', () => c.api('PATCH', '/guilds/' + gid, { verification_level: Math.max(g0.verification_level || 0, 1), default_message_notifications: 1, explicit_content_filter: 2 }));
  await keep();
  await c.edit(card('🔨 Setting up', 'Loading your games from Roblox…')).catch(() => 0);
  await tryIt('Games', () => refresh(c));
  const put = (k, m) => tryIt('Message in ' + k, async () => {
    const id = ch(c, k);
    if (c.g.posts[k]) try { await c.api('PATCH', `/channels/${id}/messages/${c.g.posts[k]}`, m); return; } catch (e) { if (e.status !== 404) throw e; }
    c.g.posts[k] = (await c.api('POST', `/channels/${id}/messages`, m)).id; await keep();
  });
  for (const [k, m] of Object.entries(posts(c))) await put(k, m);
  await tryIt('Invite link', async () => { if (!c.g.invite) { const sys = g0.rules_channel_id || g0.system_channel_id || ch(c, 'games'); c.g.invite = 'https://discord.gg/' + (await c.api('POST', `/channels/${sys}/invites`, { max_age: 0, max_uses: 0, unique: false })).code; } });
  await keep();
  const n = ((await c.get('lxgames'))?.list || []).length;
  return card('🎉 Ready!', `${made.length ? `**Made:** ${made.join(', ')}\n\n` : ''}**Games:** found ${n} in ${inCh(c, 'games')}. Add others with **/addgame**, and show off a new one with **/newgame**.\n\nType **/help** to see everything.${skipped.length ? `\n\n**I couldn't do these:**\n${skipped.map(x => '• ' + x).join('\n')}\n\nType **/setup** again to retry.` : ''}`);
}

// ---- every 5 minutes ----

export async function boot(c) {
  const me = await c.api('GET', '/applications/@me');
  if (me.id !== c.env.app) throw new Error('wrong app');
  await c.set('app_owner', me.team ? me.team.owner_user_id : me.owner.id);
  await c.api('PUT', `/applications/${c.env.app}/commands`, commandList());
  await c.api('PATCH', '/applications/@me', { interactions_endpoint_url: c.env.url + '/functions/v1/discord', description: 'The bot for Lumex Studios. Games, playtests, bug reports, giveaways and moderation.' });
  let logo = null;
  if (await c.get('lxassets') !== 1 || await c.get('lxicon') !== 1) {
    const get = async n => { const r = await c.f(IMG + n); if (!r.ok) throw new Error('image ' + n + ' ' + r.status); return new Uint8Array(await r.arrayBuffer()); };
    const pics = { 'lumex.png': await get('logo.png'), 'banner.png': await get('banner.png') };
    for (const [n, b] of Object.entries(pics)) {
      const r = await c.f(`${c.env.url}/storage/v1/object/brand/${n}`, { method: 'POST', headers: { authorization: 'Bearer ' + c.env.key, apikey: c.env.key, 'content-type': 'image/png', 'x-upsert': 'true' }, body: b });
      if (!r.ok) throw new Error('upload ' + n + ' ' + r.status);
    }
    await c.set('lxassets', 1);
    let t = ''; for (const x of pics['lumex.png']) t += String.fromCharCode(x); logo = 'data:image/png;base64,' + btoa(t);
  }
  if (await c.get('lxicon') !== 1) {
    const pic = logo;
    await c.api('PATCH', '/applications/@me', { icon: pic });
    await c.api('PATCH', '/users/@me', { avatar: pic, username: 'lumex' }).catch(() => c.api('PATCH', '/users/@me', { avatar: pic }));
    await c.set('lxicon', 1);
  }
}

const welcome = (c, m) => card('👋 Welcome to lumex. studios!', `Hey <@${m.user.id}>, glad you're here! You're member **#${c.count}**.\n\n📜 Read the rules in ${inCh(c, 'rules')}\n🎮 Play our games in ${inCh(c, 'games')}\n🔔 Pick your pings in ${inCh(c, 'roles')}\n💬 Say hi in ${inCh(c, 'general')}`, { content: `<@${m.user.id}>`, mentions: { users: [m.user.id] }, thumb: m.user.avatar ? `https://cdn.discordapp.com/avatars/${m.user.id}/${m.user.avatar}.png` : LOGO_URL, color: BLUE });
async function scanMembers(c, s) {
  const r = ch(c, 'bots'), since = s.joinedAt || new Date().toISOString(), all = [];
  let after = '0';
  for (let n = 0; n < 20; n++) {
    const list = await c.api('GET', `/guilds/${c.g.id}/members?limit=1000&after=${after}`);
    if (!Array.isArray(list)) return;
    all.push(...list);
    if (list.length < 1000) break; after = list.at(-1).user.id;
  }
  for (const m of all) if (r && m.user?.bot && !m.roles.includes(r)) await c.api('PUT', `/guilds/${c.g.id}/members/${m.user.id}/roles/${r}`).catch(() => 0);
  const fresh = all.filter(m => !m.user?.bot && m.joined_at > since).sort((a, b) => a.joined_at < b.joined_at ? -1 : 1);
  c.count = all.filter(m => !m.user?.bot).length - fresh.length;
  for (const m of fresh.slice(-10)) { c.count++; if (ch(c, 'welcome')) await c.api('POST', `/channels/${ch(c, 'welcome')}/messages`, welcome(c, m)).catch(() => 0); }
  s.joinedAt = all.reduce((a, m) => m.joined_at > a ? m.joined_at : a, since);
}
const tagBots = c => scanMembers(c, {});
export async function tick(c) {
  LOGO_URL ||= c.env.url + '/storage/v1/object/public/brand/lumex.png';
  const ver = JSON.stringify(commandList()).length + ':' + c.env.version;
  if (await c.get('lxboot') !== ver) { await boot(c); await c.set('lxboot', ver); }
  const job = await c.get('lxsetup');
  if (job?.guild) {
    await c.set('lxsetup', null);
    const g = await c.api('GET', '/guilds/' + job.guild);
    const out = await cSetup({ ...c, i: { guild_id: job.guild }, user: { id: g.owner_id }, edit: async () => 0 }).catch(e => ({ embeds: [{ description: 'Failed: ' + e.message }] }));
    await c.set('lxsetupresult', { at: new Date().toISOString(), text: out.embeds?.[0]?.description || '' });
  }
  c.g = await c.get(KEY); if (!c.g?.ids?.games) return;
  const s = await c.get(TICKKEY) || {}, ok = async (what, fn) => { try { await fn(); } catch (e) { await c.set('lxerror', { at: new Date().toISOString(), e: what + ': ' + String(e.message).slice(0, 400) }); } };
  await ok('giveaways', async () => { for (const g of await c.rest('GET', `giveaways?select=*&done=is.false&ends=lt.${encodeURIComponent(new Date().toISOString())}&limit=5`)) await endGive(c, g); });
  await ok('playtests', async () => {
    for (const t of await c.rest('GET', `playtests?select=*&started=is.false&at=lt.${encodeURIComponent(new Date().toISOString())}&limit=5`)) {
      const mine = await c.rest('PATCH', `playtests?id=eq.${t.id}&started=is.false`, { started: true }, 'return=representation'); if (!mine?.length) continue;
      const who = (await c.rest('GET', 'playtest_signups?select=discord_id&playtest=eq.' + t.id)).map(x => x.discord_id);
      for (let n = 0; n < Math.max(1, who.length); n += 80) await c.api('POST', `/channels/${t.channel}/messages`, { content: (n ? '' : `🧪 **The ${esc(t.name)} playtest is starting!** `) + who.slice(n, n + 80).map(x => `<@${x}>`).join(' '), allowed_mentions: { users: who.slice(n, n + 80) }, components: n ? undefined : [row(url('Play now', `https://www.roblox.com/games/${t.place}`, '▶️'))] });
      if (t.message) await c.api('PATCH', `/channels/${t.channel}/messages/${t.message}`, ptCard({ ...t, started: true }, who.length)).catch(() => 0);
    }
  });
  await ok('members (turn on Server Members Intent)', () => scanMembers(c, s));
  await ok('games', async () => {
    if (Date.now() - (s.gamesAt || 0) < 55 * 6e4) return;
    s.gamesAt = Date.now(); await refresh(c);
  });
  await c.set(TICKKEY, s);
}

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

async function target(c) {
  const id = c.o.member, r = c.i.data.resolved, m = r?.members?.[id];
  if (id === c.user.id) throw new Oops("You can't do that to yourself.");
  if (id === c.env.app || id === c.g.owner || m && (m.roles.includes(ch(c, 'mod')) || (BigInt(m.permissions || 0) & (bit(3) | P.MODERATE | P.BAN)) !== 0n)) throw new Oops("You can't do that to staff.");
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
// locking remembers how the channel was set, so unlocking puts it back exactly
async function setLock(c, id, on) {
  const x = await c.api('GET', '/channels/' + id), m = c.g.id, o = x.permission_overwrites.find(p => p.id === m);
  c.g.locks ||= {};
  if (on) {
    if (c.g.locks[id]) return false;
    c.g.locks[id] = o ? { allow: o.allow, deny: o.deny } : 'none';
    await c.set(KEY, c.g);
    await c.api('PUT', `/channels/${id}/permissions/${m}`, { type: 0, allow: (BigInt(o?.allow || 0) & ~(P.SEND | P.THREADSEND)).toString(), deny: (BigInt(o?.deny || 0) | P.SEND | P.THREADSEND).toString() }, 'lock');
  } else {
    const was = c.g.locks[id];
    if (!was) return false;
    if (was === 'none') await c.api('DELETE', `/channels/${id}/permissions/${m}`, undefined, 'unlock'); else await c.api('PUT', `/channels/${id}/permissions/${m}`, { type: 0, ...was }, 'unlock');
    delete c.g.locks[id];
    await c.set(KEY, c.g);
  }
  return true;
}
async function cLock(c, on) {
  if (!await setLock(c, c.i.channel_id, on)) throw new Oops(on ? "It's already locked." : "I didn't lock this one.");
  await log(c, `${on ? '🔒' : '🔓'} <@${c.user.id}> ${on ? 'locked' : 'unlocked'} <#${c.i.channel_id}>`);
  return card(null, on ? '🔒 This channel is locked.' : '🔓 This channel is open again.', { color: on ? RED : BLUE });
}
async function cNick(c) { const t = await target(c); await c.api('PATCH', `/guilds/${c.g.id}/members/${t.id}`, { nick: c.o.name || null }, c.user.username); await log(c, `✏️ <@${c.user.id}> changed ${t.tag}'s nickname`); return card(null, `Changed ${t.tag}'s nickname.`); }
async function cInfo(c) {
  const id = c.o.member, m = c.i.data.resolved?.members?.[id], w = await c.rest('GET', 'discord_warns?select=id&discord_id=eq.' + id);
  const made = Number((BigInt(id) >> 22n) + 1420070400000n) / 1000 | 0;
  return card('About ' + (c.i.data.resolved?.users?.[id]?.username || id), `<@${id}>`, { color: BLUE, fields: [{ name: 'Discord made', value: `<t:${made}:R>`, inline: true }, { name: 'Joined', value: m ? `<t:${Math.floor(Date.parse(m.joined_at) / 1000)}:R>` : 'Not here', inline: true }, { name: 'Warnings', value: String(w.length), inline: true }, { name: 'ID', value: id, inline: true }] });
}
async function cPoll(c) {
  const a = c.o.answers.split(',').map(x => x.trim()).filter(Boolean).slice(0, 10);
  if (a.length < 2) throw new Oops('Give at least 2 answers, split by commas.');
  await c.api('POST', `/channels/${ch(c, 'polls')}/messages`, { poll: { question: { text: cut(c.o.question, 300) }, answers: a.map(t => ({ poll_media: { text: cut(t, 55) } })), duration: c.o.hours || 24, allow_multiselect: false }, ...quiet });
  return card(null, `📊 Your poll is in ${inCh(c, 'polls')}.`);
}

// ---- owner commands ----
async function cGive(c) {
  const ends = new Date(Date.now() + c.o.minutes * 6e4), w = c.o.winners || 1;
  const [g] = await c.rest('POST', 'giveaways', { channel: ch(c, 'gw'), prize: c.o.prize, winners: w, ends: ends.toISOString() }, 'return=representation');
  const r = ch(c, 'r_gw'), m = await c.api('POST', `/channels/${ch(c, 'gw')}/messages`, card(`🎁 Giveaway: ${cut(c.o.prize, 200)}`, `👑 ${w} ${w === 1 ? 'winner' : 'winners'}
⏰ Ends <t:${Math.floor(ends / 1000)}:R>

Press **Enter** to join.`, { color: BLUE, content: `<@&${r}>`, mentions: { roles: [r] }, rows: [row(btn('Enter', 'gw:' + g.id, 3, '🎉'))] }));
  await c.rest('PATCH', 'giveaways?id=eq.' + g.id, { message: m.id });
  return card(null, `🎁 Your giveaway is in ${inCh(c, 'gw')}.`);
}
async function enter(c, id) {
  if (!/^\d+$/.test(id)) throw new Oops('That giveaway is gone.');
  const [g] = await c.rest('GET', `giveaways?select=*&id=eq.${id}`);
  if (!g || g.done || Date.parse(g.ends) < Date.now()) throw new Oops('That giveaway is over.');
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
    win.push(id);
  }
  const t = win.map(x => `<@${x}>`).join(', ');
  await c.api('POST', `/channels/${g.channel}/messages`, card(`🎁 ${g.prize}`, win.length ? `🎉 ${t} won! Staff will get in touch with your prize.` : 'Nobody entered this time.', { color: BLUE, content: t || undefined, mentions: { users: win } }));
  if (g.message) await c.api('PATCH', `/channels/${g.channel}/messages/${g.message}`, { components: [row({ ...btn('Ended', 'x', 2), disabled: true })] }).catch(() => 0);
}
async function cEndGive(c) { const [g] = await c.rest('GET', 'giveaways?select=*&done=is.false&order=id.desc&limit=1'); if (!g) throw new Oops('There are no giveaways right now.'); await endGive(c, g); return card(null, 'Ended it.'); }
async function cSay(c) { const id = c.o.channel || c.i.channel_id; await c.api('POST', `/channels/${id}/messages`, { content: cut(c.o.text, 1900), allowed_mentions: { parse: [] } }); await log(c, `💬 <@${c.user.id}> talked as the bot in <#${id}>`); return card(null, `Sent in <#${id}>.`); }

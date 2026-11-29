(function () {
  'use strict';

  var cfg = window.DESKBOARD || null;
  var params = new URLSearchParams(location.search);
  var $ = function (id) { return document.getElementById(id); };
  var state = null;
  var reachable = true;

  function el(tag, cls, text) {
    var n = document.createElement(tag);
    if (cls) n.className = cls;
    if (text !== undefined && text !== null) n.textContent = text;
    return n;
  }

  function api(path, body) {
    var opts = { headers: { 'X-Deskboard-Key': cfg.key }, cache: 'no-store' };
    if (body !== undefined) {
      opts.method = 'POST';
      opts.headers['Content-Type'] = 'application/json';
      opts.body = JSON.stringify(body);
    }
    return fetch(cfg.base + path, opts).then(function (r) {
      return r.json().then(function (j) {
        if (!r.ok) throw new Error(j.error || ('HTTP ' + r.status));
        return j;
      });
    });
  }

  function open(kind, extra) {
    if (!cfg) return;
    var body = { kind: kind };
    for (var k in (extra || {})) body[k] = extra[k];
    api('/api/open', body).catch(function (e) { showNotice(e.message); });
  }

  // ---- settings (Wallpaper Engine properties, or ?side=left&scale=120) ----

  function applySide(v) { document.body.classList.toggle('left', v === 'left'); }
  function applyScale(v) { var n = Number(v); if (n >= 50 && n <= 200) document.documentElement.style.setProperty('--scale', n / 100); }
  function applyGap(v) { var n = Number(v); if (n >= 0 && n <= 400) document.documentElement.style.setProperty('--bottom-gap', n + 'px'); }

  if (params.get('side')) applySide(params.get('side'));
  if (params.get('scale')) applyScale(params.get('scale'));
  if (params.get('gap')) applyGap(params.get('gap'));

  window.wallpaperPropertyListener = {
    applyUserProperties: function (p) {
      if (p.schemecolor) {
        var c = String(p.schemecolor.value).split(' ').map(function (x) { return Math.round(Number(x) * 255); });
        if (c.length === 3 && c.every(function (x) { return x >= 0 && x <= 255; })) {
          document.documentElement.style.setProperty('--bg', 'rgb(' + c.join(',') + ')');
        }
      }
      if (p.side) applySide(p.side.value);
      if (p.scale) applyScale(p.scale.value);
      if (p.bottomgap) applyGap(p.bottomgap.value);
    }
  };

  // ---- clock ----

  function tick() {
    var now = new Date();
    $('time').textContent = now.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });
    $('date').textContent = now.toLocaleDateString([], { weekday: 'long', month: 'long', day: 'numeric' });
  }

  // ---- formatting ----

  function ymd(d) {
    return d.getFullYear() + '-' + String(d.getMonth() + 1).padStart(2, '0') + '-' + String(d.getDate()).padStart(2, '0');
  }

  function clock(iso) {
    return new Date(iso).toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' });
  }

  function ago(iso) {
    var mins = Math.max(0, Math.round((Date.now() - new Date(iso).getTime()) / 60000));
    if (mins < 1) return 'now';
    if (mins < 60) return mins + 'm';
    if (mins < 60 * 24) return Math.round(mins / 60) + 'h';
    if (mins < 60 * 24 * 7) return Math.round(mins / 1440) + 'd';
    return new Date(iso).toLocaleDateString([], { month: 'short', day: 'numeric' });
  }

  function dayName(date, offset) {
    if (offset === 0) return 'Today';
    if (offset === 1) return 'Tomorrow';
    return date.toLocaleDateString([], { weekday: 'long' });
  }

  // ---- rendering ----

  function showNotice(text, onClick) {
    var n = $('notice');
    n.hidden = !text;
    n.textContent = text || '';
    n.onclick = onClick || null;
    n.style.cursor = onClick ? 'pointer' : 'default';
  }

  function eventRow(ev, now) {
    var row = el('button', 'row' + (ev.assignment ? ' assignment' : ''));
    row.type = 'button';
    var end = new Date(ev.end).getTime();
    if (!ev.allDay && !ev.assignment && end < now.getTime()) row.classList.add('past');

    var bar = el('span', 'bar');
    if (/^#[0-9a-f]{6}$/i.test(ev.color || '')) bar.style.background = ev.color;
    row.appendChild(bar);

    var when;
    if (ev.allDay) when = ev.assignment ? 'Due today' : 'All day';
    else if (ev.assignment) when = 'Due ' + clock(ev.start);
    else when = clock(ev.start);
    if (ev.allDay && ev.assignment && ev.date !== ymd(now)) when = 'Due';
    row.appendChild(el('span', 'when', when));

    var what = el('span', 'what');
    what.appendChild(el('div', 'title', ev.title));
    var sub = [ev.calendar, ev.location].filter(Boolean).join(' · ');
    if (sub) what.appendChild(el('div', 'sub', sub));
    row.appendChild(what);

    if (ev.assignment) row.appendChild(el('span', 'tag', 'DUE'));
    row.addEventListener('click', function () { open('day', { date: ev.date }); });
    return row;
  }

  function renderAgenda(s) {
    var days = $('days');
    days.textContent = '';
    var now = new Date();
    var byDate = {};
    (s.events || []).forEach(function (ev) { (byDate[ev.date] = byDate[ev.date] || []).push(ev); });

    var due = (s.events || []).filter(function (ev) {
      return ev.assignment && (ev.allDay || new Date(ev.start).getTime() >= now.getTime());
    }).length;
    var pill = $('due-count');
    pill.hidden = due === 0;
    pill.className = 'pill due';
    pill.textContent = due + ' due in the next ' + ((s.daysAhead || 7) + 1) + ' days';

    for (var i = 0; i <= (s.daysAhead || 7); i++) {
      var d = new Date(now.getFullYear(), now.getMonth(), now.getDate() + i);
      var list = byDate[ymd(d)] || [];
      if (i > 0 && list.length === 0) continue;
      var box = el('div', 'day' + (i === 0 ? ' today' : ''));
      var name = el('div', 'day-name', dayName(d, i));
      name.appendChild(el('small', null, d.toLocaleDateString([], { month: 'short', day: 'numeric' })));
      box.appendChild(name);
      if (list.length === 0) box.appendChild(el('div', 'empty', 'Nothing on the calendar today.'));
      list.forEach(function (ev) { box.appendChild(eventRow(ev, now)); });
      days.appendChild(box);
    }
    trim(days);
  }

  // Drop whole days that do not fit, so a row is never cut in half.
  function trim(container) {
    while (container.children.length > 1 && container.scrollHeight > container.clientHeight + 1) {
      container.removeChild(container.lastElementChild);
    }
    var last = container.lastElementChild;
    while (last && last.children.length > 2 && container.scrollHeight > container.clientHeight + 1) {
      last.removeChild(last.lastElementChild);
    }
  }

  function renderMail(s) {
    var root = $('mail');
    root.textContent = '';
    (s.mail || []).forEach(function (acc) {
      var box = el('div', 'account');
      var h = el('h2');
      var title = el('button', 'heading', acc.label);
      title.type = 'button';
      title.addEventListener('click', function () { open('account', { id: acc.accountId }); });
      h.appendChild(title);
      if (acc.unread > 0) h.appendChild(el('span', 'pill', acc.unread + ' unread'));
      if (acc.label !== acc.address) h.appendChild(el('span', 'address', acc.address));
      box.appendChild(h);

      if (!acc.items || acc.items.length === 0) box.appendChild(el('div', 'empty', 'Inbox is empty.'));
      (acc.items || []).forEach(function (m) {
        var row = el('button', 'row mail-row' + (m.unread ? ' unread' : ''));
        row.type = 'button';
        var head = el('div', 'mail-head');
        head.appendChild(el('span', 'from', m.from || '(unknown sender)'));
        head.appendChild(el('span', 'ago', ago(m.receivedAt)));
        row.appendChild(head);
        row.appendChild(el('div', 'subject', m.subject));
        if (m.preview) row.appendChild(el('div', 'preview', m.preview));
        row.addEventListener('click', function () { open('thread', { id: m.threadId }); });
        box.appendChild(row);
      });
      root.appendChild(box);
    });
  }

  function renderStatus(s) {
    var text = '';
    if (s.demo) text = 'Sample data. ';
    if (s.updatedAt) {
      var a = ago(s.updatedAt);
      text += a === 'now' ? 'Synced just now' : 'Synced ' + a + ' ago';
    }
    $('updated').textContent = text;

    if (!reachable) showNotice('Deskboard helper is not running. Start deskboard.exe.');
    else if (!s.configured) showNotice('Click here to connect Deskboard to plMail.', function () { open('setup'); });
    else if (s.error) showNotice(s.error);
    else showNotice('');
  }

  function render() {
    if (!state) return;
    renderAgenda(state);
    renderMail(state);
    renderStatus(state);
  }

  function load() {
    return api('/api/state').then(function (s) {
      reachable = true;
      state = s;
      render();
    }).catch(function () {
      reachable = false;
      if (state) renderStatus(state);
      else showNotice('Deskboard helper is not running. Start deskboard.exe.');
    });
  }

  // ---- start ----

  tick();
  setInterval(tick, 5000);

  if (!cfg) {
    showNotice('Deskboard is not linked to its helper yet. Run deskboard.exe once, then import this folder into Wallpaper Engine again.');
    return;
  }

  $('add-event').addEventListener('click', function () { open('quickadd'); });
  $('add-mail').addEventListener('click', function () { open('compose'); });
  $('open-calendar').addEventListener('click', function () { open('calendar'); });
  $('refresh').addEventListener('click', function () {
    $('updated').textContent = 'Syncing…';
    api('/api/refresh', {}).then(function () { setTimeout(load, 2500); }).catch(function () {});
  });

  load();
  setInterval(load, 15000);
  setInterval(render, 60000);
  window.addEventListener('resize', render);
})();

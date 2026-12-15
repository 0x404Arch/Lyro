(function () {
  var out = document.getElementById('out'), inp = document.getElementById('in'), sh = document.getElementById('sh'), tui = document.getElementById('tui'), screen = document.getElementById('screen');
  var pb = document.getElementById('pb'), pf = document.getElementById('pf');
  var LY = [[2, "Neon on the wet street, I'm typing in the dark"], [7, "One link in my clipboard, one small spark"], [12, "Resolve it, resolve it, let the metadata flow"], [17, "Find the words I've been missing, let the verses show"], [null, ""], [24, "Scroll me through the chorus, line by line"], [29, "Every key a heartbeat, every prompt a sign"], [34, "I don't need a window, I don't need a screen"], [39, "Just a cursor and a melody in green"], [null, ""], [46, "Midnight terminal, keep the lights low"], [51, "Midnight terminal, let the verses glow"], [56, "Pipe it through the night and I'll follow where you go"], [61, "Midnight terminal, midnight terminal"], [null, ""], [70, "Press q when the last line fades"], [75, "Leave the cursor blinking where the music played"]];
  var DUR = 200, pos = 0, playing = false, tuiOn = false, hold = 0, hist = [], hi = 0, lines = [];
  function el(h, c) { var d = document.createElement('div'); d.className = 'ln ' + (c || ''); d.innerHTML = h; out.appendChild(d); sh.scrollTop = sh.scrollHeight; return d }
  function esc(s) { return s.replace(/[&<>]/g, function (c) { return { '&': '&amp;', '<': '&lt;', '>': '&gt;' }[c] }) }
  function banner() { el('<span class="k">Lyro demo shell</span> <span class="m">— a preview of the CLI</span>'); el('<span class="m">Type</span> lyro <span class="m">to open the interactive player, or</span> help <span class="m">for commands.</span>'); el('') }
  function help() { el('<span class="k">lyro</span>            open the interactive player'); el('<span class="k">lyro "&lt;url&gt;"</span>    resolve metadata for a YouTube / YouTube Music link'); el('<span class="k">lyro --version</span> print the version'); el('<span class="k">clear</span>           clear the screen') }
  function run(raw) {
    var cmd = raw.trim(); el('<span class="k">~ $</span> ' + esc(raw));
    if (!cmd) return; hist.push(cmd); hi = hist.length;
    if (cmd === 'clear') { out.innerHTML = ''; return }
    if (cmd === 'help' || cmd === 'lyro --help' || cmd === 'lyro -h') { help(); return }
    if (cmd === 'lyro --version') { el('lyro v0.1.0'); return }
    if (cmd === 'lyro') { openTui(); return }
    var m = cmd.match(/^lyro\s+["']?([^"'\s]+)["']?$/);
    if (m) {
      var u = m[1], id = (u.match(/[?&]v=([\w-]{6,})/) || u.match(/youtu\.be\/([\w-]{6,})/) || [])[1];
      if (!/youtu/.test(u) || !id) { el('error: not a YouTube or YouTube Music URL', 'er'); return }
      var w = el('Resolving from YouTube…', 'm');
      setTimeout(function () { w.remove(); el('Title: Midnight Terminal (Official Audio)'); el('Channel: The Pipe Dreams'); el('Duration: 3:20'); el('Video ID: ' + esc(id)); el('<span class="m">Lyrics lookup and the player are coming next. Run</span> lyro <span class="m">for a preview.</span>') }, 700); return
    }
    el('lyro-shell: command not found: ' + esc(cmd.split(' ')[0]) + '. Try <span class="k">help</span>.', 'er')
  }
  function fmt(s) { s = Math.floor(s); return String(Math.floor(s / 60)).padStart(2, '0') + ':' + String(s % 60).padStart(2, '0') }
  var lb = document.getElementById('lb');
  LY.forEach(function (l) { var p = document.createElement('p'); p.textContent = l[1]; if (l[0] === null) p.className = 'sp'; lb.appendChild(p); lines.push(p) });
  var eq = document.getElementById('eq'); for (var i = 0; i < 12; i++) { var s = document.createElement('s'); s.style.animationDelay = (-Math.random()).toFixed(2) + 's'; s.style.animationDuration = (.5 + Math.random() * .8).toFixed(2) + 's'; eq.appendChild(s) }
  function render() {
    pf.style.width = (pos / DUR * 100) + '%'; document.getElementById('cur').textContent = fmt(pos);
    pb.setAttribute('aria-valuenow', String(Math.round(pos)));
    pb.setAttribute('aria-valuetext', fmt(pos));
    var a = -1; LY.forEach(function (l, i) { if (l[0] !== null && l[0] <= pos) a = i });
    lines.forEach(function (p, i) { p.classList.toggle('on', i === a) });
    if (a >= 0 && Date.now() > hold) { var p = lines[a]; lb.scrollTo({ top: p.offsetTop - lb.clientHeight / 2 + p.offsetHeight / 2, behavior: 'smooth' }) }
    document.getElementById('pp').textContent = playing ? '⏸' : '▶';
    document.getElementById('stt').textContent = playing ? '● Playing' : '❚❚ Paused';
    tui.classList.toggle('paused', !playing)
  }
  setInterval(function () { if (tuiOn && playing) { pos += .25; if (pos >= DUR) pos = 0; render() } }, 250);
  function toast(t) { var e = document.getElementById('toast'); e.textContent = t; e.classList.add('on'); clearTimeout(toast.t); toast.t = setTimeout(function () { e.classList.remove('on') }, 1600) }
  function openTui() { tuiOn = true; playing = true; pos = 0; tui.classList.add('on'); screen.classList.add('player-open'); lb.scrollTop = 0; render(); inp.blur() }
  function closeTui() { tuiOn = false; playing = false; tui.classList.remove('on'); screen.classList.remove('player-open'); el('lyro exited.', 'm'); inp.focus({ preventScroll: true }) }
  function act(k) {
    if (k === 'pp') playing = !playing;
    else if (k === 'prev') pos = 0;
    else if (k === 'next') { pos = 0; toast('Demo has one track') }
    else if (k === 'left') pos = Math.max(0, pos - 10);
    else if (k === 'right') pos = Math.min(DUR - 1, pos + 10);
    else if (k === 'up' || k === 'down') { hold = Date.now() + 4000; lb.scrollBy({ top: (k === 'up' ? -1 : 1) * 48, behavior: 'smooth' }) }
    else if (k === 'copy') { var t = LY.map(function (l) { return l[1] }).join('\n'); try { navigator.clipboard.writeText(t).then(function () { toast('Lyrics copied') }, function () { toast('Copy blocked by browser') }) } catch (e) { toast('Copy blocked by browser') } }
    else if (k === 'quit') { closeTui(); return }
    render()
  }
  var seeking = false;
  function seekFromPointer(e) {
    var r = pb.getBoundingClientRect();
    var x = e.clientX;
    pos = Math.max(0, Math.min(DUR, (x - r.left) / r.width * DUR));
    render()
  }
  pb.addEventListener('pointerdown', function (e) {
    if (e.button !== 0) return;
    seeking = true;
    pb.setPointerCapture(e.pointerId);
    seekFromPointer(e);
  });
  pb.addEventListener('pointermove', function (e) {
    if (seeking) seekFromPointer(e);
  });
  pb.addEventListener('pointerup', function () { seeking = false });
  pb.addEventListener('pointercancel', function () { seeking = false });
  window.addEventListener('keydown', function (e) {
    if (!tuiOn) return;
    var map = { ' ': 'pp', 'ArrowLeft': 'left', 'ArrowRight': 'right', 'ArrowUp': 'up', 'ArrowDown': 'down', c: 'copy', q: 'quit', Escape: 'quit' };
    var k = map[e.key]; if (!k || e.metaKey || e.ctrlKey) return;
    e.preventDefault(); act(k)
  });
  tui.addEventListener('click', function (e) { var b = e.target.closest('[data-k]'); if (b) act(b.dataset.k) });
  inp.addEventListener('keydown', function (e) {
    if (e.key === 'Enter') { var v = inp.value; inp.value = ''; run(v) }
    else if (e.key === 'ArrowUp' && hist.length) { e.preventDefault(); hi = Math.max(0, hi - 1); inp.value = hist[hi] }
    else if (e.key === 'ArrowDown' && hist.length) { e.preventDefault(); hi = Math.min(hist.length, hi + 1); inp.value = hist[hi] || '' }
  });
  sh.addEventListener('click', function (e) { var b = e.target.closest('[data-c]'); if (b) { run(b.dataset.c) } else if (!tuiOn) { inp.focus({ preventScroll: true }) } });
  document.getElementById('copy').addEventListener('click', function () {
    var b = this, t = 'go build ./cmd/lyro\n./lyro "https://music.youtube.com/watch?v=…"';
    try { navigator.clipboard.writeText(t).then(function () { b.textContent = 'Copied' }, function () { b.textContent = 'Blocked' }) } catch (e) { b.textContent = 'Blocked' }
    setTimeout(function () { b.textContent = 'Copy' }, 1500)
  });
  banner();
})();

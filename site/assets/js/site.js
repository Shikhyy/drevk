// DREVK site — progressive enhancement only.
// Copy-to-clipboard for command blocks and subtle scroll reveals.
// Everything is gated behind prefers-reduced-motion and feature checks.
(function () {
  'use strict';

  var reduceMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches;

  // Copy buttons on .term blocks: copies the text content of <pre>.
  document.querySelectorAll('.term').forEach(function (term) {
    var pre = term.querySelector('pre');
    if (!pre) return;
    var btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'copy-btn';
    btn.textContent = 'COPY';
    btn.setAttribute('aria-label', 'Copy command to clipboard');
    btn.addEventListener('click', function () {
      var text = pre.textContent.replace(/\n$/, '');
      function done(ok) {
        btn.textContent = ok ? 'COPIED' : 'COPY';
        btn.classList.toggle('ok', ok);
        setTimeout(function () {
          btn.textContent = 'COPY';
          btn.classList.remove('ok');
        }, 1600);
      }
      if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(text).then(function () { done(true); }, function () { done(false); });
      } else {
        var ta = document.createElement('textarea');
        ta.value = text;
        ta.style.position = 'fixed';
        ta.style.opacity = '0';
        document.body.appendChild(ta);
        ta.select();
        try { done(document.execCommand('copy')); } catch (e) { done(false); }
        document.body.removeChild(ta);
      }
    });
    var bar = term.querySelector('.bar');
    if (bar) bar.appendChild(btn); else term.insertBefore(btn, pre);
  });

  // Scroll reveals — skipped entirely under reduced motion.
  if (!reduceMotion && 'IntersectionObserver' in window) {
    var io = new IntersectionObserver(function (entries) {
      entries.forEach(function (en) {
        if (en.isIntersecting) {
          en.target.classList.add('in');
          io.unobserve(en.target);
        }
      });
    }, { threshold: 0.12, rootMargin: '0px 0px -40px 0px' });
    document.querySelectorAll('.rv').forEach(function (el) { io.observe(el); });
  } else {
    document.querySelectorAll('.rv').forEach(function (el) { el.classList.add('in'); });
  }
})();

// Renders intro.html to synodock-intro.mp4. Author: Ryan Tenney
//
//   npm i playwright-core        (anywhere on NODE_PATH; uses an installed Chrome/Chromium)
//   CHROME=/path/to/chrome node render.cjs [outdir-for-frames]
//
// Frames are captured one at a time by calling window.seek(t), so the result is
// exact whatever the machine's speed. Needs ffmpeg on PATH.
const { chromium } = require('playwright-core');
const { execFileSync } = require('child_process');
const fs = require('fs');
const path = require('path');

const FPS = 30, W = 1920, H = 1080, WORKERS = 4;
const frames = path.resolve(process.argv[2] || path.join(__dirname, 'frames'));
const out = path.join(__dirname, 'synodock-intro.mp4');
const only = process.env.FRAMES ? process.env.FRAMES.split(',').map(Number) : null; // seconds, for stills

(async () => {
  fs.mkdirSync(frames, { recursive: true });
  const browser = await chromium.launch({
    executablePath: process.env.CHROME || '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
  });
  const url = 'file://' + path.join(__dirname, 'intro.html') + '?capture';
  const open = async () => {
    const page = await browser.newPage({ viewport: { width: W, height: H }, deviceScaleFactor: 1 });
    await page.goto(url);
    await page.evaluate(() => document.fonts.ready);
    return page;
  };
  if (only) {
    const page = await open();
    for (const t of only) {
      await page.evaluate(t => window.seek(t), t);
      await page.screenshot({ path: path.join(frames, `still-${t.toFixed(2).padStart(6, '0')}.png`) });
    }
    await browser.close();
    return;
  }
  const first = await open();
  const total = Math.round((await first.evaluate(() => window.DURATION)) * FPS);
  let next = 0;
  const work = async page => {
    for (let i = next++; i < total; i = next++) {
      await page.evaluate(t => window.seek(t), i / FPS);
      await page.screenshot({ path: path.join(frames, `f${String(i).padStart(5, '0')}.png`) });
    }
  };
  const pages = [first];
  while (pages.length < WORKERS) pages.push(await open());
  await Promise.all(pages.map(work));
  await browser.close();
  execFileSync('ffmpeg', ['-y', '-loglevel', 'error', '-framerate', String(FPS), '-i', path.join(frames, 'f%05d.png'),
    '-c:v', 'libx264', '-preset', 'slow', '-crf', '16', '-pix_fmt', 'yuv420p', '-movflags', '+faststart',
    '-metadata', 'title=synodock', '-metadata', 'artist=Ryan Tenney', out], { stdio: 'inherit' });
  console.log(`${total} frames -> ${out}`);
})();

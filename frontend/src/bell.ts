// Bell sound for the staff area, made with the browser's own audio (no sound file needed).
// Browsers only allow sound after the person has clicked something on the page, so the
// on/off button in the top bar doubles as that first click.
const KEY = "staffBell";

let ctx: AudioContext | null = null;

export function bellEnabled(): boolean {
  try {
    return window.localStorage.getItem(KEY) !== "off";
  } catch {
    return true;
  }
}

export function setBellEnabled(on: boolean) {
  try {
    window.localStorage.setItem(KEY, on ? "on" : "off");
  } catch {
    /* ignore */
  }
  if (on) ring(); // the click that turns it on also lets the browser play sound
}

function note(c: AudioContext, freq: number, start: number, length: number) {
  // A bell is a few partials fading out together; the higher ones fade faster.
  [1, 2.76, 5.4].forEach((mult, i) => {
    const osc = c.createOscillator();
    const gain = c.createGain();
    osc.type = "sine";
    osc.frequency.value = freq * mult;
    const peak = 0.55 / (i + 1);
    gain.gain.setValueAtTime(0.0001, start);
    gain.gain.exponentialRampToValueAtTime(peak, start + 0.01);
    gain.gain.exponentialRampToValueAtTime(0.0001, start + length / (i + 1));
    osc.connect(gain).connect(c.destination);
    osc.start(start);
    osc.stop(start + length);
  });
}

export function ring() {
  try {
    const Ctor = window.AudioContext ?? (window as unknown as { webkitAudioContext: typeof AudioContext }).webkitAudioContext;
    if (!Ctor) return;
    ctx = ctx ?? new Ctor();
    if (ctx.state === "suspended") void ctx.resume();
    const t = ctx.currentTime + 0.02;
    // three strokes, so it is hard to miss from the next room
    note(ctx, 880, t, 1.2);
    note(ctx, 1318.5, t + 0.3, 1.2);
    note(ctx, 1760, t + 0.6, 1.8);
  } catch {
    /* no sound available: stay silent */
  }
}

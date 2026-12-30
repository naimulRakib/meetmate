// Finds deliberate blinks in a series of eye openings. No camera or model here.

type Point = { x: number; y: number };

/** How open an eye is: its height over its width, from six outline points. */
export function openness(eye: Point[]) {
  const d = (a: number, b: number) => Math.hypot(eye[a].x - eye[b].x, eye[a].y - eye[b].y);
  return (d(1, 5) + d(2, 4)) / (2 * d(0, 3));
}

const LEARN = 8; // frames of open eyes needed before a blink can count
const CLOSED = 0.72; // of the usual opening
const OPEN = 0.88;
const SHORTEST = 60; // ms; shorter dips are noise
const LONGEST = 1_500;

export class Blinks {
  count = 0;
  private usual: number[] = [];
  private shutAt = 0;

  /** Adds one frame. Returns whether the eyes are surely open in it. */
  add(open: number, at: number): boolean {
    const typical = [...this.usual].sort((a, b) => a - b)[this.usual.length >> 1] ?? 0;
    if (this.usual.length < LEARN) {
      this.usual.push(open);
      return false; // not known yet
    }
    if (!this.shutAt) {
      if (open < typical * CLOSED) {
        this.shutAt = at;
        return false;
      }
      this.usual.push(open);
      if (this.usual.length > 30) this.usual.shift();
      return true;
    }
    if (open < typical * OPEN) {
      // Shut for too long is not a blink: the face or the light changed.
      if (at - this.shutAt > LONGEST) this.reset();
      return false;
    }
    if (at - this.shutAt >= SHORTEST) this.count++;
    this.shutAt = 0;
    return true;
  }

  /** The face was lost, or is someone else's: start over. */
  reset() {
    this.count = 0;
    this.usual = [];
    this.shutAt = 0;
  }
}

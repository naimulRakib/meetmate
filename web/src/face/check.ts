// The optional camera check. Everything here runs in this browser: the picture is
// never sent, saved or kept after the check. The result is a guess, not proof.
import * as faceapi from "@vladmandic/face-api";
import type { Gender } from "../prefs";
import { Blinks, openness } from "./blink";

// The parts of the bundled TensorFlow.js used here; the library exports it untyped.
type Tensor = { data(): Promise<Float32Array>; dispose(): void; toFloat(): Tensor; div(n: number): Tensor; expandDims(axis: number): Tensor };
type Mesh = { execute(input: Tensor, output: string): Tensor };
const tf = faceapi.tf as unknown as {
  ready(): Promise<void>; tidy<R>(f: () => R): R; loadGraphModel(url: string): Promise<Mesh>;
  browser: { fromPixels(c: HTMLCanvasElement): Tensor };
};

export type Step = "face" | "blink" | "hold";
export type Outcome = "match" | "unsure" | "timeout";

const SURE = 0.85; // average guess needed
const LOOKS = 8; // guesses to average
const BLINKS = 2;
const GIVE_UP = 40_000;

// Six outline points of each eye in the face mesh, in the order openness() wants.
const EYES = [[33, 160, 158, 133, 153, 144], [362, 385, 387, 263, 373, 380]];
const SIDE = 192; // the mesh model's picture size

let loaded: Promise<Mesh> | null = null;

/** Loads the four small trained models from our own server. */
function load() {
  loaded ??= Promise.all([
    tf.loadGraphModel("/face/facemesh.json"),
    tf.ready(),
    faceapi.nets.tinyFaceDetector.loadFromUri("/face"),
    faceapi.nets.faceLandmark68Net.loadFromUri("/face"),
    faceapi.nets.ageGenderNet.loadFromUri("/face"),
  ]).then(([mesh]) => mesh).catch((e) => {
    loaded = null; // a later try may work
    throw e;
  });
  return loaded;
}

/** Watches the video until it is sure, unsure or out of time. */
export async function check(video: HTMLVideoElement, claimed: Gender, onStep: (s: Step) => void, stop: AbortSignal): Promise<Outcome> {
  const mesh = await load();
  const small = document.createElement("canvas");
  small.width = small.height = SIDE;
  // Each round looks at one frozen frame, so the guess is never made from a
  // later one in which the eyes are shut.
  const frame = document.createElement("canvas");
  frame.width = video.videoWidth;
  frame.height = video.videoHeight;
  const picture = frame.getContext("2d", { willReadFrequently: true })!;
  stop.addEventListener("abort", () => { frame.width = small.width = 0; });
  const options = new faceapi.TinyFaceDetectorOptions({ inputSize: 224, scoreThreshold: 0.5 });
  const blinks = new Blinks();
  const guesses: number[] = [];
  const start = performance.now();
  const askAfter = 1_000 + Math.random() * 2_000; // so a recording is less likely to blink on time
  let steadySince = 0;
  let asked = false;
  let last: { x: number; y: number; width: number } | null = null;

  const startOver = () => {
    blinks.reset();
    guesses.length = 0;
    steadySince = 0;
    asked = false;
    last = null;
    onStep("face");
  };
  startOver();

  while (!stop.aborted) {
    const now = performance.now();
    if (now - start > GIVE_UP) return "timeout";
    if (frame.width !== video.videoWidth || frame.height !== video.videoHeight) {
      frame.width = video.videoWidth; // the phone was turned
      frame.height = video.videoHeight;
    }
    picture.drawImage(video, 0, 0);
    const faces = await faceapi.detectAllFaces(frame, options);
    if (stop.aborted) break;
    const box = faces[0]?.box;
    // One face, large enough, and not jumping to another place.
    const moved = last && box && Math.hypot(box.x - last.x, box.y - last.y) > last.width * 0.5;
    if (faces.length !== 1 || box.width < frame.width * 0.18 || moved) {
      if (last) startOver();
      await pause();
      continue;
    }
    last = { x: box.x, y: box.y, width: box.width };
    steadySince ||= now;
    const open = blinks.add(await eyes(mesh, frame, box, small), now);
    if (!asked && now - steadySince > askAfter) {
      asked = true;
      blinks.count = 0; // only blinks after we ask
      onStep("blink");
    }
    if (open && guesses.length < LOOKS) {
      const face = await faceapi.detectSingleFace(frame, options).withFaceLandmarks();
      if (face) guesses.push(await manness(frame, face));
    }
    if (asked && blinks.count >= BLINKS) {
      if (guesses.length < LOOKS) onStep("hold");
      else {
        const man = guesses.reduce((a, b) => a + b) / guesses.length;
        return (claimed === "man" ? man : 1 - man) >= SURE ? "match" : "unsure";
      }
    }
    await pause();
  }
  return "timeout";
}

/** How open both eyes are, on average. */
async function eyes(mesh: Mesh, frame: HTMLCanvasElement, box: faceapi.Box, small: HTMLCanvasElement) {
  const size = Math.max(box.width, box.height) * 1.5;
  const c = small.getContext("2d", { willReadFrequently: true })!;
  c.clearRect(0, 0, SIDE, SIDE);
  c.drawImage(frame, box.x + box.width / 2 - size / 2, box.y + box.height / 2 - size / 2, size, size, 0, 0, SIDE, SIDE);
  const out = tf.tidy(() => mesh.execute(tf.browser.fromPixels(small).toFloat().div(255).expandDims(0), "output_mesh"));
  const at = await out.data();
  out.dispose();
  c.clearRect(0, 0, SIDE, SIDE);
  const [a, b] = EYES.map((eye) => openness(eye.map((i) => ({ x: at[3 * i], y: at[3 * i + 1] }))));
  return (a + b) / 2;
}

/** 0 to 1: how much the model takes the face for a man's. */
async function manness(frame: HTMLCanvasElement, face: faceapi.WithFaceLandmarks<{ detection: faceapi.FaceDetection }>) {
  const [crop] = await faceapi.extractFaces(frame, [face.landmarks.align()]);
  const guess = await faceapi.nets.ageGenderNet.predictAgeAndGender(crop) as faceapi.AgeAndGenderPrediction;
  crop.width = crop.height = 0; // let go of the picture now
  return guess.gender === "male" ? guess.genderProbability : 1 - guess.genderProbability;
}

const pause = () => new Promise((r) => requestAnimationFrame(r));
